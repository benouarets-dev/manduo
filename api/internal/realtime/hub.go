// Package realtime verwaltet Live-Ereignisse, Präsenz und Lesestatus je Unterhaltung.
package realtime

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
)

type RoomKey struct {
	TenantID  uuid.UUID
	ScopeType string // "ticket" | "project"
	ScopeID   uuid.UUID
}

type PresenceUser struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
	Side   string    `json:"side"` // "staff" | "customer"
}

type Event struct {
	Type              string         `json:"type"` // "message" | "read" | "presence"
	MessageID         *uuid.UUID     `json:"messageId,omitempty"`
	Internal          bool           `json:"internal,omitempty"`
	UserID            *uuid.UUID     `json:"userId,omitempty"`
	Name              string         `json:"name,omitempty"`
	Side              string         `json:"side,omitempty"`
	LastReadMessageID *uuid.UUID     `json:"lastReadMessageId,omitempty"`
	ReadAt            *time.Time     `json:"readAt,omitempty"`
	Users             []PresenceUser `json:"users,omitempty"`
}

type Subscriber struct {
	id     uint64
	user   PresenceUser
	events chan []byte
}

func (s *Subscriber) Events() <-chan []byte { return s.events }

type Hub struct {
	mu     sync.RWMutex
	nextID uint64
	rooms  map[RoomKey]map[uint64]*Subscriber
}

func NewHub() *Hub {
	return &Hub{rooms: make(map[RoomKey]map[uint64]*Subscriber)}
}

func (h *Hub) Subscribe(key RoomKey, user PresenceUser) (*Subscriber, []PresenceUser) {
	h.mu.Lock()
	h.nextID++
	sub := &Subscriber{
		id:     h.nextID,
		user:   user,
		events: make(chan []byte, 16),
	}
	room := h.rooms[key]
	if room == nil {
		room = make(map[uint64]*Subscriber)
		h.rooms[key] = room
	}
	room[sub.id] = sub
	users := collectPresenceLocked(room)
	h.mu.Unlock()

	h.broadcastPresence(key, users)
	return sub, users
}

func (h *Hub) Unsubscribe(key RoomKey, sub *Subscriber) {
	h.mu.Lock()
	room := h.rooms[key]
	if room != nil {
		delete(room, sub.id)
		if len(room) == 0 {
			delete(h.rooms, key)
		}
	}
	users := collectPresenceLocked(room)
	h.mu.Unlock()

	if len(users) > 0 {
		h.broadcastPresence(key, users)
	}
}

func (h *Hub) PublishMessage(key RoomKey, messageID uuid.UUID, internal bool) {
	h.publish(key, Event{
		Type:      "message",
		MessageID: &messageID,
		Internal:  internal,
	}, internal)
}

func (h *Hub) PublishRead(key RoomKey, user PresenceUser, lastReadID uuid.UUID, readAt time.Time) {
	uid := user.UserID
	h.publish(key, Event{
		Type:              "read",
		UserID:            &uid,
		Name:              user.Name,
		Side:              user.Side,
		LastReadMessageID: &lastReadID,
		ReadAt:            &readAt,
	}, false)
}

func (h *Hub) broadcastPresence(key RoomKey, users []PresenceUser) {
	h.publish(key, Event{
		Type:  "presence",
		Users: users,
	}, false)
}

func (h *Hub) publish(key RoomKey, ev Event, staffOnly bool) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	h.mu.RLock()
	room := h.rooms[key]
	for _, sub := range room {
		if staffOnly && sub.user.Side != "staff" {
			continue
		}
		select {
		case sub.events <- data:
		default:
			// Langsamer Empfänger: neuer Stand kommt über das nächste Ereignis.
		}
	}
	h.mu.RUnlock()
}

func collectPresenceLocked(room map[uint64]*Subscriber) []PresenceUser {
	if len(room) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]PresenceUser, len(room))
	for _, sub := range room {
		seen[sub.user.UserID] = sub.user
	}
	out := make([]PresenceUser, 0, len(seen))
	for _, u := range seen {
		out = append(out, u)
	}
	return out
}
