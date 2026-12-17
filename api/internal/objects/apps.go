package objects

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// App ist ein Funktionsbereich, den ein Mandant ein- und ausschalten kann.
type App struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Objects     []string `json:"objects"`
	// Pages sind die Seiten der Verwaltung, die zur App gehören (für Navigation und Hinweise).
	Pages   []string `json:"pages"`
	Enabled bool     `json:"enabled"`
}

// catalog: Übersicht, Kunden und Einstellungen gehören zum Kern und sind immer da.
var catalog = []App{
	{Key: "sales", Name: "Verkauf", Description: "Angebote mit Freigaben, Aufträge und Projekte mit Zeiten.",
		Objects: []string{"quotes", "orders", "projects"}, Pages: []string{"/quotes", "/orders", "/projects"}},
	{Key: "finance", Name: "Finanzen", Description: "Rechnungen, Ausgaben, Zahlungen und Auswertungen nach deutschem Steuerrecht.",
		Objects: []string{"invoices"}, Pages: []string{"/invoices", "/expenses", "/payments", "/reporting"}},
	{Key: "articles", Name: "Artikel", Description: "Artikel, Leistungen und Lagerbestand.",
		Objects: []string{"articles"}, Pages: []string{"/articles", "/inventory"}},
	{Key: "communication", Name: "Kommunikation", Description: "Tickets, Dokumente, Geschäftsbriefe und E-Mail-Protokoll.",
		Objects: []string{"tickets"}, Pages: []string{"/tickets", "/documents", "/letters", "/mail-log"}},
	{Key: "crm", Name: "CRM", Description: "Eigene Objekte und Vertriebsvorlagen aus Paketen.",
		Objects: []string{}, Pages: []string{"/crm"}},
	{Key: "bookings", Name: "Termine", Description: "Terminbuchung für Kunden und Kalender.",
		Objects: []string{}, Pages: []string{"/bookings"}},
	{Key: "automations", Name: "Automatisierungen", Description: "Abläufe, die auf Ereignisse reagieren.",
		Objects: []string{}, Pages: []string{"/automations"}},
}

// Apps liefert den Katalog mit dem Schaltzustand des Mandanten.
func Apps(ctx context.Context, tx pgx.Tx, a database.Actor) ([]App, error) {
	rows, err := tx.Query(ctx, `SELECT app, enabled FROM tenant_apps WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return nil, err
	}
	state := map[string]bool{}
	for rows.Next() {
		var key string
		var enabled bool
		if err := rows.Scan(&key, &enabled); err != nil {
			return nil, err
		}
		state[key] = enabled
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]App, len(catalog))
	for i, app := range catalog {
		app.Enabled = true
		if v, ok := state[app.Key]; ok {
			app.Enabled = v
		}
		out[i] = app
	}
	return out, nil
}

// SetApp schaltet eine App; die Daten bleiben erhalten.
func SetApp(ctx context.Context, tx pgx.Tx, a database.Actor, key string, enabled bool) (App, error) {
	i := slices.IndexFunc(catalog, func(app App) bool { return app.Key == key })
	if i < 0 {
		return App{}, customers.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO tenant_apps (tenant_id, app, enabled) VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, app) DO UPDATE SET enabled = excluded.enabled, updated_at = now()`, a.TenantID, key, enabled); err != nil {
		return App{}, err
	}
	action := "app.disabled"
	if enabled {
		action = "app.enabled"
	}
	if err := database.Audit(ctx, tx, a, action, "tenant", a.TenantID); err != nil {
		return App{}, err
	}
	app := catalog[i]
	app.Enabled = enabled
	return app, nil
}
