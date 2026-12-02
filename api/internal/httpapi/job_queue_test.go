package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/jobs"
)

func TestM1WorkerTenantContextAndJobQueue(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tidA := uuid.MustParse(tenantA)
	tidB := uuid.MustParse(tenantB)

	// Kunden in beiden Mandanten anlegen, um strikte RLS-Trennung im Worker zu beweisen.
	st, custA := e.do("POST", "/v1/customers", userA, tenantA, `{"kind":"organization","name":"Worker Alpha GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer A: %d %v", st, custA)
	}
	st, custB := e.do("POST", "/v1/customers", userB, tenantB, `{"kind":"organization","name":"Worker Beta GmbH"}`)
	if st != http.StatusCreated {
		t.Fatalf("create customer B: %d %v", st, custB)
	}

	// 1. WithWorkerTenant lehnt uuid.Nil ab und isoliert strikt per RLS.
	if err := database.WithWorkerTenant(ctx, e.app, uuid.Nil, func(pgx.Tx, database.Actor) error { return nil }); !errors.Is(err, database.ErrNoAccess) {
		t.Fatalf("expected ErrNoAccess for nil tenant, got %v", err)
	}
	if err := database.WithWorkerTenant(ctx, e.app, tidA, func(tx pgx.Tx, a database.Actor) error {
		if a.TenantID != tidA || a.IsPortal() {
			t.Fatalf("unexpected worker actor: %+v", a)
		}
		var names []string
		rows, err := tx.Query(ctx, `SELECT display_name FROM customers`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				return err
			}
			names = append(names, n)
		}
		if len(names) != 1 || names[0] != "Worker Alpha GmbH" {
			t.Fatalf("worker saw wrong customers under RLS: %v", names)
		}
		return nil
	}); err != nil {
		t.Fatalf("WithWorkerTenant: %v", err)
	}

	// 2. Transaktionale Outbox: Rollback verwirft den vorgemerkten Job.
	rollbackErr := errors.New("abort tx")
	err := database.WithTenant(ctx, e.app, identity.Principal{Issuer: "dev", Subject: userA}, tidA, func(tx pgx.Tx, a database.Actor) error {
		if _, err := jobs.Enqueue(ctx, tx, a, jobs.Input{
			Kind:      "demo.sync",
			DedupeKey: "rollback-key",
			Payload:   map[string]string{"step": "rollback"},
		}); err != nil {
			return err
		}
		return rollbackErr
	})
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("expected rollbackErr, got %v", err)
	}
	if got := e.count(`SELECT count(*) FROM outbox_jobs`); got != 0 {
		t.Fatalf("rolled back job persisted: %d", got)
	}

	// 3. Deduplizierung innerhalb eines Mandanten und Trennung zwischen Mandanten.
	var jobA1, jobA2, jobB uuid.UUID
	if err := database.WithTenant(ctx, e.app, identity.Principal{Issuer: "dev", Subject: userA}, tidA, func(tx pgx.Tx, a database.Actor) error {
		var err error
		jobA1, err = jobs.Enqueue(ctx, tx, a, jobs.Input{
			Kind:        "demo.sync",
			DedupeKey:   "same-key",
			Payload:     map[string]string{"target": "alpha"},
			MaxAttempts: 2,
		})
		if err != nil {
			return err
		}
		jobA2, err = jobs.Enqueue(ctx, tx, a, jobs.Input{
			Kind:        "demo.sync",
			DedupeKey:   "same-key",
			Payload:     map[string]string{"target": "alpha-duplicate"},
			MaxAttempts: 2,
		})
		return err
	}); err != nil {
		t.Fatalf("enqueue tenant A: %v", err)
	}
	if jobA1 == uuid.Nil || jobA1 != jobA2 {
		t.Fatalf("expected dedupe to return identical id, got %s vs %s", jobA1, jobA2)
	}
	if err := database.WithTenant(ctx, e.app, identity.Principal{Issuer: "dev", Subject: userB}, tidB, func(tx pgx.Tx, a database.Actor) error {
		var err error
		jobB, err = jobs.Enqueue(ctx, tx, a, jobs.Input{
			Kind:        "demo.fail",
			DedupeKey:   "same-key",
			Payload:     map[string]string{"target": "beta"},
			MaxAttempts: 2,
		})
		return err
	}); err != nil {
		t.Fatalf("enqueue tenant B: %v", err)
	}
	if jobB == uuid.Nil || jobB == jobA1 {
		t.Fatalf("expected separate job for tenant B, got %s", jobB)
	}

	count, oldest, err := jobs.Backlog(ctx, e.app)
	if err != nil || count != 2 || oldest < 0 {
		t.Fatalf("unexpected backlog: count=%d oldest=%v err=%v", count, oldest, err)
	}

	// 4. Parallele Worker (SKIP LOCKED) + strikter Mandantenkontext im Handler.
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()

	var seenMu sync.Mutex
	seen := map[uuid.UUID]string{}

	w := jobs.Worker{Pool: e.app}
	w.Register("demo.sync", func(ctx context.Context, tx pgx.Tx, actor database.Actor, job jobs.Job) error {
		close(started)
		<-release
		var customerCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM customers`).Scan(&customerCount); err != nil {
			return err
		}
		if customerCount != 1 {
			t.Errorf("expected exactly 1 tenant customer inside job tx, got %d", customerCount)
		}
		var payload struct {
			Target string `json:"target"`
		}
		if err := json.Unmarshal(job.Payload, &payload); err != nil {
			return err
		}
		seenMu.Lock()
		seen[actor.TenantID] = payload.Target
		seenMu.Unlock()
		return nil
	})
	w.Register("demo.fail", func(ctx context.Context, tx pgx.Tx, actor database.Actor, job jobs.Job) error {
		return errors.New("temporary downstream failure")
	})

	done := make(chan error, 1)
	go func() {
		worked, err := w.Once(ctx)
		if err == nil && !worked {
			err = errors.New("expected jobA to be claimed")
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("worker ended early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not start jobA")
	}

	// Zweiter Worker darf jobA nicht doppelt ziehen, verarbeitet aber jobB (1. Fehlversuch -> retry).
	worked, err := w.Once(ctx)
	if err != nil || !worked {
		t.Fatalf("second worker should claim jobB: worked=%t err=%v", worked, err)
	}
	// Keine weiteren fälligen Jobs (jobA ist geleased, jobB wartet auf Backoff).
	if worked, err := w.Once(ctx); err != nil || worked {
		t.Fatalf("expected idle queue while jobA leased & jobB backed off: worked=%t err=%v", worked, err)
	}

	unblock()
	if err := <-done; err != nil {
		t.Fatalf("jobA failed: %v", err)
	}

	seenMu.Lock()
	if seen[tidA] != "alpha" {
		t.Fatalf("unexpected payload seen for tenant A: %+v", seen)
	}
	seenMu.Unlock()

	var statusA, statusB string
	var attemptsB int
	if err := e.owner.QueryRow(ctx, `SELECT status FROM outbox_jobs WHERE id = $1`, jobA1).Scan(&statusA); err != nil {
		t.Fatal(err)
	}
	if err := e.owner.QueryRow(ctx, `SELECT status, attempts FROM outbox_jobs WHERE id = $1`, jobB).Scan(&statusB, &attemptsB); err != nil {
		t.Fatal(err)
	}
	if statusA != "done" || statusB != "pending" || attemptsB != 1 {
		t.Fatalf("unexpected statuses: jobA=%s jobB=%s attemptsB=%d", statusA, statusB, attemptsB)
	}

	// 5. Backoff vorspulen -> 2. Fehlversuch führt zu Dead-Letter (status = 'failed').
	if _, err := e.owner.Exec(ctx, `UPDATE outbox_jobs SET next_attempt_at = now() - interval '1 second' WHERE id = $1`, jobB); err != nil {
		t.Fatal(err)
	}
	if worked, err := w.Once(ctx); err != nil || !worked {
		t.Fatalf("retry jobB: worked=%t err=%v", worked, err)
	}
	var lastErr string
	if err := e.owner.QueryRow(ctx, `SELECT status, attempts, last_error FROM outbox_jobs WHERE id = $1`, jobB).Scan(&statusB, &attemptsB, &lastErr); err != nil {
		t.Fatal(err)
	}
	if statusB != "failed" || attemptsB != 2 || lastErr != "temporary downstream failure" {
		t.Fatalf("expected dead-letter after 2 attempts, got status=%s attempts=%d err=%q", statusB, attemptsB, lastErr)
	}
}
