package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestDestinationEndpoint(t *testing.T) {
	t.Setenv("S3_BUCKET", "oa-backups")
	t.Setenv("S3_ACCESS_KEY_ID", "fixture")
	t.Setenv("S3_SECRET_ACCESS_KEY", "fixture")
	for _, address := range []string{
		"http://seaweedfs-s3.seaweedfs.svc.cluster.local:8333",
		"https://s3.example.test",
	} {
		t.Setenv("S3_ENDPOINT", address)
		dest, err := newDestination()
		if err != nil {
			t.Fatal(err)
		}
		if got := dest.client.EndpointURL().String(); got != address {
			t.Errorf("got %q, want %q", got, address)
		}
	}
	for _, address := range []string{
		"http://s3.example.test",
		"http://seaweedfs-s3.seaweedfs.svc.cluster.local:8334",
		"http://seaweedfs-s3.seaweedfs.svc.cluster.local.example.test:8333",
		"http://seaweedfs-s3.seaweedfs.svc.cluster.local:8333/bucket",
		"https://user@s3.example.test",
	} {
		t.Setenv("S3_ENDPOINT", address)
		if _, err := newDestination(); err == nil {
			t.Errorf("unexpectedly accepted %q", address)
		}
	}
}

// A storage API can accept writes yet expose or corrupt the resulting objects.
func TestPublish(t *testing.T) {
	for _, mode := range []string{"private", "public", "wrong-denial", "corrupt-data", "corrupt-manifest"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range []string{"qztgo.sql.gz", "storage.tar.gz"} {
				if err := os.WriteFile(dir+"/"+name, []byte("fixture-"+name), 0600); err != nil {
					t.Fatal(err)
				}
			}
			objects := map[string]string{}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				key := r.URL.Path
				if r.Header.Get("Authorization") == "" {
					if r.URL.RawQuery != "" {
						t.Error("anonymous request contains query credentials")
					}
					if mode == "public" {
						w.WriteHeader(200)
						return
					}
					w.WriteHeader(403)
					if mode == "wrong-denial" {
						fmt.Fprint(w, "forbidden")
						return
					}
					fmt.Fprint(w, "<Error><Code>AccessDenied</Code></Error>")
					return
				}
				w.Header().Set("ETag", `"test"`)
				w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
				switch r.Method {
				case "PUT":
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					objects[key] = string(body)
				case "GET":
					data := objects[key]
					if (mode == "corrupt-data" && data == "fixture-storage.tar.gz") || (mode == "corrupt-manifest" && strings.HasSuffix(key, "complete.json")) {
						data = "X" + data[1:]
					}
					fmt.Fprint(w, data)
				default:
					t.Errorf("unexpected method %s", r.Method)
				}
			}))
			t.Cleanup(server.Close)
			client, err := minio.New(strings.TrimPrefix(server.URL, "https://"), &minio.Options{
				Creds: credentials.NewStaticV4("test-access", "test-secret", ""), Secure: true,
				Transport: server.Client().Transport, Region: "us-east-1", BucketLookup: minio.BucketLookupPath,
			})
			if err != nil {
				t.Fatal(err)
			}
			d := destination{client: client, bucket: "oa-backups", anonymousTransport: server.Client().Transport}
			result, err := d.publish(context.Background(), dir, "qzt/qzt", "0.6.1")
			server.Close()
			if mode == "private" {
				if err != nil {
					t.Fatal(err)
				}
				var manifest struct {
					Files []artifact `json:"files"`
				}
				if json.Unmarshal([]byte(objects["/oa-backups/"+result.Key]), &manifest) != nil || len(manifest.Files) != 2 {
					t.Fatal("missing completion record")
				}
				for _, file := range manifest.Files {
					actual, _ := checksum(file.Key, strings.NewReader(objects["/oa-backups/"+file.Key]))
					if file != actual {
						t.Error("incorrect manifest entry")
					}
				}
			} else if err == nil {
				t.Fatal("unsafe backup passed")
			}
			for key, data := range objects {
				if (mode == "public" || mode == "wrong-denial") && strings.Contains(data, "fixture-") {
					t.Error("private data uploaded before access check")
				}
				if mode != "private" && mode != "corrupt-manifest" && strings.HasSuffix(key, "complete.json") {
					t.Error("incomplete backup marked complete")
				}
			}
		})
	}
}
