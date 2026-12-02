package webhooks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/google/uuid"
)

func TestPublicDestinationsAndRedirects(t *testing.T) {
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "100.64.0.1", "169.254.169.254", "::1", "::ffff:127.0.0.1", "2002:7f00:1::1"} {
		if publicAddress(netip.MustParseAddr(address)) {
			t.Errorf("accepted non-public destination %s", address)
		}
	}
	for _, address := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !publicAddress(netip.MustParseAddr(address)) {
			t.Errorf("rejected public destination %s", address)
		}
	}
	sender := NewSender(false)
	if sender.validURL("http://example.com/webhook") || sender.validURL("https://127.0.0.1/webhook") ||
		sender.validURL("https://user:password@example.com/webhook") || !sender.validURL("https://example.com/webhook") {
		t.Fatal("unexpected production URL validation")
	}

	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Error("redirect was followed")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	out := NewSender(true).send(context.Background(), redirect.URL, "test.ping", "synthetic", uuid.New(), []byte("{}"))
	if out.code == nil || *out.code != http.StatusTemporaryRedirect || out.message == nil {
		t.Fatalf("redirect was not recorded as failed: %+v", out)
	}
}
