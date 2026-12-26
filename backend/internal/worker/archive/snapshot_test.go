package archive

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"homelabs/internal/modules/backup"
)

type lockedStore struct {
	key, checksum string
	data          []byte
}

func (s *lockedStore) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if s.key != "" || aws.ToString(in.IfNoneMatch) != "*" {
		return nil, errors.New("overwrite")
	}
	s.key, s.checksum = *in.Key, *in.ChecksumSHA256
	b, err := io.ReadAll(in.Body)
	s.data = b
	return &s3.PutObjectOutput{VersionId: aws.String("one")}, err
}
func (s *lockedStore) HeadObject(_ context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if *in.Key != s.key {
		return nil, denied
	}
	return &s3.HeadObjectOutput{VersionId: aws.String("one"), ContentLength: aws.Int64(int64(len(s.data))), ChecksumSHA256: &s.checksum, ObjectLockMode: types.ObjectLockModeCompliance, ObjectLockRetainUntilDate: aws.Time(time.Now().AddDate(0, 0, 31))}, nil
}
func (s *lockedStore) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if *in.Key != s.key || *in.VersionId != "one" {
		return nil, denied
	}
	return &s3.GetObjectOutput{VersionId: in.VersionId, Body: io.NopCloser(bytes.NewReader(s.data))}, nil
}

func TestIsolatedRestore(t *testing.T) {
	root, dir, creds := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("CREDENTIALS_DIRECTORY", creds)
	set := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(creds, "homelabs-archive-"+name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	set("sign", private.Seed())
	d := destination{ID: "safe", Source: "notes", Bucket: "example-bucket", Region: "us-east-1", Owner: "123456789012", Recipient: identity.Recipient().String(), AccessKey: "test", SecretKey: "test", Days: 30}
	if os.Getenv("HOMELABS_VM_ARCHIVE") == "1" {
		d.Media = "drill"
		if _, e := openMedia(mediaRoot, "wrong", ""); e == nil {
			t.Fatal("wrong media")
		}
		if _, e := openMedia(mediaRoot, d.Media, filepath.Join(mediaRoot, "media-id")); e == nil {
			t.Fatal("source on same device")
		}
	}
	ref, err := d.reference()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "notes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`PRAGMA journal_mode=WAL; CREATE TABLE notes(value TEXT); INSERT INTO notes VALUES('before-recovery')`); err != nil {
		t.Fatal(err)
	}
	id := strings.ToLower(rand.Text())
	task := backup.Task{ID: id, Repository: d.ID, Target: ref.Target, Operation: "backup", Source: d.Source, Snapshot: id, Days: 30}
	remote := new(lockedStore)
	run := func(ok bool) backup.Evidence {
		t.Helper()
		result, e := process(t.Context(), task, d, remote, root, dir)
		if (e == nil) != ok {
			t.Fatalf("%s expected %v: %v", task.Operation, ok, e)
		}
		return result
	}
	proof := run(true)
	if proof.LocalCopy != (d.Media != "") {
		t.Fatal("copy evidence")
	}
	if bytes.Contains(remote.data, []byte("before-recovery")) {
		t.Fatal("plaintext")
	}
	run(false)
	if _, err = db.Exec("UPDATE notes SET value='active'"); err != nil {
		t.Fatal(err)
	}
	task.Operation, task.Evidence, task.ID = "review", proof, strings.ToLower(rand.Text())
	run(false)
	set("recovery", []byte(identity.String()))
	set("public", make([]byte, 32))
	run(false)
	set("public", public)
	remote.data[5] ^= 1
	run(false)
	remote.data[5] ^= 1
	run(true)
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
		t.Fatal("review published data", entries)
	}
	task.Operation = "stage"
	run(true)
	run(false)
	restored, err := openDB(filepath.Join(dir, task.ID+".db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	for conn, want := range map[*sql.DB]string{db: "active", restored: "before-recovery"} {
		var got string
		if err = conn.QueryRow("SELECT value FROM notes").Scan(&got); err != nil || got != want {
			t.Fatal("isolation", err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "notes.db")); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(creds, "homelabs-archive-sign")); err != nil {
		t.Fatal(err)
	}
	restoreLost := func(local bool, client storage) {
		t.Helper()
		started := time.Now()
		fresh := t.TempDir()
		task.Local = local
		task.Operation, task.ID = "review", strings.ToLower(rand.Text())
		if _, err = process(t.Context(), task, d, client, root, fresh); err != nil {
			t.Fatal("review after source loss", err)
		}
		task.Operation, task.ID = "stage", strings.ToLower(rand.Text())
		if _, err = process(t.Context(), task, d, client, root, fresh); err != nil {
			t.Fatal("restore after source loss", err)
		}
		copyDB, err := openDB(filepath.Join(fresh, task.ID+".db"))
		if err != nil {
			t.Fatal(err)
		}
		defer copyDB.Close()
		var value string
		if err = copyDB.QueryRow("SELECT value FROM notes").Scan(&value); err != nil || value != "before-recovery" {
			t.Fatal("data missing after restore", err)
		}
		if _, err = os.Stat(filepath.Join(root, "notes.db")); !os.IsNotExist(err) {
			t.Fatal("restore wrote to source")
		}
		var result string
		if err = copyDB.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
			t.Fatal("integrity check", result, err)
		}
		t.Logf("DRILL local=%t snapshot=%s stage=%s sha256=%s integrity=%s row=ok duration_ms=%d", local, task.Snapshot, task.ID, proof.Digest, result, time.Since(started).Milliseconds())
	}
	restoreLost(false, remote)
	if d.Media != "" {
		clear(remote.data)
		restoreLost(true, nil)
	}
}

func TestFullMedia(t *testing.T) {
	if os.Getenv("HOMELABS_VM_ARCHIVE") != "1" {
		t.Skip("requires disposable QEMU archive disk")
	}
	root, err := openMedia(mediaRoot, "drill", "")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	id := strings.ToLower(rand.Text())
	if saveCopy(root, id, make([]byte, 128*1024)) == nil {
		t.Fatal("full media accepted backup")
	}
	for _, path := range []string{id + ".age", "." + id + ".pending"} {
		if _, err := root.Stat(path); !os.IsNotExist(err) {
			t.Fatal("partial backup", path, err)
		}
	}
}

func TestCopyIntegrity(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	id := strings.ToLower(rand.Text())
	if saveCopy(root, id, []byte("first")) != nil || saveCopy(root, id, []byte("second")) == nil {
		t.Fatal("no overwrite")
	}
	b, err := readCopy(root, id)
	if err != nil || string(b) != "first" {
		t.Fatal("readback", err)
	}
	other := strings.ToLower(rand.Text())
	if err = os.Symlink(id+".age", filepath.Join(dir, other+".age")); err != nil {
		t.Fatal(err)
	}
	if _, err = readCopy(root, other); err == nil {
		t.Fatal("symlink")
	}
	if _, err = openMedia(dir, "test", ""); err == nil {
		t.Fatal("ordinary directory")
	}
}
