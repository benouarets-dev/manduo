package assistant

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

// ErrForbiddenAction meldet einen Aufruf außerhalb dessen, was der Assistent darf.
var ErrForbiddenAction = errors.New("Diese Aktion ist für den Assistenten gesperrt.")

const uuidPattern = `[0-9a-fA-F-]{36}`

// readPaths sind die Bereiche, die der Assistent lesen darf.
var readPaths = regexp.MustCompile(`^/v1/(me|customers|projects|quotes|orders|invoices|articles|tickets|requests|billing/work-projects)(/|$)`)

// Lesen bleibt bei Dateien, Exporten und Geheimnissen gesperrt.
var readBlocked = regexp.MustCompile(`/(pdf|xml|zugferd|xrechnung|download|export|file|files|datev|receipt|print-file)(/|$)`)

type rule struct {
	method string
	path   *regexp.Regexp
	// check prüft den Inhalt, etwa dass eine Rechnung Entwurf bleibt.
	check func(map[string]any) bool
}

func draftOnly(body map[string]any) bool { v, ok := body["draft"].(bool); return ok && v }
func internalOnly(body map[string]any) bool {
	v, ok := body["internal"].(bool)
	return ok && v
}
func privateTask(body map[string]any) bool { v, _ := body["public"].(bool); return !v }

// writeRules sind alle schreibenden Aufrufe, die der Assistent überhaupt ausführen kann.
// Festsetzen, Versenden, Zustellen, Stornieren, Löschen und Zahlungen fehlen bewusst.
var writeRules = []rule{
	{http.MethodPost, regexp.MustCompile(`^/v1/invoices$`), draftOnly},
	{http.MethodPut, regexp.MustCompile(`^/v1/invoices/` + uuidPattern + `$`), draftOnly},
	{http.MethodPost, regexp.MustCompile(`^/v1/quotes$`), nil},
	{http.MethodPut, regexp.MustCompile(`^/v1/quotes/` + uuidPattern + `$`), nil},
	{http.MethodPost, regexp.MustCompile(`^/v1/projects/` + uuidPattern + `/invoice-draft$`), nil},
	{http.MethodPost, regexp.MustCompile(`^/v1/tickets/` + uuidPattern + `/messages$`), internalOnly},
	{http.MethodPost, regexp.MustCompile(`^/v1/projects/` + uuidPattern + `/tasks$`), privateTask},
	{http.MethodPost, regexp.MustCompile(`^/v1/customers/` + uuidPattern + `/notes$`), nil},
	{http.MethodPost, regexp.MustCompile(`^/v1/customers$`), nil},
}

// Permitted ist die zentrale Sperre. Die API prüft sie bei jedem Aufruf des Assistenten
// zusätzlich zu den Werkzeugen, damit auch ein fehlerhaftes Werkzeug nichts Finales auslöst.
func Permitted(method, path string, body []byte) error {
	if strings.Contains(path, "..") || strings.Contains(path, "//") {
		return ErrForbiddenAction
	}
	if method == http.MethodGet {
		if readPaths.MatchString(path) && !readBlocked.MatchString(path) {
			return nil
		}
		return ErrForbiddenAction
	}
	for _, r := range writeRules {
		if r.method != method || !r.path.MatchString(path) {
			continue
		}
		if r.check == nil {
			return nil
		}
		var payload map[string]any
		if json.Unmarshal(body, &payload) != nil || !r.check(payload) {
			return ErrForbiddenAction
		}
		return nil
	}
	return ErrForbiddenAction
}
