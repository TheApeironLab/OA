// Command upgrade-backup verifies and publishes a pre-upgrade OA snapshot.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type destination struct {
	client             *minio.Client
	bucket             string
	anonymousTransport http.RoundTripper
}

type artifact struct {
	Key    string `json:"key"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func newDestination() (destination, error) {
	const vasiEndpoint = "http://seaweedfs-s3.seaweedfs.svc.cluster.local:8333"
	rawEndpoint := os.Getenv("S3_ENDPOINT")
	endpoint, err := url.Parse(rawEndpoint)
	if err != nil || endpoint.Host == "" || endpoint.User != nil ||
		(endpoint.Path != "" && endpoint.Path != "/") || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return destination{}, errors.New("invalid S3 origin")
	}
	if endpoint.Scheme != "https" && rawEndpoint != vasiEndpoint {
		return destination{}, errors.New("only the Vasi cluster S3 endpoint may use HTTP")
	}
	bucket := os.Getenv("S3_BUCKET")
	key, secret := os.Getenv("S3_ACCESS_KEY_ID"), os.Getenv("S3_SECRET_ACCESS_KEY")
	if bucket == "" || key == "" || secret == "" {
		return destination{}, errors.New("incomplete backup bucket configuration")
	}
	region := os.Getenv("S3_REGION")
	if region == "" {
		region = "us-east-1"
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: credentials.NewStaticV4(key, secret, ""), Secure: endpoint.Scheme == "https",
		Region: region, BucketLookup: minio.BucketLookupPath,
	})
	return destination{client: client, bucket: bucket}, err
}

func checksum(key string, r io.Reader) (artifact, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	return artifact{key, n, fmt.Sprintf("%x", h.Sum(nil))}, err
}

func (d destination) upload(ctx context.Context, key string, data io.ReadSeeker) (artifact, error) {
	want, err := checksum(key, data)
	if err != nil || want.Bytes == 0 {
		return artifact{}, errors.New("empty or unreadable backup")
	}
	if _, err := data.Seek(0, io.SeekStart); err != nil {
		return artifact{}, err
	}
	if _, err := d.client.PutObject(ctx, d.bucket, key, data, want.Bytes, minio.PutObjectOptions{}); err != nil {
		return artifact{}, fmt.Errorf("put object: %w", err)
	}
	obj, err := d.client.GetObject(ctx, d.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return artifact{}, err
	}
	defer obj.Close()
	got, err := checksum(key, obj)
	if err != nil || got != want {
		return artifact{}, errors.New("backup read-back verification failed")
	}
	return want, nil
}

// Probe the actual data key before writing any production bytes to it.
func (d destination) checkPrivate(ctx context.Context, key string) error {
	if _, err := d.upload(ctx, key, bytes.NewReader([]byte(rand.Text()))); err != nil {
		return err
	}
	u, err := d.client.PresignedGetObject(ctx, d.bucket, key, time.Minute, nil)
	if err != nil {
		return err
	}
	u.RawQuery = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	client := http.Client{Transport: d.anonymousTransport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var reply struct{ Code string }
	if res.StatusCode != http.StatusForbidden || xml.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&reply) != nil || reply.Code != "AccessDenied" {
		return errors.New("anonymous read did not return S3 AccessDenied")
	}
	return nil
}

func (d destination) publish(ctx context.Context, dir, release, version string) (artifact, error) {
	prefix := "upgrade-backups/" + release + "/" + rand.Text() + "/"
	manifest := struct {
		Release       string     `json:"release"`
		TargetVersion string     `json:"targetVersion"`
		CreatedAt     time.Time  `json:"createdAt"`
		Files         []artifact `json:"files"`
	}{Release: release, TargetVersion: version, CreatedAt: time.Now().UTC()}
	names := []string{"qztgo.sql.gz", "storage.tar.gz"}
	fmt.Println("Checking private bucket access")
	for _, name := range names {
		if err := d.checkPrivate(ctx, prefix+name); err != nil {
			return artifact{}, fmt.Errorf("private bucket check: %w", err)
		}
	}
	for _, name := range names {
		fmt.Println("Uploading and verifying", name)
		file, err := os.Open(dir + "/" + name)
		if err != nil {
			return artifact{}, err
		}
		item, err := d.upload(ctx, prefix+name, file)
		file.Close()
		if err != nil {
			return artifact{}, fmt.Errorf("verify %s: %w", name, err)
		}
		manifest.Files = append(manifest.Files, item)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return artifact{}, err
	}
	fmt.Println("Uploading and verifying complete.json")
	return d.upload(ctx, prefix+"complete.json", bytes.NewReader(data))
}

func main() {
	dest, err := newDestination()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Invalid backup destination configuration")
		os.Exit(1)
	}
	result, err := dest.publish(context.Background(), "/backup", os.Getenv("RELEASE_KEY"), os.Getenv("TARGET_VERSION"))
	if err != nil {
		// Do not log raw request errors, signed URLs or credentials.
		fmt.Fprintln(os.Stderr, "Backup failed: check private bucket access, upload and read-back integrity")
		os.Exit(1)
	}
	fmt.Printf("Backup verified: %s sha256=%s\n", result.Key, result.SHA256)
}
