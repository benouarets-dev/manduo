package stalwart

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/secrets"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type DomainSettings struct {
	Description    string  `json:"description"`
	Status         string  `json:"status"`
	MemberTenantID *string `json:"memberTenantId"`
}

func UpdateDomain(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id uuid.UUID, in DomainSettings) error {
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > 300 {
		return customers.ValidationError{"description": "Die Beschreibung darf höchstens 300 Zeichen lang sein."}
	}
	if in.Status != "active" && in.Status != "suspended" {
		return customers.ValidationError{"status": "Wähle einen gültigen Domainstatus."}
	}
	if in.MemberTenantID != nil && (strings.TrimSpace(*in.MemberTenantID) == "" || len(*in.MemberTenantID) > 200) {
		return customers.ValidationError{"memberTenantId": "Wähle einen gültigen Tenant."}
	}
	var name string
	var previous *string
	err := tx.QueryRow(ctx, `SELECT name,member_tenant_id FROM stalwart_domains WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, a.TenantID, id).Scan(&name, &previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return customers.ErrNotFound
	}
	if err != nil {
		return err
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil || client == nil {
		return ErrMailboxService
	}
	upstreamID, err := client.findDomainIDJMAP(ctx, name)
	if err != nil || upstreamID == "" {
		return ErrMailboxService
	}
	patch := map[string]any{"description": in.Description, "enable": in.Status == "active"}
	if in.MemberTenantID != nil || previous != nil {
		patch["memberTenantId"] = in.MemberTenantID
	}
	if _, err := tx.Exec(ctx, `UPDATE stalwart_domains SET description=$3,status=$4,member_tenant_id=$5,updated_at=now()
WHERE tenant_id=$1 AND id=$2`, a.TenantID, id, in.Description, in.Status, in.MemberTenantID); err != nil {
		return err
	}
	if err := database.Audit(ctx, tx, a, "stalwart.domain_updated", "stalwart_domain", id); err != nil {
		return err
	}
	if err := client.updateJMAP(ctx, "x:Domain/set", upstreamID, patch); err != nil {
		return ErrMailboxService
	}
	_, err = tx.Exec(ctx, `UPDATE stalwart_domains SET last_synced_at=clock_timestamp() WHERE tenant_id=$1 AND id=$2`, a.TenantID, id)
	return err
}

type TenantSettings struct {
	Name string `json:"name"`
}

func UpdateTenant(ctx context.Context, tx pgx.Tx, a database.Actor, box *secrets.Box, id string, in TenantSettings) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 200 {
		return customers.ValidationError{"name": "Gib einen Tenant-Namen mit höchstens 200 Zeichen ein."}
	}
	if id == "" || len(id) > 200 {
		return customers.ErrNotFound
	}
	client, err := loadClient(ctx, tx, a, box)
	if err != nil || client == nil {
		return ErrMailboxService
	}
	if err := database.Audit(ctx, tx, a, "stalwart.tenant_updated", "tenant", a.TenantID); err != nil {
		return err
	}
	if err := client.updateJMAP(ctx, "x:Tenant/set", id, map[string]any{"name": in.Name}); err != nil {
		return ErrMailboxService
	}
	return nil
}
