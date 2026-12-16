package flows

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var builtinTypes = []string{"if", "filter", "set", "delay", "stop", "http"}

func isBuiltin(t string) bool { return slices.Contains(builtinTypes, t) }

func controlOnly(context.Context, *Exec, map[string]any) (any, error) {
	return nil, errors.New("flows: Kontrollschritt wird von der Engine ausgeführt")
}

func builtins() []Action {
	return []Action{
		{Type: "if", Label: "Wenn … dann", Group: "Ablauf", Description: "Verzweigt nach einer Bedingung in „dann“ und „sonst“.", Run: controlOnly},
		{Type: "filter", Label: "Nur fortfahren, wenn", Group: "Ablauf", Description: "Beendet den Lauf ohne Fehler, wenn die Bedingung nicht zutrifft.", Run: controlOnly},
		{Type: "set", Label: "Variablen setzen", Group: "Ablauf", Description: "Speichert Werte unter vars.<name>.", Run: controlOnly,
			Params: []ParamSpec{{Key: "values", Label: "Werte", Type: ParamMap, Required: true}}},
		{Type: "delay", Label: "Warten", Group: "Ablauf", Description: "Pausiert den Lauf für eine Dauer oder bis zu einem Zeitpunkt.", Run: controlOnly,
			Params: []ParamSpec{
				{Key: "amount", Label: "Dauer", Type: ParamNumber},
				{Key: "unit", Label: "Einheit", Type: ParamSelect, Default: "minutes", Options: []Option{
					{Value: "seconds", Label: "Sekunden"}, {Value: "minutes", Label: "Minuten"}, {Value: "hours", Label: "Stunden"}, {Value: "days", Label: "Tage"},
				}},
				{Key: "until", Label: "Oder bis Zeitpunkt", Type: ParamString, Help: "ISO-8601, zum Beispiel {{ trigger.dueDate }}"},
			}},
		{Type: "stop", Label: "Beenden", Group: "Ablauf", Description: "Beendet den Lauf erfolgreich.", Run: controlOnly},
	}
}

// HTTPOptions konfiguriert den eingebauten HTTP-Schritt.
type HTTPOptions struct {
	// Client führt die Anfragen aus. Er sollte keine Weiterleitungen folgen und private
	// Netze sperren, wenn Nutzer Ziele frei wählen.
	Client *http.Client
	// AllowURL prüft Ziele vor dem Senden.
	AllowURL func(*url.URL) error
	// SignatureHeader trägt die HMAC-Signatur bei sign=true (Standard X-Flow-Signature).
	SignatureHeader string
	UserAgent       string
	// MaxResponseBytes begrenzt gelesene Antworten (Standard 256 KiB).
	MaxResponseBytes int64
}

// RegisterHTTP aktiviert den Schritt "http" für ausgehende Anfragen.
func (r *Registry) RegisterHTTP(o HTTPOptions) {
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	if o.SignatureHeader == "" {
		o.SignatureHeader = "X-Flow-Signature"
	}
	if o.UserAgent == "" {
		o.UserAgent = "flows/1"
	}
	if o.MaxResponseBytes <= 0 {
		o.MaxResponseBytes = 256 << 10
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions["http"] = Action{
		Type: "http", Label: "HTTP-Anfrage", Group: "Ablauf",
		Description: "Ruft einen externen Dienst oder Webhook auf, etwa n8n.",
		Params: []ParamSpec{
			{Key: "method", Label: "Methode", Type: ParamSelect, Default: "POST", Options: []Option{
				{Value: "GET", Label: "GET"}, {Value: "POST", Label: "POST"}, {Value: "PUT", Label: "PUT"}, {Value: "PATCH", Label: "PATCH"}, {Value: "DELETE", Label: "DELETE"},
			}},
			{Key: "url", Label: "Adresse", Type: ParamString, Required: true},
			{Key: "headers", Label: "Header", Type: ParamMap},
			{Key: "body", Label: "Inhalt (JSON)", Type: ParamJSON, Help: "Leer lassen, um die Auslöserdaten zu senden."},
			{Key: "sign", Label: "Signieren", Type: ParamBoolean, Default: true, Help: "HMAC-SHA256 mit dem Geheimnis des Flows."},
		},
		Outputs: []OutputSpec{{Key: "status", Label: "HTTP-Status"}, {Key: "body", Label: "Antwort"}},
		Run:     o.run,
	}
}

var reservedHeaders = []string{"host", "content-length", "connection", "transfer-encoding", "authorization-signature"}

func (o HTTPOptions) run(ctx context.Context, x *Exec, p map[string]any) (any, error) {
	method := strings.ToUpper(Stringify(p["method"]))
	if method == "" {
		method = http.MethodPost
	}
	if !slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE"}, method) {
		return nil, fmt.Errorf("Methode %q nicht erlaubt", method)
	}
	target, err := url.Parse(Stringify(p["url"]))
	if err != nil || (target.Scheme != "https" && target.Scheme != "http") || target.Host == "" {
		return nil, fmt.Errorf("ungültige Adresse")
	}
	if o.AllowURL != nil {
		if err := o.AllowURL(target); err != nil {
			return nil, err
		}
	}
	var body []byte
	if method != http.MethodGet {
		payload, has := p["body"]
		if !has || isEmpty(normalize(payload)) {
			payload = x.Scope["trigger"]
		}
		if s, ok := payload.(string); ok {
			var parsed any
			if json.Unmarshal([]byte(s), &parsed) == nil {
				payload = parsed
			}
		}
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", o.UserAgent)
	req.Header.Set("Idempotency-Key", x.IdempotencyKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if headers, ok := normalize(p["headers"]).(map[string]any); ok {
		for k, v := range headers {
			if slices.Contains(reservedHeaders, strings.ToLower(k)) || strings.EqualFold(k, o.SignatureHeader) {
				continue
			}
			req.Header.Set(k, Stringify(v))
		}
	}
	sign := true
	if v, ok := p["sign"].(bool); ok {
		sign = v
	} else if s, ok := p["sign"].(string); ok {
		sign = s != "false"
	}
	if sign && x.Env.Secret != "" {
		req.Header.Set(o.SignatureHeader, Sign(x.Env.Secret, time.Now().Unix(), body))
	}
	res, err := o.Client.Do(req)
	if err != nil {
		return nil, Retry(fmt.Errorf("Anfrage fehlgeschlagen: %w", err), 0)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, o.MaxResponseBytes))
	var parsed any = string(raw)
	if strings.Contains(res.Header.Get("Content-Type"), "json") {
		var v any
		if json.Unmarshal(raw, &v) == nil {
			parsed = v
		}
	}
	out := map[string]any{"status": float64(res.StatusCode), "body": parsed}
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return out, nil
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		var after time.Duration
		if secs, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && secs > 0 {
			after = min(time.Duration(secs)*time.Second, time.Hour)
		}
		return out, Retry(fmt.Errorf("HTTP %d", res.StatusCode), after)
	}
	return out, fmt.Errorf("HTTP %d", res.StatusCode)
}
