package secrets

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestBox(t *testing.T) {
	b, err := New(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	sealed := b.Seal("token", "a")
	if bytes.Contains(sealed, []byte("token")) {
		t.Fatal("not encrypted")
	}
	if got, err := b.Open(sealed, "a"); err != nil || got != "token" {
		t.Fatal(got, err)
	}
	if _, err := b.Open(sealed, "b"); err == nil {
		t.Fatal("foreign context accepted")
	}
	if _, err := New("kurz"); err == nil {
		t.Fatal("short key accepted")
	}
}
