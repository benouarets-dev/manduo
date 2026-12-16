package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// notificationBus stößt offene Glocken an, sobald für ihren Nutzer eine Benachrichtigung
// entsteht. Quelle ist der Postgres-Kanal manduo_notifications (Trigger auf notifications), so
// kommen auch Meldungen aus dem Worker-Prozess sofort an.
type notificationBus struct {
	pool *pgxpool.Pool
	// channel ist der Postgres-Kanal, Standard manduo_notifications.
	channel string
	once    sync.Once
	mu      sync.Mutex
	clients map[string]map[chan struct{}]struct{}
}

func notificationKey(tenant, user uuid.UUID) string { return tenant.String() + ":" + user.String() }

func (b *notificationBus) subscribe(key string) chan struct{} {
	b.once.Do(func() { go b.listen(context.Background()) })
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	if b.clients == nil {
		b.clients = map[string]map[chan struct{}]struct{}{}
	}
	if b.clients[key] == nil {
		b.clients[key] = map[chan struct{}]struct{}{}
	}
	b.clients[key][ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *notificationBus) unsubscribe(key string, ch chan struct{}) {
	b.mu.Lock()
	delete(b.clients[key], ch)
	if len(b.clients[key]) == 0 {
		delete(b.clients, key)
	}
	b.mu.Unlock()
}

func (b *notificationBus) publish(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.clients[key] {
		select {
		case ch <- struct{}{}:
		default: // Ein Signal reicht; die Glocke lädt ohnehin die ganze Liste.
		}
	}
}

// listen hält eine Verbindung mit LISTEN offen und verbindet sich nach Fehlern neu.
func (b *notificationBus) listen(ctx context.Context) {
	for ctx.Err() == nil {
		err := func() error {
			conn, err := b.pool.Acquire(ctx)
			if err != nil {
				return err
			}
			defer conn.Release()
			channel := b.channel
			if channel == "" {
				channel = "manduo_notifications"
			}
			if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
				return err
			}
			for {
				n, err := conn.Conn().WaitForNotification(ctx)
				if err != nil {
					// Die Verbindung ist nach einem Fehler in WaitForNotification nicht mehr sicher nutzbar.
					_ = conn.Conn().Close(ctx)
					return err
				}
				b.publish(n.Payload)
			}
		}()
		if err != nil && ctx.Err() == nil {
			time.Sleep(5 * time.Second)
		}
	}
}

// notificationEvents ist ein SSE-Strom für die Glocke: "changed" bei jeder neuen Benachrichtigung.
func (s *server) notificationEvents(w http.ResponseWriter, r *http.Request) {
	principal, tenant, _, err := s.prepare(w, r)
	if err != nil {
		s.writeProblem(w, err)
		return
	}
	var actor database.Actor
	if err := database.WithTenant(r.Context(), s.pool, principal, tenant, func(_ pgx.Tx, a database.Actor) error {
		actor = a
		return nil
	}); err != nil {
		s.writeProblem(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeProblem(w, fail(http.StatusInternalServerError, "streaming_unsupported"))
		return
	}
	key := notificationKey(actor.TenantID, actor.UserID)
	ch := s.notifications.subscribe(key)
	defer s.notifications.unsubscribe(key, ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": ready\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			_, _ = fmt.Fprint(w, "data: changed\n\n")
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
