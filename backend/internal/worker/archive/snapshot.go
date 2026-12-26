package archive

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"homelabs/internal/modules/backup"
	"modernc.org/sqlite"
)

const limit = 4 << 20
const state = "/var/lib/homelabs-archive"

type storage interface {
	store
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type manifest struct {
	Repository, Target, Source, Snapshot, SHA256 string
	Size                                         int
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func describe(t backup.Task, b []byte) []byte {
	raw, _ := json.Marshal(manifest{t.Repository, t.Target, t.Source, t.Snapshot, digest(b), len(b)})
	return raw
}

func openDB(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=trusted_schema(0)"}
	return sql.Open("sqlite", u.String())
}
func removeTemp(path string) {
	for _, suffix := range []string{"-shm", "-wal", "-journal", ""} {
		os.Remove(path + suffix)
	}
}

func consistent(ctx context.Context, path, dir string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 || info.Size() < 100 || info.Size() > limit {
		return nil, denied
	}
	db, err := openDB(path)
	if err != nil {
		return nil, denied
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, denied
	}
	defer conn.Close()
	f, err := os.CreateTemp(dir, ".online-")
	if err != nil {
		return nil, denied
	}
	defer removeTemp(f.Name())
	f.Close()
	err = conn.Raw(func(raw any) error {
		driver, ok := raw.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return denied
		}
		b, e := driver.NewBackup(f.Name())
		if e != nil {
			return e
		}
		for more := true; more; {
			more, e = b.Step(32)
			if e != nil || ctx.Err() != nil || b.PageCount() > 8192 {
				b.Finish()
				return denied
			}
		}
		return b.Finish()
	})
	if err != nil {
		return nil, denied
	}
	if err = integrity(ctx, f.Name()); err != nil {
		return nil, denied
	}
	return os.ReadFile(f.Name())
}
func integrity(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if err != nil || info.Size() < 100 || info.Size() > limit {
		return denied
	}
	db, err := openDB(path)
	if err != nil {
		return denied
	}
	defer db.Close()
	var status string
	if db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&status) != nil || status != "ok" {
		return denied
	}
	return nil
}

func Execute(ctx context.Context, t backup.Task) (backup.Evidence, error) {
	var empty backup.Evidence
	d, err := config()
	if err != nil || !t.Valid() || d.Source != t.Source {
		return empty, denied
	}
	root := "/var/lib/homelabs-archive-source"
	if t.Operation == "backup" {
		info, e := os.Lstat(root)
		if e != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != 0 {
			return empty, denied
		}
	}
	return process(ctx, t, d, remote(d), root, state)
}

func process(ctx context.Context, t backup.Task, d destination, client storage, root, dir string) (backup.Evidence, error) {
	var empty backup.Evidence
	ref, err := d.reference()
	if err != nil || !t.Valid() || ref.Target != t.Target || d.Source != t.Source || d.ID != t.Repository || t.Operation == "backup" && t.Days < d.Days {
		return empty, denied
	}
	name := "snapshots/" + t.Snapshot
	var media *os.Root
	if t.Local || t.Operation == "backup" && d.Media != "" {
		source := ""
		if t.Operation == "backup" {
			source = filepath.Join(root, t.Source+".db")
		}
		media, err = openMedia(mediaRoot, d.Media, source)
		if err != nil {
			return empty, denied
		}
		defer media.Close()
	}
	if t.Operation == "backup" {
		seed, e := credential("homelabs-archive-sign")
		if e != nil || len(seed) != ed25519.SeedSize {
			return empty, denied
		}
		defer clear(seed)
		plain, e := consistent(ctx, filepath.Join(root, t.Source+".db"), dir)
		if e != nil {
			return empty, denied
		}
		defer clear(plain)
		recipient, e := age.ParseX25519Recipient(d.Recipient)
		if e != nil {
			return empty, denied
		}
		var data bytes.Buffer
		w, e := age.Encrypt(&data, recipient)
		if e != nil {
			return empty, denied
		}
		header := describe(t, plain)
		signature := ed25519.Sign(ed25519.NewKeyFromSeed(seed), header)
		for _, part := range [][]byte{signature, header, []byte{'\n'}, plain} {
			if _, e = w.Write(part); e != nil {
				return empty, denied
			}
		}
		if w.Close() != nil {
			return empty, denied
		}
		if media != nil && saveCopy(media, t.ID, data.Bytes()) != nil {
			return empty, denied
		}
		d.Days = t.Days
		proof, e := upload(ctx, d, client, &data, name)
		if e != nil {
			return empty, denied
		}
		return backup.Evidence{LocalCopy: media != nil, Version: proof.Version, Digest: digest(data.Bytes()), Size: proof.Bytes, Until: proof.Until}, nil
	}
	public, e := credential("homelabs-archive-public")
	if e != nil || len(public) != ed25519.PublicKeySize {
		return empty, denied
	}
	secret, e := credential("homelabs-archive-recovery")
	if e != nil {
		return empty, denied
	}
	defer clear(secret)
	identity, e := age.ParseX25519Identity(strings.TrimSpace(string(secret)))
	if e != nil || identity.Recipient().String() != d.Recipient {
		return empty, denied
	}
	var raw []byte
	if t.Local {
		raw, e = readCopy(media, t.Snapshot)
	} else {
		key := "homelabs/" + d.ID + "/" + name + ".age"
		result, e := client.GetObject(ctx, &s3.GetObjectInput{Bucket: &d.Bucket, ExpectedBucketOwner: &d.Owner, Key: &key, VersionId: &t.Evidence.Version})
		if e != nil || result == nil || result.Body == nil {
			return empty, denied
		}
		defer result.Body.Close()
		if aws.ToString(result.VersionId) != t.Evidence.Version {
			return empty, denied
		}
		raw, e = io.ReadAll(io.LimitReader(result.Body, limit+8192))
		if e != nil {
			return empty, denied
		}
	}
	if e != nil || int64(len(raw)) != t.Evidence.Size || digest(raw) != t.Evidence.Digest {
		return empty, denied
	}
	reader, e := age.Decrypt(bytes.NewReader(raw), identity)
	if e != nil {
		return empty, denied
	}
	content, e := io.ReadAll(reader)
	defer clear(content)
	if e != nil || len(content) <= ed25519.SignatureSize {
		return empty, denied
	}
	signature := content[:ed25519.SignatureSize]
	header, plain, ok := bytes.Cut(content[ed25519.SignatureSize:], []byte{'\n'})
	if !ok || len(plain) > limit || !bytes.Equal(header, describe(t, plain)) || !ed25519.Verify(public, header, signature) {
		return empty, denied
	}
	f, e := os.CreateTemp(dir, ".review-")
	if e != nil {
		return empty, denied
	}
	defer removeTemp(f.Name())
	_, e = f.Write(plain)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil || closeErr != nil || integrity(ctx, f.Name()) != nil {
		return empty, denied
	}
	if t.Operation == "stage" {
		if os.Link(f.Name(), filepath.Join(dir, t.ID+".db")) != nil {
			return empty, denied
		}
	}
	return t.Evidence, nil
}
