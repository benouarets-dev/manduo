package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var errUnknownHost = customers.ValidationError{"hostUserIds": "Nur Mitarbeiter des eigenen Unternehmens können zugeordnet werden."}

// availability sind die belegten Zeiten für eine Terminart. Ohne zugeordnete Mitarbeiter gilt
// alles gemeinsam; mit Mitarbeitern blockieren gemeinsame Zeiten (Buchungen ohne Mitarbeiter,
// Kalender der Terminart) alle, die übrigen nur den jeweiligen Mitarbeiter.
type availability struct {
	common []Interval
	// hosts sind die Mitarbeiter, deren Kalender sich abfragen ließ, in ihrer Reihenfolge.
	hosts  []uuid.UUID
	byHost map[uuid.UUID][]Interval
}

// anyone steht für „frei, ohne Mitarbeiter“ bei Terminarten ohne zugeordnete Mitarbeiter.
var anyone = uuid.Nil

// loadSchedule liest Verfügbarkeitsfenster, Ausnahmen und bestehende Buchungen eines Zeitraums.
func loadSchedule(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, from, to time.Time) (schedulePayload, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT public_booking_schedule_data($1, $2, $3)`, tenantID, from, to).Scan(&raw); err != nil {
		return schedulePayload{}, err
	}
	var sched schedulePayload
	return sched, json.Unmarshal(raw, &sched)
}

// loadHosts liefert die Mitarbeiter einer Terminart, die noch zum Mandanten gehören.
func loadHosts(ctx context.Context, pool *pgxpool.Pool, tenantID, eventTypeID uuid.UUID) ([]uuid.UUID, error) {
	hosts := []uuid.UUID{}
	err := database.WithWorkerTenant(ctx, pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT h.user_id
FROM booking_event_type_hosts h
JOIN memberships m ON m.tenant_id = h.tenant_id AND m.user_id = h.user_id
WHERE h.tenant_id = $1 AND h.event_type_id = $2
ORDER BY h.position, h.user_id`, tenantID, eventTypeID)
		if err != nil {
			return err
		}
		hosts, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	return hosts, err
}

// gatherAvailability fasst Buchungen und externe Kalender zusammen. exclude ist eine Buchung,
// die beim Verschieben nicht mit sich selbst kollidiert. Lässt sich der Kalender eines
// Mitarbeiters nicht lesen, gilt er als belegt; sind alle unerreichbar, meldet es einen Fehler.
func gatherAvailability(ctx context.Context, ext ExternalCalendar, sched schedulePayload, tenantID, eventTypeID uuid.UUID,
	hosts []uuid.UUID, from, to time.Time, exclude uuid.UUID) (availability, error) {
	out := availability{byHost: map[uuid.UUID][]Interval{}}
	assigned := map[uuid.UUID]bool{}
	for _, h := range hosts {
		assigned[h] = true
	}
	for _, b := range sched.Busy {
		if exclude != uuid.Nil && b.ID == exclude {
			continue
		}
		iv := Interval{
			Start: b.StartsAt.Add(-time.Duration(b.BufferBefore) * time.Minute),
			End:   b.EndsAt.Add(time.Duration(b.BufferAfter) * time.Minute),
		}
		switch {
		case len(hosts) == 0 || b.HostUserID == nil:
			out.common = append(out.common, iv)
		case assigned[*b.HostUserID]:
			out.byHost[*b.HostUserID] = append(out.byHost[*b.HostUserID], iv)
		}
	}
	if ext == nil {
		out.hosts = hosts
		return out, nil
	}
	shared, err := ext.Busy(ctx, tenantID, eventTypeID, from, to, exclude)
	if err != nil {
		return availability{}, fmt.Errorf("%w: %v", ErrCalendarUnavailable, err)
	}
	out.common = append(out.common, shared...)
	var lastErr error
	for _, h := range hosts {
		busy, err := ext.HostBusy(ctx, tenantID, h, from, to, exclude)
		if err != nil {
			lastErr = err
			continue
		}
		out.byHost[h] = append(out.byHost[h], busy...)
		out.hosts = append(out.hosts, h)
	}
	if len(hosts) > 0 && len(out.hosts) == 0 {
		return availability{}, fmt.Errorf("%w: %v", ErrCalendarUnavailable, lastErr)
	}
	return out, nil
}

// free liefert die Mitarbeiter, die im Zeitraum frei sind; ohne zugeordnete Mitarbeiter
// steht anyone für einen freien Slot.
func (a availability) free(start, end time.Time, bufBefore, bufAfter time.Duration, hostsConfigured bool) []uuid.UUID {
	if overlapsBusy(a.common, start, end, bufBefore, bufAfter) {
		return nil
	}
	if !hostsConfigured {
		return []uuid.UUID{anyone}
	}
	var out []uuid.UUID
	for _, h := range a.hosts {
		if !overlapsBusy(a.byHost[h], start, end, bufBefore, bufAfter) {
			out = append(out, h)
		}
	}
	return out
}

// roundRobin ordnet freie Mitarbeiter: zuerst wer für diese Terminart noch nie oder am längsten
// nicht gebucht wurde; bei Gleichstand gilt die Reihenfolge der Terminart.
func roundRobin(ctx context.Context, pool *pgxpool.Pool, tenantID, eventTypeID uuid.UUID, candidates []uuid.UUID) ([]uuid.UUID, error) {
	last := map[uuid.UUID]time.Time{}
	err := database.WithWorkerTenant(ctx, pool, tenantID, func(tx pgx.Tx, _ database.Actor) error {
		rows, err := tx.Query(ctx, `
SELECT host_user_id, max(created_at)
FROM bookings
WHERE tenant_id = $1 AND event_type_id = $2 AND host_user_id = ANY($3)
GROUP BY host_user_id`, tenantID, eventTypeID, candidates)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var at time.Time
			if err := rows.Scan(&id, &at); err != nil {
				return err
			}
			last[id] = at
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	ordered := append([]uuid.UUID(nil), candidates...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, aok := last[ordered[i]]
		b, bok := last[ordered[j]]
		if aok != bok {
			return !aok
		}
		return a.Before(b)
	})
	return ordered, nil
}

// pickHosts liefert die freien Mitarbeiter für einen Zeitraum in Round-Robin-Reihenfolge;
// prefer (etwa der bisherige Mitarbeiter beim Verschieben) steht vorn, wenn er frei ist.
// Ohne zugeordnete Mitarbeiter ist das Ergebnis [anyone] oder leer.
func pickHosts(ctx context.Context, pool *pgxpool.Pool, ext ExternalCalendar, tenantID uuid.UUID, ev EventType,
	start, end time.Time, exclude, prefer uuid.UUID) ([]uuid.UUID, error) {
	hosts, err := loadHosts(ctx, pool, tenantID, ev.ID)
	if err != nil {
		return nil, err
	}
	bufBefore := time.Duration(ev.BufferBeforeMinutes) * time.Minute
	bufAfter := time.Duration(ev.BufferAfterMinutes) * time.Minute
	from, to := start.Add(-bufBefore-time.Hour), end.Add(bufAfter+time.Hour)
	sched, err := loadSchedule(ctx, pool, tenantID, from, to)
	if err != nil {
		return nil, err
	}
	avail, err := gatherAvailability(ctx, ext, sched, tenantID, ev.ID, hosts, from, to, exclude)
	if err != nil {
		return nil, err
	}
	free := avail.free(start, end, bufBefore, bufAfter, len(hosts) > 0)
	if len(hosts) == 0 || len(free) == 0 {
		return free, nil
	}
	ordered, err := roundRobin(ctx, pool, tenantID, ev.ID, free)
	if err != nil {
		return nil, err
	}
	for i, h := range ordered {
		if h == prefer && i > 0 {
			ordered = append([]uuid.UUID{h}, append(ordered[:i:i], ordered[i+1:]...)...)
			break
		}
	}
	return ordered, nil
}

// hostArg übergibt einen Mitarbeiter an SQL; anyone wird zu NULL.
func hostArg(h uuid.UUID) *uuid.UUID {
	if h == anyone {
		return nil
	}
	return &h
}

// loadEventHosts ergänzt die Mitarbeiter aller Terminarten des Mandanten.
func loadEventHosts(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, events []EventType) error {
	rows, err := tx.Query(ctx, `
SELECT event_type_id, user_id FROM booking_event_type_hosts
WHERE tenant_id = $1 ORDER BY position, user_id`, tenantID)
	if err != nil {
		return err
	}
	defer rows.Close()
	byEvent := map[uuid.UUID][]uuid.UUID{}
	for rows.Next() {
		var ev, user uuid.UUID
		if err := rows.Scan(&ev, &user); err != nil {
			return err
		}
		byEvent[ev] = append(byEvent[ev], user)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range events {
		events[i].HostUserIDs = byEvent[events[i].ID]
		if events[i].HostUserIDs == nil {
			events[i].HostUserIDs = []uuid.UUID{}
		}
	}
	return nil
}

// saveEventHosts ersetzt die Mitarbeiter einer Terminart; nur Mitglieder des Mandanten sind zulässig.
func saveEventHosts(ctx context.Context, tx pgx.Tx, tenantID, eventTypeID uuid.UUID, hosts []uuid.UUID) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	unique := []uuid.UUID{}
	for _, h := range hosts {
		if h != uuid.Nil && !seen[h] {
			seen[h] = true
			unique = append(unique, h)
		}
	}
	var members int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM memberships WHERE tenant_id = $1 AND user_id = ANY($2)`,
		tenantID, unique).Scan(&members); err != nil {
		return nil, err
	}
	if members != len(unique) {
		return nil, errUnknownHost
	}
	if _, err := tx.Exec(ctx, `DELETE FROM booking_event_type_hosts WHERE tenant_id = $1 AND event_type_id = $2`, tenantID, eventTypeID); err != nil {
		return nil, err
	}
	for i, h := range unique {
		if _, err := tx.Exec(ctx, `
INSERT INTO booking_event_type_hosts (tenant_id, event_type_id, user_id, position) VALUES ($1, $2, $3, $4)`,
			tenantID, eventTypeID, h, i); err != nil {
			return nil, err
		}
	}
	return unique, nil
}
