package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/netguard"
)

// TestIntegrationSSRFGuard: Adressen, die ein Mandant für DocuSeal oder Stalwart einträgt, dürfen
// keine internen Dienste erreichen, und Fehlermeldungen verraten keine internen Hosts oder Ports.
func TestIntegrationSSRFGuard(t *testing.T) {
	p, _ := setupPortal(t)
	var hits atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"secret":"internal metadata"}`))
	}))
	defer internal.Close()

	p.as(200, "PUT", "/integrations/docuseal", fmt.Sprintf(`{"baseUrl":%q,"apiKey":"k","signatureLevel":"aes"}`, internal.URL))
	p.as(200, "PUT", "/integrations/stalwart", `{"baseUrl":"http://127.0.0.1:1","secret":"x"}`)

	// Wie in Produktion: private Ziele gesperrt (TestMain gibt sie sonst frei).
	defer netguard.Enforce()()
	{
		docuseal := p.as(200, "POST", "/integrations/docuseal/test", "")
		if docuseal["ok"] != false || strings.Contains(fmt.Sprint(docuseal), "internal metadata") {
			t.Fatalf("docuseal must not reach internal targets: %v", docuseal)
		}
		stalwart := p.as(200, "POST", "/integrations/stalwart/test", "")
		msg := fmt.Sprint(stalwart["message"])
		if stalwart["ok"] != false || strings.Contains(msg, "127.0.0.1") || strings.Contains(msg, "dial tcp") {
			t.Fatalf("stalwart error must stay generic: %v", stalwart)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("internal server was contacted %d times", hits.Load())
	}
}
