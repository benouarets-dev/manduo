package blobs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// ErrNotFound meldet ein fehlendes Objekt.
var ErrNotFound = errors.New("blob not found")

// S3 spricht einen Bucket mit Path-Style-Adressen und Signature Version 4 an, wie ihn opngw
// für `kind: bucket` bereitstellt. Mehr als Ablegen, Lesen, Löschen und Auflisten braucht
// Manduo nicht.
type S3 struct {
	Endpoint  string // https://s3.example.com
	Bucket    string
	Region    string
	AccessKey string
	SecretKey string
	HTTP      *http.Client
	// now ist in Tests ersetzbar.
	now func() time.Time
}

func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) error {
	header := http.Header{}
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	res, err := s.do(ctx, http.MethodPut, key, nil, header, data)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return s3Error(res)
}

func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	res, err := s.do(ctx, http.MethodGet, key, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if err := s3Error(res); err != nil {
		return nil, err
	}
	return io.ReadAll(res.Body)
}

func (s *S3) Delete(ctx context.Context, key string) error {
	res, err := s.do(ctx, http.MethodDelete, key, nil, nil, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	return s3Error(res)
}

// Object ist ein Eintrag einer Auflistung.
type Object struct {
	Key          string
	LastModified time.Time
}

// List ruft fn für alle Objekte unter prefix auf, seitenweise.
func (s *S3) List(ctx context.Context, prefix string, fn func(Object) error) error {
	token := ""
	for {
		query := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			query.Set("continuation-token", token)
		}
		res, err := s.do(ctx, http.MethodGet, "", query, nil, nil)
		if err != nil {
			return err
		}
		var page struct {
			Contents []struct {
				Key          string
				LastModified time.Time
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		err = s3Error(res)
		if err == nil {
			err = xml.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&page)
		}
		res.Body.Close()
		if err != nil {
			return err
		}
		for _, o := range page.Contents {
			if err := fn(Object{Key: o.Key, LastModified: o.LastModified}); err != nil {
				return err
			}
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			return nil
		}
		token = page.NextContinuationToken
	}
}

func (s *S3) do(ctx context.Context, method, key string, query url.Values, header http.Header, body []byte) (*http.Response, error) {
	base, err := url.Parse(strings.TrimRight(s.Endpoint, "/"))
	if err != nil {
		return nil, err
	}
	path := base.Path + "/" + escapePath(s.Bucket)
	if key != "" {
		path += "/" + escapePath(key)
	}
	u := *base
	u.Path, u.RawPath = "", ""
	u.Opaque = ""
	raw := u.String() + path
	if q := canonicalQuery(query); q != "" {
		raw += "?" + q
	}
	req, err := http.NewRequestWithContext(ctx, method, raw, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	s.sign(req, path, query, body)
	client := s.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

// sign setzt die Kopfzeilen von Signature Version 4 (Dienst s3).
func (s *S3) sign(req *http.Request, path string, query url.Values, body []byte) {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	t := now().UTC()
	stamp, day := t.Format("20060102T150405Z"), t.Format("20060102")
	payload := sha256.Sum256(body)
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(payload[:]))

	headers := map[string]string{"host": req.URL.Host}
	for name, values := range req.Header {
		lower := strings.ToLower(name)
		if lower == "content-type" || lower == "range" || strings.HasPrefix(lower, "x-amz-") {
			headers[lower] = strings.TrimSpace(strings.Join(values, ","))
		}
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + headers[name] + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{
		req.Method, path, canonicalQuery(query), canonicalHeaders.String(), signed, hex.EncodeToString(payload[:]),
	}, "\n")
	scope := day + "/" + s.Region + "/s3/aws4_request"
	hashed := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(hashed[:])
	key := hmacSHA256([]byte("AWS4"+s.SecretKey), day)
	key = hmacSHA256(key, s.Region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(key, toSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.AccessKey, scope, signed, signature))
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// escapePath kodiert jeden Pfadteil nach RFC 3986, die Schrägstriche bleiben.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = escape(part)
	}
	return strings.Join(parts, "/")
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		for _, v := range q[k] {
			parts = append(parts, escape(k)+"="+escape(v))
		}
	}
	return strings.Join(parts, "&")
}

// escape kodiert alles außer den nicht reservierten Zeichen, wie SigV4 es verlangt.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func s3Error(res *http.Response) error {
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	var body struct {
		Code    string
		Message string
	}
	_ = xml.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&body)
	return fmt.Errorf("s3: %s %s: %s", res.Status, body.Code, body.Message)
}
