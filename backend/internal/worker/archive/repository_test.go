package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestComplianceEvidence(t *testing.T) {
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	d := destination{ID: "safe", Bucket: "sample-bucket", Region: "us-east-1", Owner: "123456789012", Recipient: identity.Recipient().String(), AccessKey: "example", SecretKey: "private", Days: 30}
	for _, mode := range []string{"ok", "governance", "expired", "checksum", "version", "missing"} {
		t.Run(mode, func(t *testing.T) {
			var path, checksum string
			var size int
			calls := 0
			client := s3.New(s3.Options{Region: d.Region, Credentials: credentials.NewStaticCredentialsProvider(d.AccessKey, d.SecretKey, ""), RetryMaxAttempts: 1, HTTPClient: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Scheme != "https" || r.Header.Get("Authorization") == "" || r.Header.Get("X-Amz-Expected-Bucket-Owner") != d.Owner {
					t.Fatal("unsigned or wrong owner")
				}
				h := http.Header{}
				h.Set("X-Amz-Version-Id", "v1")
				switch r.Method {
				case "PUT":
					path = r.URL.Path
					if !strings.HasPrefix(path, "/homelabs/safe/checks/") || r.Header.Get("If-None-Match") != "*" {
						t.Fatal("scope")
					}
					b, e := io.ReadAll(r.Body)
					if e != nil {
						t.Fatal(e)
					}
					size = len(b)
					sum := sha256.Sum256(b)
					checksum = base64.StdEncoding.EncodeToString(sum[:])
					if r.Header.Get("X-Amz-Checksum-Sha256") != checksum {
						t.Fatal("checksum")
					}
					reader, e := age.Decrypt(bytes.NewReader(b), identity)
					if e != nil {
						t.Fatal(e)
					}
					if n, e := io.Copy(io.Discard, reader); n != 65536 || e != nil {
						t.Fatal("recovery")
					}
				case "HEAD":
					if r.URL.Path != path || r.URL.Query().Get("versionId") != "v1" {
						t.Fatal("wrong version")
					}
					h.Set("Content-Length", strconv.Itoa(size))
					h.Set("X-Amz-Checksum-Sha256", checksum)
					h.Set("X-Amz-Object-Lock-Mode", "COMPLIANCE")
					h.Set("X-Amz-Object-Lock-Retain-Until-Date", time.Now().UTC().AddDate(0, 0, 31).Format(time.RFC3339))
					switch mode {
					case "governance":
						h.Set("X-Amz-Object-Lock-Mode", "GOVERNANCE")
					case "expired":
						h.Set("X-Amz-Object-Lock-Retain-Until-Date", "2020-01-01T00:00:00Z")
					case "checksum":
						h.Set("X-Amz-Checksum-Sha256", "invalid")
					case "version":
						h.Set("X-Amz-Version-Id", "v2")
					case "missing":
						h.Del("X-Amz-Object-Lock-Mode")
					}
				default:
					t.Fatal(r.Method)
				}
				return &http.Response{StatusCode: 200, Header: h, Body: http.NoBody, ContentLength: int64(size), Request: r}, nil
			})})
			ref, e := verify(t.Context(), d, client)
			if calls != 2 || (e == nil) != (mode == "ok") || e == nil && ref.Bytes != int64(size) {
				t.Fatal("unexpected verification", calls, e)
			}
		})
	}
}
