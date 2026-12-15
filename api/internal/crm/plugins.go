package crm

import (
	"context"
	"slices"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/jackc/pgx/v5"
)

type Plugin struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Settings    string `json:"settings"`
	Installed   bool   `json:"installed"`
}

var integrationPlugins = []Plugin{
	{Key: "sevdesk", Name: "sevDesk", Description: "Kontakte und Rechnungen mit sevDesk abgleichen.", Settings: "/integrations?tab=accounting"},
	{Key: "outlook", Name: "Microsoft Outlook", Description: "Postfächer und Kalender verbinden.", Settings: "/integrations?tab=email"},
	{Key: "docuseal", Name: "DocuSeal", Description: "Dokumente zur digitalen Unterschrift versenden.", Settings: "/integrations?tab=documents"},
	{Key: "payments", Name: "Online-Zahlungen", Description: "Zahlungsanbieter für Rechnungen einrichten.", Settings: "/integrations?tab=payments"},
	{Key: "stalwart", Name: "Stalwart", Description: "E-Mail-Domains und Postfächer verwalten.", Settings: "/integrations?tab=mail"},
	{Key: "webhooks", Name: "Signierte Webhooks", Description: "Manduo-Ereignisse an andere Anwendungen weiterleiten.", Settings: "/settings?tab=webhooks"},
}

func knownPlugin(key string) bool {
	return slices.ContainsFunc(integrationPlugins, func(plugin Plugin) bool { return plugin.Key == key })
}

func ListPlugins(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Plugin, error) {
	out := slices.Clone(integrationPlugins)
	rows, err := tx.Query(ctx, `
SELECT key FROM crm_plugins WHERE tenant_id = $1
UNION SELECT 'sevdesk' FROM integrations WHERE tenant_id = $1 AND provider = 'sevdesk'
UNION SELECT 'outlook' FROM outlook_app_registrations WHERE tenant_id = $1
UNION SELECT 'outlook' FROM outlook_calendars WHERE tenant_id = $1
UNION SELECT 'outlook' FROM outlook_mail_accounts WHERE tenant_id = $1
UNION SELECT 'docuseal' FROM docuseal_integrations WHERE tenant_id = $1
UNION SELECT 'payments' FROM payment_providers WHERE tenant_id = $1
UNION SELECT 'stalwart' FROM stalwart_configs WHERE tenant_id = $1
UNION SELECT 'webhooks' FROM webhooks WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Installed = slices.Contains(keys, out[i].Key)
	}
	return out, nil
}

func InstallPlugin(ctx context.Context, tx pgx.Tx, a database.Actor, key string) error {
	if !knownPlugin(key) {
		return invalid("Unbekanntes Plugin %q.", key)
	}
	tag, err := tx.Exec(ctx, `
INSERT INTO crm_plugins (tenant_id, key) VALUES ($1, $2)
ON CONFLICT DO NOTHING`, a.TenantID, key)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return database.Audit(ctx, tx, a, "crm.plugin_installed", "tenant", a.TenantID)
}
