package archive

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"homelabs/internal/modules/backup"
)

var denied = errors.New("repository unavailable")
var bucket = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
var region = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)
var owner = regexp.MustCompile(`^[0-9]{12}$`)

type destination struct {
	Media                                                      string `json:",omitempty"`
	Source                                                     string `json:",omitempty"`
	ID, Bucket, Region, Owner, Recipient, AccessKey, SecretKey string
	Days                                                       int
}

func (d destination) reference() (backup.Reference, error) {
	var ref backup.Reference
	if d.Media != "" && !backup.ID.MatchString(d.Media) {
		return ref, denied
	}
	if d.Source != "" && !backup.ID.MatchString(d.Source) || !backup.ID.MatchString(d.ID) || !bucket.MatchString(d.Bucket) || !region.MatchString(d.Region) || !owner.MatchString(d.Owner) || d.Days < 1 || d.Days > 3650 || d.AccessKey == "" || d.SecretKey == "" {
		return ref, denied
	}
	if _, err := age.ParseX25519Recipient(d.Recipient); err != nil {
		return ref, denied
	}
	ref.ID, ref.Days = d.ID, d.Days
	ref.Source = d.Source
	d.AccessKey, d.SecretKey = "", ""
	b, _ := json.Marshal(d)
	ref.Target = fmt.Sprintf("%x", sha256.Sum256(b))
	return ref, nil
}

func credential(name string) ([]byte, error) {
	dir := os.Getenv("CREDENTIALS_DIRECTORY")
	if !filepath.IsAbs(dir) {
		return nil, denied
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8192 {
		return nil, denied
	}
	return os.ReadFile(path)
}

func config() (destination, error) {
	var empty destination
	raw, err := credential("homelabs-archive")
	if err != nil {
		return empty, denied
	}
	defer clear(raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d destination
	if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
		return empty, denied
	}
	return d, nil
}

func Read(ctx context.Context, target string) (backup.Reference, error) {
	var empty backup.Reference
	d, err := config()
	if err != nil {
		return empty, denied
	}
	ref, err := d.reference()
	if err != nil {
		return empty, denied
	}
	if target == "" {
		return ref, nil
	}
	if ref.Target != target {
		return empty, denied
	}
	return verify(ctx, d, remote(d))
}

func remote(d destination) *s3.Client {
	return s3.New(s3.Options{
		Region: d.Region, Credentials: credentials.NewStaticCredentialsProvider(d.AccessKey, d.SecretKey, ""),
		RetryMaxAttempts: 1,
		HTTPClient:       &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	})
}

type store interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
}

func verify(ctx context.Context, d destination, client store) (backup.Reference, error) {
	var empty backup.Reference
	_, err := d.reference()
	if err != nil {
		return empty, denied
	}
	recipient, err := age.ParseX25519Recipient(d.Recipient)
	if err != nil {
		return empty, denied
	}
	var data bytes.Buffer
	writer, err := age.Encrypt(&data, recipient)
	if err != nil {
		return empty, denied
	}
	if _, err = io.CopyN(writer, rand.Reader, 65536); err != nil || writer.Close() != nil {
		return empty, denied
	}
	return upload(ctx, d, client, &data, "checks/"+rand.Text())
}

func upload(ctx context.Context, d destination, client store, data *bytes.Buffer, name string) (backup.Reference, error) {
	var empty backup.Reference
	ref, err := d.reference()
	if err != nil {
		return empty, denied
	}
	sum := sha256.Sum256(data.Bytes())
	checksum := base64.StdEncoding.EncodeToString(sum[:])
	key := "homelabs/" + d.ID + "/" + name + ".age"
	start := time.Now().UTC().Truncate(time.Second)
	put, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &d.Bucket, Key: &key, ExpectedBucketOwner: &d.Owner, IfNoneMatch: aws.String("*"),
		Body: bytes.NewReader(data.Bytes()), ChecksumSHA256: &checksum, ChecksumAlgorithm: types.ChecksumAlgorithmSha256,
	})
	if err != nil || put == nil || aws.ToString(put.VersionId) == "" || *put.VersionId == "null" {
		return empty, denied
	}
	head, err := client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: &d.Bucket, Key: &key, ExpectedBucketOwner: &d.Owner, VersionId: put.VersionId, ChecksumMode: types.ChecksumModeEnabled,
	})
	if err != nil || head == nil || aws.ToString(head.VersionId) != *put.VersionId || aws.ToString(head.ChecksumSHA256) != checksum || aws.ToInt64(head.ContentLength) != int64(data.Len()) || head.ObjectLockMode != types.ObjectLockModeCompliance || head.ObjectLockRetainUntilDate == nil || head.ObjectLockRetainUntilDate.Before(start.AddDate(0, 0, d.Days)) {
		return empty, denied
	}
	ref.Checked, ref.Until, ref.Bytes = start.Unix(), head.ObjectLockRetainUntilDate.Unix(), int64(data.Len())
	ref.Version = *put.VersionId
	return ref, nil
}
