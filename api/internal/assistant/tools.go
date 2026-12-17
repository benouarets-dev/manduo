package assistant

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Kind legt fest, wie der Assistent ein Werkzeug ausführen darf.
type Kind string

const (
	// KindRead liest Daten und läuft ohne Rückfrage.
	KindRead Kind = "read"
	// KindDraft legt Entwürfe an oder ändert sie; nichts davon ist endgültig.
	KindDraft Kind = "draft"
	// KindConsent schreibt Daten, die keine Entwürfe sind; erst nach Freigabe der Person.
	KindConsent Kind = "consent"
	// KindAsk stellt der Person eine Frage.
	KindAsk Kind = "ask"
)

// Request ist ein Aufruf der Manduo-API.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Body   any
	// Key macht schreibende Aufrufe idempotent (Idempotency-Key).
	Key string
	// IfMatch ist die erwartete Version bei Änderungen mit Versionsprüfung.
	IfMatch string
}

// Tool ist ein Werkzeug des Assistenten.
type Tool struct {
	Name        string
	Label       string
	Description string
	Kind        Kind
	Params      map[string]any
	// Build übersetzt die Argumente des Modells in einen API-Aufruf.
	Build func(args) (Request, error)
	// Summary beschreibt die geplante Aktion für Protokoll und Freigabe.
	Summary func(args) string
	// Link verweist auf das Ergebnis, etwa den angelegten Entwurf.
	Link func(args, map[string]any) (href, label string)
	// Record ist die Art des Entwurfs (invoice, quote), den das Werkzeug liefert; das Panel
	// zeigt ihn als Karte.
	Record string
	// Before liest den Stand vor einer Änderung, für Vorher/Nachher und die Versionsprüfung.
	Before func(args) (Request, error)
	// Editable sind die Felder, die die Person vor der Freigabe ändern darf.
	Editable []string
}

func readBefore(path string) func(args) (Request, error) {
	return func(a args) (Request, error) {
		id, err := a.id("id")
		return Request{Method: http.MethodGet, Path: path + id, Query: url.Values{}}, err
	}
}

type args map[string]any

func (a args) str(key string) string {
	switch v := a[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	}
	return ""
}

func (a args) num(key string) (float64, bool) {
	switch v := a[key].(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)
		return f, err == nil
	}
	return 0, false
}

func (a args) id(key string) (string, error) {
	raw := a.str(key)
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return "", fmt.Errorf("%s muss eine UUID aus einem Suchergebnis sein", key)
	}
	return id.String(), nil
}

func (a args) bool(key string) bool { v, _ := a[key].(bool); return v }

func obj(required []string, props map[string]any) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func prop(typ, desc string) map[string]any { return map[string]any{"type": typ, "description": desc} }

func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

var idProp = prop("string", "UUID aus einem Suchergebnis.")

var itemsProp = map[string]any{
	"type":        "array",
	"description": "Positionen. Preise netto in Euro.",
	"items": obj([]string{"name", "quantity", "unitPrice"}, map[string]any{
		"name":      prop("string", "Bezeichnung der Position."),
		"text":      prop("string", "Optionale Beschreibung."),
		"quantity":  prop("number", "Menge, etwa 1 oder 2.5."),
		"unit":      prop("string", "Einheit, etwa Stk, Std, pauschal."),
		"unitPrice": prop("number", "Einzelpreis netto in Euro, etwa 120.5."),
		"taxRate":   map[string]any{"type": "number", "description": "Umsatzsteuer in Prozent.", "enum": []int{19, 7, 0}},
		"articleId": prop("string", "Optional: UUID eines Artikels."),
	}),
}

// items rechnet lesbare Positionen in das API-Format um (Cent, Tausendstel, Basispunkte).
func items(a args, describe string) ([]map[string]any, error) {
	list, _ := a["items"].([]any)
	if len(list) == 0 {
		return nil, fmt.Errorf("mindestens eine Position ist nötig")
	}
	if len(list) > 100 {
		return nil, fmt.Errorf("höchstens 100 Positionen")
	}
	out := make([]map[string]any, 0, len(list))
	for i, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Position %d ist ungültig", i+1)
		}
		it := args(m)
		qty, ok := it.num("quantity")
		if !ok || qty <= 0 {
			return nil, fmt.Errorf("Position %d braucht eine Menge größer 0", i+1)
		}
		price, ok := it.num("unitPrice")
		if !ok {
			return nil, fmt.Errorf("Position %d braucht einen Einzelpreis", i+1)
		}
		tax := 19.0
		if v, ok := it.num("taxRate"); ok {
			tax = v
		}
		unit := it.str("unit")
		if unit == "" {
			unit = "Stk"
		}
		item := map[string]any{
			"unit":          unit,
			"quantityMilli": int64(math.Round(qty * 1000)),
			"priceCents":    int64(math.Round(price * 100)),
			"taxRate":       int64(math.Round(tax * 100)),
		}
		if describe == "description" {
			text := it.str("name")
			if extra := it.str("text"); extra != "" {
				text += "\n" + extra
			}
			item["description"] = text
		} else {
			item["name"] = it.str("name")
			item["text"] = it.str("text")
		}
		if id := it.str("articleId"); id != "" {
			if _, err := uuid.Parse(id); err != nil {
				return nil, fmt.Errorf("Position %d: articleId ist keine UUID", i+1)
			}
			item["articleId"] = id
		}
		out = append(out, item)
	}
	return out, nil
}

func listQuery(a args, extra ...string) url.Values {
	q := url.Values{"limit": {"10"}}
	if s := a.str("search"); s != "" {
		q.Set("search", s)
	}
	for i := 0; i+1 < len(extra); i += 2 {
		if v := a.str(extra[i]); v != "" {
			q.Set(extra[i+1], v)
		}
	}
	return q
}

func searchTool(name, label, path, desc string, extra map[string]any, mapping ...string) Tool {
	props := map[string]any{"search": prop("string", "Suchbegriff, etwa Name oder Nummer.")}
	for k, v := range extra {
		props[k] = v
	}
	return Tool{Name: name, Label: label, Description: desc, Kind: KindRead, Params: obj(nil, props),
		Build: func(a args) (Request, error) {
			return Request{Method: http.MethodGet, Path: path, Query: listQuery(a, mapping...)}, nil
		},
		Summary: func(a args) string {
			if s := a.str("search"); s != "" {
				return fmt.Sprintf("%s: „%s“", label, s)
			}
			return label
		}}
}

func detailTool(name, label, path, suffix, desc string) Tool {
	return Tool{Name: name, Label: label, Description: desc, Kind: KindRead,
		Params: obj([]string{"id"}, map[string]any{"id": idProp}),
		Build: func(a args) (Request, error) {
			id, err := a.id("id")
			return Request{Method: http.MethodGet, Path: path + "/" + id + suffix, Query: url.Values{}}, err
		},
		Summary: func(args) string { return label }}
}

func resultID(out map[string]any) string {
	if id, ok := out["id"].(string); ok {
		return id
	}
	if inv, ok := out["invoice"].(map[string]any); ok {
		if id, ok := inv["id"].(string); ok {
			return id
		}
	}
	return ""
}

func resultNumber(out map[string]any) string {
	for _, key := range []string{"number", "draftNumber"} {
		if v, ok := out[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func linkTo(base, label string) func(args, map[string]any) (string, string) {
	return func(_ args, out map[string]any) (string, string) {
		id := resultID(out)
		if id == "" {
			return "", ""
		}
		if n := resultNumber(out); n != "" {
			label += " " + n
		}
		return base + id, label
	}
}

func invoiceBody(a args) (map[string]any, error) {
	customer, err := a.id("customerId")
	if err != nil {
		return nil, err
	}
	list, err := items(a, "name")
	if err != nil {
		return nil, err
	}
	title := a.str("title")
	if title == "" {
		title = "Rechnung"
	}
	body := map[string]any{
		"customerId": customer, "title": title, "items": list,
		// Rechnungen bleiben immer Entwurf; Festsetzen ist der Person vorbehalten.
		// Den Steuerfall legt das Rechnungsprofil fest, nicht der Assistent.
		"draft": true, "dueDate": nil, "serviceDate": nil,
	}
	if v := a.str("date"); v != "" {
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return nil, fmt.Errorf("date im Format JJJJ-MM-TT")
		}
		body["date"] = v
	} else {
		body["date"] = time.Now().Format(time.DateOnly)
	}
	if v := a.str("serviceDate"); v != "" {
		body["serviceDate"] = v
	}
	if v := a.str("paymentTerms"); v != "" {
		body["paymentTerms"] = v
	}
	if v := a.str("quoteId"); v != "" {
		if _, err := uuid.Parse(v); err != nil {
			return nil, fmt.Errorf("quoteId ist keine UUID")
		}
		body["quoteId"] = v
	}
	return body, nil
}

func quoteBody(a args) (map[string]any, error) {
	customer, err := a.id("customerId")
	if err != nil {
		return nil, err
	}
	list, err := items(a, "description")
	if err != nil {
		return nil, err
	}
	valid := a.str("validUntil")
	if valid == "" {
		valid = time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	}
	billing := a.str("billing")
	if billing == "" {
		billing = "fixed"
	}
	return map[string]any{"customerId": customer, "title": a.str("title"), "intro": a.str("intro"),
		"validUntil": valid, "billing": billing, "items": list, "requestId": nil}, nil
}

var invoiceProps = map[string]any{
	"customerId":   idProp,
	"title":        prop("string", "Titel der Rechnung, etwa „Webdesign März“."),
	"date":         prop("string", "Rechnungsdatum JJJJ-MM-TT, Standard heute."),
	"serviceDate":  prop("string", "Leistungsdatum JJJJ-MM-TT."),
	"paymentTerms": prop("string", "Zahlungsbedingungen als Text."),
	"quoteId":      prop("string", "Optional: UUID des zugrunde liegenden Angebots."),
	"items":        itemsProp,
}

var quoteProps = map[string]any{
	"customerId": idProp,
	"title":      prop("string", "Titel des Angebots."),
	"intro":      prop("string", "Einleitungstext."),
	"validUntil": prop("string", "Gültig bis JJJJ-MM-TT, Standard in 30 Tagen."),
	"billing":    enum("Abrechnung: fixed (Festpreis) oder hourly (nach Aufwand).", "fixed", "hourly"),
	"items":      itemsProp,
}

func withID(props map[string]any) map[string]any {
	out := map[string]any{"id": prop("string", "UUID des Entwurfs.")}
	for k, v := range props {
		out[k] = v
	}
	return out
}

// Tools ist der vollständige Werkzeugkatalog.
var Tools = []Tool{
	searchTool("search_customers", "Kunden suchen", "/v1/customers", "Find customers by name, number or email.", nil),
	detailTool("get_customer", "Kunde lesen", "/v1/customers", "", "Read a customer's profile."),
	detailTool("list_customer_contacts", "Ansprechpartner lesen", "/v1/customers", "/contacts", "List contact persons of a customer."),
	searchTool("search_projects", "Projekte suchen", "/v1/projects", "Find projects.", nil),
	detailTool("get_project", "Projekt lesen", "/v1/projects", "", "Read a project with status and budget."),
	detailTool("list_project_tasks", "Projektaufgaben lesen", "/v1/projects", "/tasks", "List tasks of a project."),
	searchTool("search_quotes", "Angebote suchen", "/v1/quotes", "Find offers (quotes).", nil),
	detailTool("get_quote", "Angebot lesen", "/v1/quotes", "", "Read an offer with its positions."),
	searchTool("search_invoices", "Rechnungen suchen", "/v1/invoices", "Find invoices. Requires billing permission.",
		map[string]any{"status": enum("Filter nach Status.", "draft", "open", "partially_paid", "paid", "cancelled")}, "status", "status"),
	detailTool("get_invoice", "Rechnung lesen", "/v1/invoices", "", "Read an invoice with positions and payment status."),
	searchTool("search_articles", "Artikel suchen", "/v1/articles", "Find articles and services with prices.", nil),
	searchTool("search_tickets", "Tickets suchen", "/v1/tickets", "Find support tickets.",
		map[string]any{"queue": enum("new (ohne Bearbeiter), waiting (wartet auf Kunde), due (Antwort fällig).", "new", "waiting", "due")}, "queue", "queue"),
	detailTool("get_ticket", "Ticket lesen", "/v1/tickets", "", "Read a support ticket."),
	detailTool("list_ticket_messages", "Ticketverlauf lesen", "/v1/tickets", "/messages", "Read messages and internal notes of a ticket."),
	searchTool("search_requests", "Anfragen suchen", "/v1/requests", "Find customer requests.", nil),
	{Name: "list_billing_work", Label: "Offene Abrechnung lesen", Kind: KindRead,
		Description: "List projects with unbilled time or pending drafts.", Params: obj(nil, map[string]any{}),
		Build: func(args) (Request, error) {
			return Request{Method: http.MethodGet, Path: "/v1/billing/work-projects", Query: url.Values{"limit": {"20"}}}, nil
		},
		Summary: func(args) string { return "Offene Abrechnung lesen" }},

	{Name: "create_invoice_draft", Label: "Rechnungsentwurf anlegen", Kind: KindDraft,
		Description: "Create an invoice DRAFT. It is never finalized or sent; the user reviews and finalizes it.",
		Params:      obj([]string{"customerId", "items"}, invoiceProps),
		Build: func(a args) (Request, error) {
			body, err := invoiceBody(a)
			return Request{Method: http.MethodPost, Path: "/v1/invoices", Body: body}, err
		},
		Summary: func(a args) string { return "Rechnungsentwurf „" + a.str("title") + "“ anlegen" },
		Link:    linkTo("/invoices/", "Rechnungsentwurf"), Record: "invoice"},
	{Name: "update_invoice_draft", Label: "Rechnungsentwurf ändern", Kind: KindDraft,
		Description: "Replace title, dates and all positions of an existing invoice DRAFT. Send the complete list of positions.",
		Params:      obj([]string{"id", "customerId", "items"}, withID(invoiceProps)),
		Build: func(a args) (Request, error) {
			id, err := a.id("id")
			if err != nil {
				return Request{}, err
			}
			body, err := invoiceBody(a)
			return Request{Method: http.MethodPut, Path: "/v1/invoices/" + id, Body: body}, err
		},
		Summary: func(a args) string { return "Rechnungsentwurf ändern" },
		Link:    linkTo("/invoices/", "Rechnungsentwurf"), Record: "invoice", Before: readBefore("/v1/invoices/")},
	{Name: "create_project_invoice_draft", Label: "Rechnungsentwurf aus Projekt", Kind: KindDraft,
		Description: "Create an invoice DRAFT from the unbilled time of a project.",
		Params:      obj([]string{"projectId"}, map[string]any{"projectId": idProp}),
		Build: func(a args) (Request, error) {
			id, err := a.id("projectId")
			return Request{Method: http.MethodPost, Path: "/v1/projects/" + id + "/invoice-draft", Body: map[string]any{}}, err
		},
		Summary: func(args) string { return "Rechnungsentwurf aus offenen Zeiten anlegen" },
		Link:    linkTo("/invoices/", "Rechnungsentwurf"), Record: "invoice"},
	{Name: "create_quote_draft", Label: "Angebotsentwurf anlegen", Kind: KindDraft,
		Description: "Create an offer DRAFT. It is never sent; the user reviews and sends it.",
		Params:      obj([]string{"customerId", "title", "items"}, quoteProps),
		Build: func(a args) (Request, error) {
			body, err := quoteBody(a)
			return Request{Method: http.MethodPost, Path: "/v1/quotes", Body: body}, err
		},
		Summary: func(a args) string { return "Angebotsentwurf „" + a.str("title") + "“ anlegen" },
		Link:    linkTo("/quotes/", "Angebotsentwurf"), Record: "quote"},
	{Name: "update_quote_draft", Label: "Angebotsentwurf ändern", Kind: KindDraft,
		Description: "Replace content and all positions of an existing offer DRAFT. Send the complete list of positions.",
		Params:      obj([]string{"id", "customerId", "title", "items"}, withID(quoteProps)),
		Build: func(a args) (Request, error) {
			id, err := a.id("id")
			if err != nil {
				return Request{}, err
			}
			body, err := quoteBody(a)
			return Request{Method: http.MethodPut, Path: "/v1/quotes/" + id, Body: body}, err
		},
		Summary: func(args) string { return "Angebotsentwurf ändern" },
		Link:    linkTo("/quotes/", "Angebotsentwurf"), Record: "quote", Before: readBefore("/v1/quotes/")},

	{Name: "add_ticket_note", Label: "Interne Ticketnotiz", Kind: KindConsent,
		Description: "Add an INTERNAL note to a ticket (not visible to the customer). Needs the user's approval.",
		Params:      obj([]string{"ticketId", "body"}, map[string]any{"ticketId": idProp, "body": prop("string", "Text der Notiz.")}),
		Build: func(a args) (Request, error) {
			id, err := a.id("ticketId")
			return Request{Method: http.MethodPost, Path: "/v1/tickets/" + id + "/messages",
				Body: map[string]any{"body": a.str("body"), "internal": true}}, err
		},
		Summary:  func(a args) string { return "Interne Notiz am Ticket: " + truncate(a.str("body"), 300) },
		Editable: []string{"body"},
		Link: func(a args, _ map[string]any) (string, string) {
			return "/tickets/" + a.str("ticketId"), "Ticket"
		}},
	{Name: "create_project_task", Label: "Projektaufgabe anlegen", Kind: KindConsent,
		Description: "Add an internal task to a project. Needs the user's approval.",
		Params: obj([]string{"projectId", "title"}, map[string]any{"projectId": idProp,
			"title": prop("string", "Titel der Aufgabe."), "description": prop("string", "Beschreibung."),
			"dueDate":  prop("string", "Fällig am JJJJ-MM-TT."),
			"priority": enum("Priorität.", "low", "medium", "high")}),
		Build: func(a args) (Request, error) {
			id, err := a.id("projectId")
			body := map[string]any{"title": a.str("title"), "description": a.str("description"), "status": "todo", "public": false,
				"priority": a.str("priority"), "dueDate": nil}
			if body["priority"] == "" {
				body["priority"] = "medium"
			}
			if v := a.str("dueDate"); v != "" {
				body["dueDate"] = v
			}
			return Request{Method: http.MethodPost, Path: "/v1/projects/" + id + "/tasks", Body: body}, err
		},
		Summary:  func(a args) string { return "Aufgabe „" + a.str("title") + "“ im Projekt anlegen" },
		Editable: []string{"title", "description", "dueDate", "priority"},
		Link: func(a args, _ map[string]any) (string, string) {
			return "/projects/" + a.str("projectId"), "Projekt"
		}},
	{Name: "add_customer_note", Label: "Eintrag in der Kontakthistorie", Kind: KindConsent,
		Description: "Add an entry to a customer's contact history. Needs the user's approval.",
		Params: obj([]string{"customerId", "body"}, map[string]any{"customerId": idProp,
			"subject": prop("string", "Betreff."), "body": prop("string", "Text."),
			"kind": enum("Art des Eintrags.", "note", "call", "email", "meeting")}),
		Build: func(a args) (Request, error) {
			id, err := a.id("customerId")
			kind := a.str("kind")
			if kind == "" {
				kind = "note"
			}
			body := map[string]any{"body": a.str("body"), "subject": a.str("subject"), "kind": kind}
			if kind != "note" {
				body["occurredAt"] = time.Now().UTC().Format(time.RFC3339)
			}
			return Request{Method: http.MethodPost, Path: "/v1/customers/" + id + "/notes", Body: body}, err
		},
		Summary:  func(a args) string { return "Kontakthistorie ergänzen: " + truncate(a.str("body"), 300) },
		Editable: []string{"kind", "subject", "body"},
		Link: func(a args, _ map[string]any) (string, string) {
			return "/customers/" + a.str("customerId"), "Kunde"
		}},
	{Name: "create_customer", Label: "Kunde anlegen", Kind: KindConsent,
		Description: "Create a new customer. Search first to avoid duplicates. Needs the user's approval.",
		Params: obj([]string{"kind"}, map[string]any{
			"kind":      enum("organization (Firma) oder person.", "organization", "person"),
			"name":      prop("string", "Firmenname (bei organization)."),
			"firstName": prop("string", "Vorname (bei person)."), "lastName": prop("string", "Nachname (bei person)."),
			"email": prop("string", "E-Mail."), "phone": prop("string", "Telefon."),
			"street": prop("string", "Straße und Hausnummer."), "postalCode": prop("string", "PLZ."),
			"city": prop("string", "Ort."), "country": prop("string", "Ländercode, Standard DE."),
		}),
		Build: func(a args) (Request, error) {
			body := map[string]any{}
			for _, k := range []string{"kind", "name", "firstName", "lastName", "email", "phone", "street", "postalCode", "city", "country"} {
				body[k] = a.str(k)
			}
			if body["country"] == "" {
				body["country"] = "DE"
			}
			return Request{Method: http.MethodPost, Path: "/v1/customers", Body: body}, nil
		},
		Summary: func(a args) string {
			name := a.str("name")
			if name == "" {
				name = strings.TrimSpace(a.str("firstName") + " " + a.str("lastName"))
			}
			return "Neuen Kunden „" + name + "“ anlegen"
		},
		Editable: []string{"name", "firstName", "lastName", "email", "phone", "street", "postalCode", "city", "country"},
		Link:     linkTo("/customers/", "Kunde")},

	{Name: "ask_user", Label: "Frage", Kind: KindAsk,
		Description: "Ask the user a question when information is missing or ambiguous. Offer short options when possible.",
		Params: obj([]string{"question"}, map[string]any{
			"question": prop("string", "Die Frage auf Deutsch."),
			"options":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optionale Antwortvorschläge (höchstens 5)."},
		}),
		Summary: func(a args) string { return a.str("question") }},
}

var toolIndex = func() map[string]*Tool {
	out := make(map[string]*Tool, len(Tools))
	for i := range Tools {
		out[Tools[i].Name] = &Tools[i]
	}
	return out
}()

func toolSpecs() []ToolSpec {
	out := make([]ToolSpec, 0, len(Tools))
	for _, t := range Tools {
		out = append(out, ToolSpec{Type: "function", Function: FunctionSpec{Name: t.Name, Description: t.Description, Parameters: t.Params}})
	}
	return out
}
