package enterprise

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// AuditEvent ist ein Eintrag im Protokoll, mit Namen des Handelnden.
type AuditEvent struct {
	Seq        int64      `json:"seq"`
	ID         uuid.UUID  `json:"id"`
	CreatedAt  time.Time  `json:"createdAt"`
	ActorID    *uuid.UUID `json:"actorId"`
	Actor      string     `json:"actor"`
	Action     string     `json:"action"`
	ObjectType string     `json:"objectType"`
	ObjectID   uuid.UUID  `json:"objectId"`
}

type AuditFilter struct {
	From, To, Action string
	UserID           *uuid.UUID
	// Before blättert zurück: nur Einträge mit kleinerer Laufnummer.
	Before int64
	Limit  int
}

type AuditPage struct {
	Items []AuditEvent `json:"items"`
	// NextBefore ist der Wert für die nächste (ältere) Seite; 0 heißt keine weitere.
	NextBefore int64 `json:"nextBefore"`
	// Actors sind alle Mitarbeiter des Mandanten für den Filter.
	Actors []AuditActor `json:"actors"`
}

type AuditActor struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ListAuditEvents liefert das Protokoll seitenweise, neueste zuerst.
func ListAuditEvents(ctx context.Context, tx pgx.Tx, a database.Actor, f AuditFilter) (AuditPage, error) {
	v := customers.ValidationError{}
	for field, d := range map[string]string{"from": f.From, "to": f.To} {
		if d != "" {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				v[field] = "Ungültiges Datum (JJJJ-MM-TT)."
			}
		}
	}
	if len(v) > 0 {
		return AuditPage{}, v
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	var from, to, action *string
	if f.From != "" {
		from = &f.From
	}
	if f.To != "" {
		to = &f.To
	}
	if a := strings.TrimSpace(f.Action); a != "" {
		p := a + "%"
		action = &p
	}
	var before *int64
	if f.Before > 0 {
		before = &f.Before
	}
	rows, err := tx.Query(ctx, `
SELECT e.seq, e.id, e.created_at, e.actor_user_id, coalesce(nullif(u.display_name, ''), u.email, ''), e.action, e.object_type, e.object_id
FROM audit_events e
LEFT JOIN users u ON u.id = e.actor_user_id
WHERE e.tenant_id = $1
  AND ($2::date IS NULL OR (e.created_at AT TIME ZONE 'Europe/Berlin')::date >= $2::date)
  AND ($3::date IS NULL OR (e.created_at AT TIME ZONE 'Europe/Berlin')::date <= $3::date)
  AND ($4::text IS NULL OR e.action LIKE $4::text)
  AND ($5::uuid IS NULL OR e.actor_user_id = $5::uuid)
  AND ($6::bigint IS NULL OR e.seq < $6::bigint)
ORDER BY e.seq DESC
LIMIT $7`, a.TenantID, from, to, action, f.UserID, before, f.Limit+1)
	if err != nil {
		return AuditPage{}, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (e AuditEvent, err error) {
		err = r.Scan(&e.Seq, &e.ID, &e.CreatedAt, &e.ActorID, &e.Actor, &e.Action, &e.ObjectType, &e.ObjectID)
		return e, err
	})
	if err != nil {
		return AuditPage{}, err
	}
	page := AuditPage{Items: items}
	if len(items) > f.Limit {
		page.Items = items[:f.Limit]
		page.NextBefore = page.Items[f.Limit-1].Seq
	}
	if page.Items == nil {
		page.Items = []AuditEvent{}
	}
	rows, err = tx.Query(ctx, `
SELECT u.id, coalesce(nullif(u.display_name, ''), u.email)
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.tenant_id = $1 ORDER BY 2`, a.TenantID)
	if err != nil {
		return AuditPage{}, err
	}
	page.Actors, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x AuditActor, err error) {
		err = r.Scan(&x.ID, &x.Name)
		return x, err
	})
	if page.Actors == nil {
		page.Actors = []AuditActor{}
	}
	return page, err
}
