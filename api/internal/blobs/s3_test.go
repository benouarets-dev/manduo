package blobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Beispiel „GET Object“ aus der AWS-Dokumentation zu Signature Version 4 für S3.
func TestSignMatchesAWSExample(t *testing.T) {
	s := &S3{Region: "us-east-1", AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		now: func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }}
	req, _ := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	req.Header.Set("Range", "bytes=0-9")
	s.sign(req, "/test.txt", nil, nil)
	want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, " +
		"SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("Authorization\n got %s\nwant %s", got, want)
	}
}

// fakeS3 spielt einen Bucket mit Path-Style-Adressen nach.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=key/") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key, ok := strings.CutPrefix(r.URL.Path, "/files/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/files" && r.URL.Query().Get("list-type") == "2":
		fmt.Fprint(w, `<ListBucketResult><IsTruncated>false</IsTruncated>`)
		for k := range f.objects {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				fmt.Fprintf(w, `<Contents><Key>%s</Key><LastModified>2020-01-01T00:00:00.000Z</LastModified></Contents>`, k)
			}
		}
		fmt.Fprint(w, `</ListBucketResult>`)
	case !ok:
		w.WriteHeader(http.StatusBadRequest)
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		sum := sha256.Sum256(body)
		if r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sum[:]) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.objects[key] = body
	case r.Method == http.MethodGet:
		data, found := f.objects[key]
		if !found {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `<Error><Code>NoSuchKey</Code></Error>`)
			return
		}
		w.Write(data)
	case r.Method == http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func TestS3RoundTrip(t *testing.T) {
	fake := &fakeS3{objects: map[string][]byte{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	s := &S3{Endpoint: srv.URL, Bucket: "files", Region: "auto", AccessKey: "key", SecretKey: "secret"}
	restore := Use(s)
	defer restore()

	ctx := context.Background()
	tenant := uuid.New()
	data, key := Offload(ctx, tenant, "receipts", []byte("%PDF-1.7 Beleg"), "application/pdf")
	if data != nil || key == nil || !strings.HasPrefix(*key, tenant.String()+"/receipts/") {
		t.Fatalf("Offload: %q %v", data, key)
	}
	got, err := Resolve(ctx, nil, key)
	if err != nil || string(got) != "%PDF-1.7 Beleg" {
		t.Fatalf("Resolve: %q %v", got, err)
	}
	var listed []string
	if err := s.List(ctx, tenant.String()+"/", func(o Object) error { listed = append(listed, o.Key); return nil }); err != nil || len(listed) != 1 {
		t.Fatalf("List: %v %v", listed, err)
	}
	fake.objects[*key] = []byte("verändert")
	if _, err := Resolve(ctx, nil, key); err == nil {
		t.Fatal("veränderter Inhalt wurde angenommen")
	}
	if err := s.Delete(ctx, *key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, *key); err != ErrNotFound {
		t.Fatalf("nach dem Löschen: %v", err)
	}
	// Ohne Speicher bleibt der Inhalt in der Datenbank.
	Use(nil)
	if data, key := Offload(ctx, tenant, "receipts", []byte("x"), ""); string(data) != "x" || key != nil {
		t.Fatalf("ohne Speicher: %q %v", data, key)
	}
}
