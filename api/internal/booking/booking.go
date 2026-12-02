// Package booking bildet M16 Kalender & Terminbuchung (Cal.eu-Nachbau) in Manduo ab:
// Terminarten, Wochenverfügbarkeit, Datums-Ausnahmen, Echtzeit-Slot-Engine,
// transaktionaler Doppelbuchungsschutz und RFC-5545 iCalendar (.ics) Export.
package booking

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrDuplicate       = errors.New("slug or date already exists")
	ErrSlotUnavailable = errors.New("requested time slot is no longer available")
	ErrInUse           = errors.New("event type has existing bookings")
	// ErrCalendarUnavailable: Der angebundene Kalender ließ sich nicht abfragen. Ohne
	// Abgleich bietet Manduo keine Zeiten an, um Doppelbuchungen auszuschließen.
	ErrCalendarUnavailable = errors.New("external calendar unavailable")
)

// Interval ist ein belegter Zeitraum in einem externen Kalender.
type Interval struct {
	Start time.Time
	End   time.Time
}

// ExternalCalendar gleicht Termine einer Terminart mit einem angebundenen Kalender ab (z. B. Outlook).
// Busy liefert nil, wenn der Terminart kein Kalender zugeordnet ist; HostBusy liefert nil, wenn
// der Mitarbeiter keinen persönlichen Kalender verbunden hat. exclude ist eine Buchung, deren
// eigener Kalendertermin beim Verschieben nicht als Konflikt zählt.
type ExternalCalendar interface {
	Busy(ctx context.Context, tenantID, eventTypeID uuid.UUID, from, to time.Time, exclude uuid.UUID) ([]Interval, error)
	HostBusy(ctx context.Context, tenantID, userID uuid.UUID, from, to time.Time, exclude uuid.UUID) ([]Interval, error)
}

var (
	eventSlugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	hexColorRe  = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

type Question struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text | textarea | select | checkbox
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type EventType struct {
	ID                   uuid.UUID  `json:"id"`
	Slug                 string     `json:"slug"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	DurationMinutes      int        `json:"durationMinutes"`
	BufferBeforeMinutes  int        `json:"bufferBeforeMinutes"`
	BufferAfterMinutes   int        `json:"bufferAfterMinutes"`
	MinNoticeMinutes     int        `json:"minNoticeMinutes"`
	MaxAdvanceDays       int        `json:"maxAdvanceDays"`
	SlotIntervalMinutes  int        `json:"slotIntervalMinutes"`
	LocationType         string     `json:"locationType"`
	LocationValue        string     `json:"locationValue"`
	Timezone             string     `json:"timezone"`
	TimezoneMode         string     `json:"timezoneMode"`
	Color                string     `json:"color"`
	RequiresConfirmation bool       `json:"requiresConfirmation"`
	CreateRequest        bool       `json:"createRequest"`
	Questions            []Question `json:"questions"`
	Active               bool       `json:"active"`
	Favorite             bool       `json:"favorite"`
	OutlookCalendarID    *uuid.UUID `json:"outlookCalendarId,omitempty"`
	TeamsMeeting         bool       `json:"teamsMeeting"`
	// HostUserIDs sind die Mitarbeiter der Terminart; leer heißt: ohne Mitarbeiterzuordnung.
	// Öffentliche Antworten lassen das Feld weg, damit keine Nutzer-IDs nach außen gehen.
	HostUserIDs []uuid.UUID `json:"hostUserIds,omitempty"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}

type EventTypeInput struct {
	Slug                 string     `json:"slug"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	DurationMinutes      int        `json:"durationMinutes"`
	BufferBeforeMinutes  int        `json:"bufferBeforeMinutes"`
	BufferAfterMinutes   int        `json:"bufferAfterMinutes"`
	MinNoticeMinutes     int        `json:"minNoticeMinutes"`
	MaxAdvanceDays       int        `json:"maxAdvanceDays"`
	SlotIntervalMinutes  int        `json:"slotIntervalMinutes"`
	LocationType         string     `json:"locationType"`
	LocationValue        string     `json:"locationValue"`
	Timezone             string     `json:"timezone"`
	TimezoneMode         string     `json:"timezoneMode"`
	Color                string     `json:"color"`
	RequiresConfirmation bool       `json:"requiresConfirmation"`
	CreateRequest        *bool      `json:"createRequest"`
	Questions            []Question `json:"questions"`
	Active               *bool      `json:"active"`
	OutlookCalendarID    *uuid.UUID `json:"outlookCalendarId"`
	TeamsMeeting         *bool      `json:"teamsMeeting"`
	// HostUserIDs ersetzt die Mitarbeiter; nil lässt sie unverändert.
	HostUserIDs *[]uuid.UUID `json:"hostUserIds"`
}

type AvailabilityWindow struct {
	Weekday     int `json:"weekday"` // 0 = So .. 6 = Sa
	StartMinute int `json:"startMinute"`
	EndMinute   int `json:"endMinute"`
}

type DateOverride struct {
	ID            uuid.UUID `json:"id"`
	Date          string    `json:"date"`
	IsUnavailable bool      `json:"isUnavailable"`
	StartMinute   *int      `json:"startMinute,omitempty"`
	EndMinute     *int      `json:"endMinute,omitempty"`
	Note          string    `json:"note"`
}

type DateOverrideInput struct {
	Date          string `json:"date"`
	IsUnavailable bool   `json:"isUnavailable"`
	StartMinute   *int   `json:"startMinute,omitempty"`
	EndMinute     *int   `json:"endMinute,omitempty"`
	Note          string `json:"note"`
}

type Booking struct {
	ID                 uuid.UUID         `json:"id"`
	EventTypeID        uuid.UUID         `json:"eventTypeId"`
	EventTitle         string            `json:"eventTitle"`
	EventSlug          string            `json:"eventSlug"`
	CustomerID         *uuid.UUID        `json:"customerId,omitempty"`
	CustomerName       string            `json:"customerName,omitempty"`
	RequestID          *uuid.UUID        `json:"requestId,omitempty"`
	Number             string            `json:"number"`
	Status             string            `json:"status"`
	StartsAt           time.Time         `json:"startsAt"`
	EndsAt             time.Time         `json:"endsAt"`
	Timezone           string            `json:"timezone"`
	GuestName          string            `json:"guestName"`
	GuestEmail         string            `json:"guestEmail"`
	GuestPhone         string            `json:"guestPhone"`
	GuestCompany       string            `json:"guestCompany"`
	Notes              string            `json:"notes"`
	Answers            map[string]string `json:"answers"`
	Location           string            `json:"location"`
	CancelledAt        *time.Time        `json:"cancelledAt,omitempty"`
	CancellationReason string            `json:"cancellationReason"`
	CreatedAt          time.Time         `json:"createdAt"`
	// OutlookSyncStatus: none, synced oder failed (Termin im Outlook-Kalender).
	OutlookSyncStatus string `json:"outlookSyncStatus"`
	OutlookSyncError  string `json:"outlookSyncError"`
	TeamsJoinURL      string `json:"teamsJoinUrl"`
	// HostUserID ist der per Round Robin zugewiesene Mitarbeiter.
	HostUserID *uuid.UUID `json:"hostUserId,omitempty"`
	HostName   string     `json:"hostName"`
}

type PublicProfile struct {
	TenantSlug      string      `json:"tenantSlug"`
	TenantName      string      `json:"tenantName"`
	Accent          string      `json:"accent"`
	Secondary       string      `json:"secondary"`
	LogoURL         string      `json:"logoUrl"`
	HasUploadedLogo bool        `json:"hasUploadedLogo"`
	LogoMime        string      `json:"logoMime"`
	Website         string      `json:"website"`
	EventTypes      []EventType `json:"eventTypes"`
}

type Slot struct {
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Date     string    `json:"date"`
	Label    string    `json:"label"`
}

type PublicBookInput struct {
	StartsAt     string            `json:"startsAt"`
	Timezone     string            `json:"timezone"`
	GuestName    string            `json:"guestName"`
	GuestEmail   string            `json:"guestEmail"`
	GuestPhone   string            `json:"guestPhone"`
	GuestCompany string            `json:"guestCompany"`
	Notes        string            `json:"notes"`
	Answers      map[string]string `json:"answers"`
}

type PublicBookingReceipt struct {
	ID          uuid.UUID  `json:"id"`
	Number      string     `json:"number"`
	Status      string     `json:"status"`
	EventTitle  string     `json:"eventTitle"`
	TenantName  string     `json:"tenantName"`
	StartsAt    time.Time  `json:"startsAt"`
	EndsAt      time.Time  `json:"endsAt"`
	Timezone    string     `json:"timezone"`
	Location    string     `json:"location"`
	GuestName   string     `json:"guestName"`
	GuestEmail  string     `json:"guestEmail"`
	ManageToken string     `json:"manageToken"`
	CustomerID  *uuid.UUID `json:"customerId,omitempty"`
	RequestID   *uuid.UUID `json:"requestId,omitempty"`
	TenantID    uuid.UUID  `json:"-"`
}

type PublicManagedBooking struct {
	ID                 uuid.UUID  `json:"id"`
	TenantSlug         string     `json:"tenantSlug"`
	TenantName         string     `json:"tenantName"`
	EventSlug          string     `json:"eventSlug"`
	EventTitle         string     `json:"eventTitle"`
	Number             string     `json:"number"`
	Status             string     `json:"status"`
	StartsAt           time.Time  `json:"startsAt"`
	EndsAt             time.Time  `json:"endsAt"`
	Timezone           string     `json:"timezone"`
	GuestName          string     `json:"guestName"`
	GuestEmail         string     `json:"guestEmail"`
	GuestPhone         string     `json:"guestPhone"`
	GuestCompany       string     `json:"guestCompany"`
	Notes              string     `json:"notes"`
	Location           string     `json:"location"`
	CancelledAt        *time.Time `json:"cancelledAt,omitempty"`
	CancellationReason string     `json:"cancellationReason"`
	TenantID           uuid.UUID  `json:"-"`
}

func defaultWeekdayWindows() []AvailabilityWindow {
	// Mo–Fr 09:00–17:00 als sinnvoller Standard, wenn noch keine Verfügbarkeit gepflegt wurde.
	out := make([]AvailabilityWindow, 0, 5)
	for d := 1; d <= 5; d++ {
		out = append(out, AvailabilityWindow{Weekday: d, StartMinute: 9 * 60, EndMinute: 17 * 60})
	}
	return out
}

func normalizeEventInput(in *EventTypeInput) (bool, bool, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.LocationType = strings.ToLower(strings.TrimSpace(in.LocationType))
	in.LocationValue = strings.TrimSpace(in.LocationValue)
	in.Timezone = strings.TrimSpace(in.Timezone)
	in.TimezoneMode = strings.TrimSpace(in.TimezoneMode)
	in.Color = strings.TrimSpace(in.Color)
	if in.DurationMinutes == 0 {
		in.DurationMinutes = 30
	}
	if in.MaxAdvanceDays == 0 {
		in.MaxAdvanceDays = 60
	}
	if in.SlotIntervalMinutes == 0 {
		in.SlotIntervalMinutes = 15
	}
	if in.LocationType == "" {
		in.LocationType = "video"
	}
	if in.Timezone == "" {
		in.Timezone = "Europe/Berlin"
	}
	if in.Color == "" {
		in.Color = "#0052CC"
	}
	createReq := true
	if in.CreateRequest != nil {
		createReq = *in.CreateRequest
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}

	v := customers.ValidationError{}
	if !eventSlugRe.MatchString(in.Slug) {
		v["slug"] = "Ungültiger URL-Slug (Kleinbuchstaben, Ziffern und Bindestriche)."
	}
	if in.Title == "" {
		v["title"] = "Titel ist erforderlich."
	} else if utf8.RuneCountInString(in.Title) > 120 {
		v["title"] = "Höchstens 120 Zeichen."
	}
	if in.DurationMinutes < 5 || in.DurationMinutes > 480 {
		v["durationMinutes"] = "Dauer zwischen 5 und 480 Minuten."
	}
	if in.BufferBeforeMinutes < 0 || in.BufferBeforeMinutes > 240 {
		v["bufferBeforeMinutes"] = "Puffer zwischen 0 und 240 Minuten."
	}
	if in.BufferAfterMinutes < 0 || in.BufferAfterMinutes > 240 {
		v["bufferAfterMinutes"] = "Puffer zwischen 0 und 240 Minuten."
	}
	if in.MinNoticeMinutes < 0 || in.MinNoticeMinutes > 43200 {
		v["minNoticeMinutes"] = "Vorlauf zwischen 0 und 43200 Minuten."
	}
	if in.MaxAdvanceDays < 1 || in.MaxAdvanceDays > 365 {
		v["maxAdvanceDays"] = "Buchungshorizont zwischen 1 und 365 Tagen."
	}
	if in.SlotIntervalMinutes < 5 || in.SlotIntervalMinutes > 120 {
		v["slotIntervalMinutes"] = "Slot-Intervall zwischen 5 und 120 Minuten."
	}
	switch in.LocationType {
	case "video", "phone", "in_person", "custom":
	default:
		v["locationType"] = "Erlaubt sind video, phone, in_person oder custom."
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		v["timezone"] = "Unbekannte IANA-Zeitzone."
	}
	if in.TimezoneMode != "" && in.TimezoneMode != "fixed" && in.TimezoneMode != "visitor" {
		v["timezoneMode"] = "Bitte wähle die Zeitzone des Besuchers oder die festgelegte Zeitzone."
	}
	if !hexColorRe.MatchString(in.Color) {
		v["color"] = "Farbe als Hex-Wert (#RRGGBB) erwartet."
	}
	if len(v) > 0 {
		return false, false, v
	}
	if in.Questions == nil {
		in.Questions = []Question{}
	}
	return createReq, active, nil
}

func scanEventType(row pgx.Row) (EventType, error) {
	var e EventType
	var qRaw []byte
	err := row.Scan(
		&e.ID, &e.Slug, &e.Title, &e.Description, &e.DurationMinutes,
		&e.BufferBeforeMinutes, &e.BufferAfterMinutes,
		&e.MinNoticeMinutes, &e.MaxAdvanceDays, &e.SlotIntervalMinutes,
		&e.LocationType, &e.LocationValue, &e.Timezone, &e.Color,
		&e.RequiresConfirmation, &e.CreateRequest, &qRaw, &e.Active,
		&e.CreatedAt, &e.UpdatedAt, &e.TimezoneMode, &e.Favorite,
		&e.OutlookCalendarID, &e.TeamsMeeting,
	)
	if err != nil {
		return EventType{}, err
	}
	e.Questions = []Question{}
	if len(qRaw) > 0 {
		_ = json.Unmarshal(qRaw, &e.Questions)
	}
	return e, nil
}

func ListEventTypes(ctx context.Context, tx pgx.Tx, a database.Actor) ([]EventType, error) {
	rows, err := tx.Query(ctx, `
SELECT id, slug, title, description, duration_minutes,
       buffer_before_minutes, buffer_after_minutes,
       min_notice_minutes, max_advance_days, slot_interval_minutes,
       location_type, location_value, timezone, color,
       requires_confirmation, create_request, questions, active,
       created_at, updated_at, timezone_mode, favorite,
       outlook_calendar_id, teams_meeting
FROM booking_event_types
WHERE tenant_id = $1
ORDER BY active DESC, duration_minutes ASC, title ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventType{}
	for rows.Next() {
		item, err := scanEventType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, loadEventHosts(ctx, tx, a.TenantID, out)
}

// withHosts speichert (falls angegeben) und lädt die Mitarbeiter einer Terminart.
func withHosts(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, ev EventType, hosts *[]uuid.UUID) (EventType, error) {
	if hosts != nil {
		if _, err := saveEventHosts(ctx, tx, tenantID, ev.ID, *hosts); err != nil {
			return EventType{}, err
		}
	}
	list := []EventType{ev}
	if err := loadEventHosts(ctx, tx, tenantID, list); err != nil {
		return EventType{}, err
	}
	return list[0], nil
}

func CreateEventType(ctx context.Context, tx pgx.Tx, a database.Actor, in EventTypeInput) (EventType, error) {
	createReq, active, err := normalizeEventInput(&in)
	if err != nil {
		return EventType{}, err
	}
	teams := in.TeamsMeeting == nil || *in.TeamsMeeting
	qJSON, _ := json.Marshal(in.Questions)
	ev, err := scanEventType(tx.QueryRow(ctx, `
INSERT INTO booking_event_types (
  tenant_id, slug, title, description, duration_minutes,
  buffer_before_minutes, buffer_after_minutes, min_notice_minutes,
  max_advance_days, slot_interval_minutes, location_type, location_value,
  timezone, color, requires_confirmation, create_request, questions, active, timezone_mode,
  outlook_calendar_id, teams_meeting
)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb,$18,COALESCE(NULLIF($19, ''), 'fixed'),$20,$21)
RETURNING id, slug, title, description, duration_minutes,
          buffer_before_minutes, buffer_after_minutes,
          min_notice_minutes, max_advance_days, slot_interval_minutes,
          location_type, location_value, timezone, color,
          requires_confirmation, create_request, questions, active,
          created_at, updated_at, timezone_mode, favorite,
          outlook_calendar_id, teams_meeting`,
		a.TenantID, in.Slug, in.Title, in.Description, in.DurationMinutes,
		in.BufferBeforeMinutes, in.BufferAfterMinutes, in.MinNoticeMinutes,
		in.MaxAdvanceDays, in.SlotIntervalMinutes, in.LocationType, in.LocationValue,
		in.Timezone, in.Color, in.RequiresConfirmation, createReq, qJSON, active, in.TimezoneMode,
		in.OutlookCalendarID, teams))
	if err != nil {
		return EventType{}, eventTypeWriteError(err)
	}
	if ev, err = withHosts(ctx, tx, a.TenantID, ev, in.HostUserIDs); err != nil {
		return EventType{}, err
	}
	if err := database.Audit(ctx, tx, a, "booking_event_type.created", "booking_event_type", ev.ID); err != nil {
		return EventType{}, err
	}
	return ev, nil
}

func UpdateEventType(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in EventTypeInput, expected time.Time) (EventType, error) {
	createReq, active, err := normalizeEventInput(&in)
	if err != nil {
		return EventType{}, err
	}
	teams := in.TeamsMeeting == nil || *in.TeamsMeeting
	if !expected.IsZero() {
		var updatedAt time.Time
		err := tx.QueryRow(ctx, `
SELECT updated_at FROM booking_event_types WHERE tenant_id=$1 AND id=$2 FOR UPDATE`,
			a.TenantID, id).Scan(&updatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return EventType{}, ErrNotFound
		}
		if err != nil {
			return EventType{}, err
		}
		if !updatedAt.Equal(expected) {
			return EventType{}, customers.ErrStale
		}
	}
	qJSON, _ := json.Marshal(in.Questions)
	ev, err := scanEventType(tx.QueryRow(ctx, `
UPDATE booking_event_types
SET slug = $3, title = $4, description = $5, duration_minutes = $6,
    buffer_before_minutes = $7, buffer_after_minutes = $8, min_notice_minutes = $9,
    max_advance_days = $10, slot_interval_minutes = $11, location_type = $12,
    location_value = $13, timezone = $14, color = $15,
    requires_confirmation = $16, create_request = $17, questions = $18::jsonb,
    active = $19, updated_at = clock_timestamp(),
    timezone_mode = COALESCE(NULLIF($20, ''), timezone_mode),
    outlook_calendar_id = $21, teams_meeting = $22
WHERE tenant_id = $1 AND id = $2
RETURNING id, slug, title, description, duration_minutes,
          buffer_before_minutes, buffer_after_minutes,
          min_notice_minutes, max_advance_days, slot_interval_minutes,
          location_type, location_value, timezone, color,
          requires_confirmation, create_request, questions, active,
          created_at, updated_at, timezone_mode, favorite,
          outlook_calendar_id, teams_meeting`,
		a.TenantID, id, in.Slug, in.Title, in.Description, in.DurationMinutes,
		in.BufferBeforeMinutes, in.BufferAfterMinutes, in.MinNoticeMinutes,
		in.MaxAdvanceDays, in.SlotIntervalMinutes, in.LocationType, in.LocationValue,
		in.Timezone, in.Color, in.RequiresConfirmation, createReq, qJSON, active, in.TimezoneMode,
		in.OutlookCalendarID, teams))
	if errors.Is(err, pgx.ErrNoRows) {
		return EventType{}, ErrNotFound
	}
	if err != nil {
		return EventType{}, eventTypeWriteError(err)
	}
	if ev, err = withHosts(ctx, tx, a.TenantID, ev, in.HostUserIDs); err != nil {
		return EventType{}, err
	}
	if err := database.Audit(ctx, tx, a, "booking_event_type.updated", "booking_event_type", ev.ID); err != nil {
		return EventType{}, err
	}
	return ev, nil
}

func eventTypeWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrDuplicate
		case "23503":
			return customers.ValidationError{"outlookCalendarId": "Der gewählte Outlook-Kalender existiert nicht."}
		}
	}
	return err
}

func SetEventTypeFavorite(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, favorite bool) error {
	// Serialize replacements within one tenant so only one favorite is visible.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"booking/favorite/"+a.TenantID.String()); err != nil {
		return err
	}
	var current bool
	err := tx.QueryRow(ctx, `
SELECT favorite FROM booking_event_types WHERE tenant_id=$1 AND id=$2 FOR UPDATE`,
		a.TenantID, id).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil || current == favorite {
		return err
	}
	if favorite {
		if _, err := tx.Exec(ctx, `
UPDATE booking_event_types SET favorite=false WHERE tenant_id=$1 AND favorite`, a.TenantID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE booking_event_types SET favorite=$3 WHERE tenant_id=$1 AND id=$2`, a.TenantID, id, favorite); err != nil {
		return err
	}
	action := "booking_event_type.favorite_removed"
	if favorite {
		action = "booking_event_type.favorited"
	}
	return database.Audit(ctx, tx, a, action, "booking_event_type", id)
}

func DeleteEventType(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM booking_event_types WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrInUse
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "booking_event_type.deleted", "booking_event_type", id)
}

func ListAvailabilities(ctx context.Context, tx pgx.Tx, a database.Actor) ([]AvailabilityWindow, error) {
	rows, err := tx.Query(ctx, `
SELECT weekday, start_minute, end_minute
FROM booking_availabilities
WHERE tenant_id = $1
ORDER BY weekday ASC, start_minute ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AvailabilityWindow{}
	for rows.Next() {
		var w AvailabilityWindow
		if err := rows.Scan(&w.Weekday, &w.StartMinute, &w.EndMinute); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return defaultWeekdayWindows(), nil
	}
	return out, nil
}

func ReplaceAvailabilities(ctx context.Context, tx pgx.Tx, a database.Actor, windows []AvailabilityWindow) ([]AvailabilityWindow, error) {
	v := customers.ValidationError{}
	for i, w := range windows {
		if w.Weekday < 0 || w.Weekday > 6 {
			v["windows"] = fmt.Sprintf("Ungültiger Wochentag an Position %d.", i+1)
			break
		}
		if w.StartMinute < 0 || w.StartMinute > 1439 || w.EndMinute < 1 || w.EndMinute > 1440 || w.EndMinute <= w.StartMinute {
			v["windows"] = fmt.Sprintf("Ungültiges Zeitfenster an Position %d.", i+1)
			break
		}
	}
	if len(v) > 0 {
		return nil, v
	}
	if _, err := tx.Exec(ctx, `DELETE FROM booking_availabilities WHERE tenant_id = $1`, a.TenantID); err != nil {
		return nil, err
	}
	for _, w := range windows {
		if _, err := tx.Exec(ctx, `
INSERT INTO booking_availabilities (tenant_id, weekday, start_minute, end_minute)
VALUES ($1, $2, $3, $4)`, a.TenantID, w.Weekday, w.StartMinute, w.EndMinute); err != nil {
			return nil, err
		}
	}
	if err := database.Audit(ctx, tx, a, "booking_availability.updated", "tenant", a.TenantID); err != nil {
		return nil, err
	}
	return ListAvailabilities(ctx, tx, a)
}

func ListOverrides(ctx context.Context, tx pgx.Tx, a database.Actor) ([]DateOverride, error) {
	rows, err := tx.Query(ctx, `
SELECT id, to_char(override_date, 'YYYY-MM-DD'), is_unavailable, start_minute, end_minute, note
FROM booking_date_overrides
WHERE tenant_id = $1
ORDER BY override_date ASC`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DateOverride{}
	for rows.Next() {
		var o DateOverride
		if err := rows.Scan(&o.ID, &o.Date, &o.IsUnavailable, &o.StartMinute, &o.EndMinute, &o.Note); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func UpsertOverride(ctx context.Context, tx pgx.Tx, a database.Actor, in DateOverrideInput) (DateOverride, error) {
	in.Date = strings.TrimSpace(in.Date)
	in.Note = strings.TrimSpace(in.Note)
	v := customers.ValidationError{}
	if _, err := time.Parse(time.DateOnly, in.Date); err != nil {
		v["date"] = "Ungültiges Datum (JJJJ-MM-TT)."
	}
	if !in.IsUnavailable {
		if in.StartMinute == nil || in.EndMinute == nil || *in.StartMinute < 0 || *in.EndMinute > 1440 || *in.EndMinute <= *in.StartMinute {
			v["startMinute"] = "Bei Sonderöffnungszeiten sind gültige Start- und Endzeiten erforderlich."
		}
	} else {
		in.StartMinute = nil
		in.EndMinute = nil
	}
	if len(v) > 0 {
		return DateOverride{}, v
	}

	var o DateOverride
	err := tx.QueryRow(ctx, `
INSERT INTO booking_date_overrides (tenant_id, override_date, is_unavailable, start_minute, end_minute, note)
VALUES ($1, $2::date, $3, $4, $5, $6)
ON CONFLICT (tenant_id, override_date) DO UPDATE SET
  is_unavailable = EXCLUDED.is_unavailable,
  start_minute = EXCLUDED.start_minute,
  end_minute = EXCLUDED.end_minute,
  note = EXCLUDED.note
RETURNING id, to_char(override_date, 'YYYY-MM-DD'), is_unavailable, start_minute, end_minute, note`,
		a.TenantID, in.Date, in.IsUnavailable, in.StartMinute, in.EndMinute, in.Note).
		Scan(&o.ID, &o.Date, &o.IsUnavailable, &o.StartMinute, &o.EndMinute, &o.Note)
	if err != nil {
		return DateOverride{}, err
	}
	return o, nil
}

func DeleteOverride(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM booking_date_overrides WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// BookingRange begrenzt die Liste auf Termine, die sich mit [From, To) überschneiden, etwa für
// die Kalenderansicht. Ohne Zeitraum liefert die Liste die neuesten 200 Termine.
type BookingRange struct {
	From, To *time.Time
}

func ListBookings(ctx context.Context, tx pgx.Tx, a database.Actor, status, search string, within BookingRange) ([]Booking, error) {
	status = strings.TrimSpace(status)
	var statusArg *string
	if status != "" {
		statusArg = &status
	}
	rows, err := tx.Query(ctx, `
SELECT b.id, b.event_type_id, e.title, e.slug, b.customer_id, COALESCE(c.display_name, ''),
       b.request_id, b.number, b.status, b.starts_at, b.ends_at, b.timezone,
       b.guest_name, b.guest_email, b.guest_phone, b.guest_company,
       b.notes, b.answers, b.location, b.cancelled_at, b.cancellation_reason, b.created_at,
       b.outlook_sync_status, b.outlook_sync_error, b.teams_join_url,
       b.host_user_id, COALESCE(hu.display_name, '')
FROM bookings b
JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
LEFT JOIN customers c ON c.tenant_id = b.tenant_id AND c.id = b.customer_id
LEFT JOIN users hu ON hu.id = b.host_user_id
WHERE b.tenant_id = $1
  AND ($2::text IS NULL OR b.status = $2::text)
  AND ($4::timestamptz IS NULL OR b.ends_at > $4)
  AND ($5::timestamptz IS NULL OR b.starts_at < $5)
  AND ($3 = '' OR strpos(lower(concat_ws(' ', b.number, e.title, e.slug, c.display_name, hu.display_name,
                                        b.guest_name, b.guest_email, b.guest_company, b.location)), lower($3)) > 0)
ORDER BY b.starts_at DESC, b.id DESC
LIMIT CASE WHEN $4::timestamptz IS NULL THEN 200 ELSE 1000 END`, a.TenantID, statusArg, search, within.From, within.To)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		var b Booking
		var ansRaw []byte
		if err := rows.Scan(
			&b.ID, &b.EventTypeID, &b.EventTitle, &b.EventSlug, &b.CustomerID, &b.CustomerName,
			&b.RequestID, &b.Number, &b.Status, &b.StartsAt, &b.EndsAt, &b.Timezone,
			&b.GuestName, &b.GuestEmail, &b.GuestPhone, &b.GuestCompany,
			&b.Notes, &ansRaw, &b.Location, &b.CancelledAt, &b.CancellationReason, &b.CreatedAt,
			&b.OutlookSyncStatus, &b.OutlookSyncError, &b.TeamsJoinURL, &b.HostUserID, &b.HostName,
		); err != nil {
			return nil, err
		}
		b.Answers = map[string]string{}
		if len(ansRaw) > 0 {
			_ = json.Unmarshal(ansRaw, &b.Answers)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func GetBooking(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Booking, error) {
	var b Booking
	var ansRaw []byte
	err := tx.QueryRow(ctx, `
SELECT b.id, b.event_type_id, e.title, e.slug, b.customer_id, COALESCE(c.display_name, ''),
       b.request_id, b.number, b.status, b.starts_at, b.ends_at, b.timezone,
       b.guest_name, b.guest_email, b.guest_phone, b.guest_company,
       b.notes, b.answers, b.location, b.cancelled_at, b.cancellation_reason, b.created_at,
       b.outlook_sync_status, b.outlook_sync_error, b.teams_join_url,
       b.host_user_id, COALESCE(hu.display_name, '')
FROM bookings b
JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
LEFT JOIN customers c ON c.tenant_id = b.tenant_id AND c.id = b.customer_id
LEFT JOIN users hu ON hu.id = b.host_user_id
WHERE b.tenant_id = $1 AND b.id = $2`, a.TenantID, id).Scan(
		&b.ID, &b.EventTypeID, &b.EventTitle, &b.EventSlug, &b.CustomerID, &b.CustomerName,
		&b.RequestID, &b.Number, &b.Status, &b.StartsAt, &b.EndsAt, &b.Timezone,
		&b.GuestName, &b.GuestEmail, &b.GuestPhone, &b.GuestCompany,
		&b.Notes, &ansRaw, &b.Location, &b.CancelledAt, &b.CancellationReason, &b.CreatedAt,
		&b.OutlookSyncStatus, &b.OutlookSyncError, &b.TeamsJoinURL, &b.HostUserID, &b.HostName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		return Booking{}, err
	}
	b.Answers = map[string]string{}
	if len(ansRaw) > 0 {
		_ = json.Unmarshal(ansRaw, &b.Answers)
	}
	return b, nil
}

func UpdateBookingStatus(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, status, reason string) (Booking, error) {
	reason = strings.TrimSpace(reason)
	var tag pgconn.CommandTag
	var err error
	if status == "cancelled" {
		tag, err = tx.Exec(ctx, `
UPDATE bookings
SET status = 'cancelled', cancelled_at = COALESCE(cancelled_at, now()), cancellation_reason = $3, updated_at = now()
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, reason)
	} else {
		tag, err = tx.Exec(ctx, `
UPDATE bookings
SET status = 'confirmed', updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND status = 'pending'`, a.TenantID, id)
	}
	if err != nil {
		return Booking{}, err
	}
	if tag.RowsAffected() == 0 {
		return Booking{}, ErrNotFound
	}
	if err := database.Audit(ctx, tx, a, "booking."+status, "booking", id); err != nil {
		return Booking{}, err
	}
	return GetBooking(ctx, tx, a, id)
}

// GetPublicProfile lädt das öffentliche Buchungsprofil und alle aktiven Terminarten eines Mandanten.
func GetPublicProfile(ctx context.Context, pool *pgxpool.Pool, tenantSlug string) (uuid.UUID, PublicProfile, error) {
	var tid uuid.UUID
	var prof PublicProfile
	err := pool.QueryRow(ctx, `
SELECT tenant_id, tenant_slug, tenant_name, accent, secondary,
       logo_url, has_uploaded_logo, logo_mime, website
FROM public_booking_tenant($1)`, tenantSlug).
		Scan(&tid, &prof.TenantSlug, &prof.TenantName, &prof.Accent, &prof.Secondary,
			&prof.LogoURL, &prof.HasUploadedLogo, &prof.LogoMime, &prof.Website)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, PublicProfile{}, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, PublicProfile{}, err
	}

	rows, err := pool.Query(ctx, `
SELECT e.*, tz.timezone_mode, COALESCE(e.id = public_booking_favorite($1), false) AS favorite
FROM public_booking_event_types($1) e
JOIN public_booking_timezone_modes($1) tz ON tz.id = e.id
ORDER BY favorite DESC, e.duration_minutes, e.title`, tid)
	if err != nil {
		return uuid.Nil, PublicProfile{}, err
	}
	defer rows.Close()
	prof.EventTypes = []EventType{}
	for rows.Next() {
		var e EventType
		var qRaw []byte
		if err := rows.Scan(
			&e.ID, &e.Slug, &e.Title, &e.Description, &e.DurationMinutes,
			&e.BufferBeforeMinutes, &e.BufferAfterMinutes,
			&e.MinNoticeMinutes, &e.MaxAdvanceDays, &e.SlotIntervalMinutes,
			&e.LocationType, &e.LocationValue, &e.Timezone, &e.Color,
			&e.RequiresConfirmation, &e.CreateRequest, &qRaw, &e.TimezoneMode, &e.Favorite,
		); err != nil {
			return uuid.Nil, PublicProfile{}, err
		}
		e.Active = true
		e.Questions = []Question{}
		if len(qRaw) > 0 {
			_ = json.Unmarshal(qRaw, &e.Questions)
		}
		prof.EventTypes = append(prof.EventTypes, e)
	}
	return tid, prof, rows.Err()
}

// GetPublicLogo liefert das hochgeladene Mandanten-Logo für öffentliche Buchungsseiten.
func GetPublicLogo(ctx context.Context, pool *pgxpool.Pool, tenantSlug string) ([]byte, string, error) {
	var data []byte
	var mimeType string
	err := pool.QueryRow(ctx, `SELECT logo_data, logo_mime FROM public_booking_tenant_logo($1)`, tenantSlug).
		Scan(&data, &mimeType)
	if errors.Is(err, pgx.ErrNoRows) || len(data) == 0 {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	return data, mimeType, nil
}

type schedulePayload struct {
	Availabilities []AvailabilityWindow `json:"availabilities"`
	Overrides      []struct {
		Date          string `json:"date"`
		IsUnavailable bool   `json:"isUnavailable"`
		StartMinute   *int   `json:"startMinute"`
		EndMinute     *int   `json:"endMinute"`
	} `json:"overrides"`
	Busy []struct {
		ID           uuid.UUID  `json:"id"`
		HostUserID   *uuid.UUID `json:"hostUserId"`
		StartsAt     time.Time  `json:"startsAt"`
		EndsAt       time.Time  `json:"endsAt"`
		BufferBefore int        `json:"bufferBefore"`
		BufferAfter  int        `json:"bufferAfter"`
	} `json:"busy"`
}

func eventLocations(ev EventType, requested string) (host, display *time.Location) {
	host, err := time.LoadLocation(ev.Timezone)
	if err != nil {
		host = time.UTC
	}
	display = host
	if ev.TimezoneMode == "visitor" && requested != "" && requested != "Local" {
		if loc, err := time.LoadLocation(requested); err == nil {
			display = loc
		}
	}
	return host, display
}

func calendarDate(t time.Time, location *time.Location) time.Time {
	y, m, d := t.In(location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func minuteOfDay(day time.Time, minute int, location *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), minute/60, minute%60, 0, 0, location)
}

// ComputePublicSlots berechnet alle freien Zeitslots einer Terminart für [fromDate, toDate].
// ext ist optional und gleicht zusätzlich mit dem Outlook-Kalender der Terminart ab.
func ComputePublicSlots(ctx context.Context, pool *pgxpool.Pool, ext ExternalCalendar, tenantSlug, eventSlug, fromDate, toDate, tzName string) (EventType, []Slot, error) {
	tid, prof, err := GetPublicProfile(ctx, pool, tenantSlug)
	if err != nil {
		return EventType{}, nil, err
	}
	var ev *EventType
	for i := range prof.EventTypes {
		if prof.EventTypes[i].Slug == strings.ToLower(strings.TrimSpace(eventSlug)) {
			ev = &prof.EventTypes[i]
			break
		}
	}
	if ev == nil {
		return EventType{}, nil, ErrNotFound
	}

	hostLoc, guestLoc := eventLocations(*ev, tzName)

	now := time.Now().UTC()
	startDay := calendarDate(now, guestLoc)
	if fromDate != "" {
		parsed, err := time.Parse(time.DateOnly, fromDate)
		if err != nil {
			return EventType{}, nil, customers.ValidationError{"from": "Ungültiges Startdatum (JJJJ-MM-TT)."}
		}
		startDay = parsed
	}
	endDay := startDay.AddDate(0, 0, 14)
	if toDate != "" {
		parsed, err := time.Parse(time.DateOnly, toDate)
		if err != nil {
			return EventType{}, nil, customers.ValidationError{"to": "Ungültiges Enddatum (JJJJ-MM-TT)."}
		}
		endDay = parsed
	}
	if endDay.Before(startDay) {
		return EventType{}, nil, customers.ValidationError{"to": "Enddatum muss am oder nach dem Startdatum liegen."}
	}
	if maximum := startDay.AddDate(0, 0, 31); endDay.After(maximum) {
		endDay = maximum
	}

	fromKey, toKey := startDay.Format(time.DateOnly), endDay.Format(time.DateOnly)
	hostStartDay, hostEndDay := startDay, endDay
	if guestLoc.String() != hostLoc.String() {
		// Dates are requested in the display zone, but availability belongs to
		// the host. The date difference can span two days across the date line.
		hostStartDay = startDay.AddDate(0, 0, -2)
		hostEndDay = endDay.AddDate(0, 0, 2)
	}

	rangeStart, rangeEnd := minuteOfDay(hostStartDay, 0, hostLoc).UTC(), minuteOfDay(hostEndDay, 1440, hostLoc).UTC()
	sched, err := loadSchedule(ctx, pool, tid, rangeStart, rangeEnd)
	if err != nil {
		return EventType{}, nil, err
	}
	hosts, err := loadHosts(ctx, pool, tid, ev.ID)
	if err != nil {
		return EventType{}, nil, err
	}
	busy, err := gatherAvailability(ctx, ext, sched, tid, ev.ID, hosts,
		rangeStart.Add(-24*time.Hour), rangeEnd.Add(24*time.Hour), uuid.Nil)
	if err != nil {
		return EventType{}, nil, err
	}
	avail := sched.Availabilities
	if len(avail) == 0 {
		avail = defaultWeekdayWindows()
	}

	overrideByDate := map[string]struct {
		unavailable bool
		start, end  int
	}{}
	for _, o := range sched.Overrides {
		s, e := 0, 0
		if o.StartMinute != nil {
			s = *o.StartMinute
		}
		if o.EndMinute != nil {
			e = *o.EndMinute
		}
		overrideByDate[o.Date] = struct {
			unavailable bool
			start, end  int
		}{o.IsUnavailable, s, e}
	}

	earliest := now.Add(time.Duration(ev.MinNoticeMinutes) * time.Minute)
	latest := now.Add(time.Duration(ev.MaxAdvanceDays) * 24 * time.Hour)
	dur := time.Duration(ev.DurationMinutes) * time.Minute
	step := time.Duration(ev.SlotIntervalMinutes) * time.Minute
	bufBefore := time.Duration(ev.BufferBeforeMinutes) * time.Minute
	bufAfter := time.Duration(ev.BufferAfterMinutes) * time.Minute

	slots := []Slot{}
	for day := hostStartDay; !day.After(hostEndDay); day = day.AddDate(0, 0, 1) {
		dateKey := day.Format(time.DateOnly)
		var windows [][2]int
		if ov, ok := overrideByDate[dateKey]; ok {
			if !ov.unavailable && ov.end > ov.start {
				windows = append(windows, [2]int{ov.start, ov.end})
			}
		} else {
			wd := int(day.Weekday())
			for _, w := range avail {
				if w.Weekday == wd {
					windows = append(windows, [2]int{w.StartMinute, w.EndMinute})
				}
			}
		}

		for _, win := range windows {
			wStart := minuteOfDay(day, win[0], hostLoc)
			wEnd := minuteOfDay(day, win[1], hostLoc)
			for cur := wStart; !cur.Add(dur).After(wEnd); cur = cur.Add(step) {
				slotStart := cur.UTC()
				slotEnd := cur.Add(dur).UTC()
				inGuest := slotStart.In(guestLoc)
				guestDate := inGuest.Format(time.DateOnly)
				if slotStart.Before(earliest) || slotStart.After(latest) ||
					guestDate < fromKey || guestDate > toKey {
					continue
				}
				// Frei, sobald mindestens ein Mitarbeiter (oder ohne Zuordnung: der Kalender) frei ist.
				if len(busy.free(slotStart, slotEnd, bufBefore, bufAfter, len(hosts) > 0)) > 0 {
					slots = append(slots, Slot{
						StartsAt: slotStart,
						EndsAt:   slotEnd,
						Date:     guestDate,
						Label:    inGuest.Format("15:04"),
					})
				}
			}
		}
	}
	return *ev, slots, nil
}

// overlapsBusy prüft, ob ein Slot samt eigener Puffer einen belegten Zeitraum berührt.
func overlapsBusy(busy []Interval, start, end time.Time, bufBefore, bufAfter time.Duration) bool {
	for _, b := range busy {
		if b.Start.Before(end.Add(bufAfter)) && b.End.After(start.Add(-bufBefore)) {
			return true
		}
	}
	return false
}

// checkExternal prüft einen gewünschten Zeitraum gegen den angebundenen Kalender der Terminart.
func checkExternal(ctx context.Context, ext ExternalCalendar, tenantID, eventTypeID, exclude uuid.UUID, start, end time.Time, bufBefore, bufAfter time.Duration) error {
	if ext == nil {
		return nil
	}
	busy, err := ext.Busy(ctx, tenantID, eventTypeID, start.Add(-bufBefore-time.Hour), end.Add(bufAfter+time.Hour), exclude)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCalendarUnavailable, err)
	}
	if overlapsBusy(busy, start, end, bufBefore, bufAfter) {
		return ErrSlotUnavailable
	}
	return nil
}

func createBooking(ctx context.Context, pool *pgxpool.Pool, tid, eventTypeID uuid.UUID, startsAt, endsAt time.Time,
	timezone string, in PublicBookInput, answers, tokenHash []byte, host uuid.UUID) (PublicBookingReceipt, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return PublicBookingReceipt{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var out PublicBookingReceipt
	err = tx.QueryRow(ctx, `
SELECT booking_id, booking_number, booking_status, booking_location,
       event_title, tenant_name, customer_id, request_id
FROM public_create_booking($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12,$13)`,
		tid, eventTypeID, startsAt, endsAt, timezone,
		in.GuestName, in.GuestEmail, in.GuestPhone, in.GuestCompany,
		in.Notes, answers, tokenHash, hostArg(host)).
		Scan(&out.ID, &out.Number, &out.Status, &out.Location, &out.EventTitle, &out.TenantName, &out.CustomerID, &out.RequestID)
	if err != nil {
		if strings.Contains(err.Error(), "slot_unavailable") {
			return PublicBookingReceipt{}, ErrSlotUnavailable
		}
		return PublicBookingReceipt{}, err
	}
	return out, tx.Commit(ctx)
}

// BookPublic führt eine verbindliche öffentliche Terminbuchung durch.
func BookPublic(ctx context.Context, pool *pgxpool.Pool, ext ExternalCalendar, tenantSlug, eventSlug string, in PublicBookInput) (PublicBookingReceipt, error) {
	in.GuestName = strings.TrimSpace(in.GuestName)
	in.GuestEmail = strings.TrimSpace(in.GuestEmail)
	in.GuestPhone = strings.TrimSpace(in.GuestPhone)
	in.GuestCompany = strings.TrimSpace(in.GuestCompany)
	in.Notes = strings.TrimSpace(in.Notes)
	in.Timezone = strings.TrimSpace(in.Timezone)

	v := customers.ValidationError{}
	if in.GuestName == "" {
		v["guestName"] = "Bitte gib deinen Namen an."
	}
	if in.GuestEmail == "" {
		v["guestEmail"] = "Bitte gib deine E-Mail-Adresse an."
	} else if addr, err := mail.ParseAddress(in.GuestEmail); err != nil || addr.Address != in.GuestEmail {
		v["guestEmail"] = "Keine gültige E-Mail-Adresse."
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(in.StartsAt))
	if err != nil {
		v["startsAt"] = "Ungültiger Startzeitpunkt (RFC3339 erwartet)."
	}
	if len(v) > 0 {
		return PublicBookingReceipt{}, v
	}

	tid, prof, err := GetPublicProfile(ctx, pool, tenantSlug)
	if err != nil {
		return PublicBookingReceipt{}, err
	}
	var ev *EventType
	for i := range prof.EventTypes {
		if prof.EventTypes[i].Slug == strings.ToLower(strings.TrimSpace(eventSlug)) {
			ev = &prof.EventTypes[i]
			break
		}
	}
	if ev == nil {
		return PublicBookingReceipt{}, ErrNotFound
	}
	if startsAt.Before(time.Now().UTC().Add(time.Duration(ev.MinNoticeMinutes) * time.Minute)) {
		return PublicBookingReceipt{}, ErrSlotUnavailable
	}
	endsAt := startsAt.UTC().Add(time.Duration(ev.DurationMinutes) * time.Minute)
	candidates, err := pickHosts(ctx, pool, ext, tid, *ev, startsAt.UTC(), endsAt, uuid.Nil, uuid.Nil)
	if err != nil {
		return PublicBookingReceipt{}, err
	}
	if len(candidates) == 0 {
		return PublicBookingReceipt{}, ErrSlotUnavailable
	}
	_, displayLoc := eventLocations(*ev, in.Timezone)
	displayTimezone := displayLoc.String()

	rawTok := make([]byte, 24)
	if _, err := rand.Read(rawTok); err != nil {
		return PublicBookingReceipt{}, err
	}
	manageToken := base64.RawURLEncoding.EncodeToString(rawTok)
	tokHash := sha256.Sum256([]byte(manageToken))

	ansJSON, _ := json.Marshal(in.Answers)
	var out PublicBookingReceipt
	// Round Robin: der Reihe nach versuchen; ist ein Mitarbeiter inzwischen belegt, der nächste.
	for i, host := range candidates {
		out, err = createBooking(ctx, pool, tid, ev.ID, startsAt.UTC(), endsAt, displayTimezone, in, ansJSON, tokHash[:], host)
		if errors.Is(err, ErrSlotUnavailable) && i < len(candidates)-1 {
			continue
		}
		if err != nil {
			return PublicBookingReceipt{}, err
		}
		break
	}

	out.StartsAt = startsAt.UTC()
	out.EndsAt = endsAt
	out.Timezone = displayTimezone
	out.GuestName = in.GuestName
	out.GuestEmail = in.GuestEmail
	out.ManageToken = manageToken
	out.TenantID = tid
	return out, nil
}

func GetPublicBookingByToken(ctx context.Context, pool *pgxpool.Pool, token string) (PublicManagedBooking, error) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	var b PublicManagedBooking
	err := pool.QueryRow(ctx, `SELECT * FROM public_get_booking_by_token($1)`, sum[:]).Scan(
		&b.ID, &b.TenantID, &b.TenantSlug, &b.TenantName, &b.EventSlug, &b.EventTitle,
		&b.Number, &b.Status, &b.StartsAt, &b.EndsAt, &b.Timezone,
		&b.GuestName, &b.GuestEmail, &b.GuestPhone, &b.GuestCompany,
		&b.Notes, &b.Location, &b.CancelledAt, &b.CancellationReason,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicManagedBooking{}, ErrNotFound
	}
	return b, err
}

func CancelPublicBookingByToken(ctx context.Context, pool *pgxpool.Pool, token, reason string) (PublicManagedBooking, error) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	var ok bool
	if err := pool.QueryRow(ctx, `SELECT public_cancel_booking_by_token($1, $2)`, sum[:], strings.TrimSpace(reason)).Scan(&ok); err != nil {
		return PublicManagedBooking{}, err
	}
	if !ok {
		return PublicManagedBooking{}, ErrNotFound
	}
	return GetPublicBookingByToken(ctx, pool, token)
}

// ReschedulePublicBookingByToken verschiebt einen gebuchten Termin atomar auf einen neuen freien Zeitslot.
func ReschedulePublicBookingByToken(ctx context.Context, pool *pgxpool.Pool, ext ExternalCalendar, token, newStartsAtRaw string) (PublicManagedBooking, error) {
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(newStartsAtRaw))
	if err != nil {
		return PublicManagedBooking{}, customers.ValidationError{"startsAt": "Ungültiger Startzeitpunkt (RFC3339 erwartet)."}
	}
	cur, err := GetPublicBookingByToken(ctx, pool, token)
	if err != nil {
		return PublicManagedBooking{}, err
	}
	if cur.Status == "cancelled" {
		return PublicManagedBooking{}, ErrSlotUnavailable
	}
	dur := cur.EndsAt.Sub(cur.StartsAt)
	if dur <= 0 {
		dur = 30 * time.Minute
	}
	if startsAt.UTC().Before(time.Now().UTC()) {
		return PublicManagedBooking{}, ErrSlotUnavailable
	}
	endsAt := startsAt.UTC().Add(dur)
	var (
		ev   EventType
		host *uuid.UUID
	)
	err = database.WithWorkerTenant(ctx, pool, cur.TenantID, func(tx pgx.Tx, _ database.Actor) error {
		return tx.QueryRow(ctx, `
SELECT e.id, e.buffer_before_minutes, e.buffer_after_minutes, b.host_user_id
FROM bookings b JOIN booking_event_types e ON e.tenant_id = b.tenant_id AND e.id = b.event_type_id
WHERE b.id = $1`, cur.ID).Scan(&ev.ID, &ev.BufferBeforeMinutes, &ev.BufferAfterMinutes, &host)
	})
	if err != nil {
		return PublicManagedBooking{}, err
	}
	prefer := anyone
	if host != nil {
		prefer = *host
	}
	// Der bisherige Mitarbeiter behält den Termin, wenn er frei ist; sonst übernimmt der nächste.
	candidates, err := pickHosts(ctx, pool, ext, cur.TenantID, ev, startsAt.UTC(), endsAt, cur.ID, prefer)
	if err != nil {
		return PublicManagedBooking{}, err
	}
	if len(candidates) == 0 {
		return PublicManagedBooking{}, ErrSlotUnavailable
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))

	tx, err := pool.Begin(ctx)
	if err != nil {
		return PublicManagedBooking{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ok bool
	if err := tx.QueryRow(ctx, `SELECT public_reschedule_booking($1, $2, $3, $4)`, sum[:], startsAt.UTC(), endsAt, hostArg(candidates[0])).Scan(&ok); err != nil {
		if strings.Contains(err.Error(), "slot_unavailable") {
			return PublicManagedBooking{}, ErrSlotUnavailable
		}
		return PublicManagedBooking{}, err
	}
	if !ok {
		return PublicManagedBooking{}, ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return PublicManagedBooking{}, err
	}
	return GetPublicBookingByToken(ctx, pool, token)
}

type FeedStatus struct {
	Configured bool       `json:"configured"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
}

type FeedTokenResult struct {
	Token     string    `json:"token"`
	FeedPath  string    `json:"feedPath"`
	CreatedAt time.Time `json:"createdAt"`
}

func GetFeedStatus(ctx context.Context, tx pgx.Tx, a database.Actor) (FeedStatus, error) {
	var createdAt time.Time
	err := tx.QueryRow(ctx, `SELECT created_at FROM booking_feed_tokens WHERE tenant_id = $1`, a.TenantID).Scan(&createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return FeedStatus{Configured: false}, nil
	}
	if err != nil {
		return FeedStatus{}, err
	}
	return FeedStatus{Configured: true, CreatedAt: &createdAt}, nil
}

func RotateFeedToken(ctx context.Context, tx pgx.Tx, a database.Actor) (FeedTokenResult, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return FeedTokenResult{}, err
	}
	token := "mdu_cal_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	var createdAt time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO booking_feed_tokens (tenant_id, token_hash)
VALUES ($1, $2)
ON CONFLICT (tenant_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, created_at = now()
RETURNING created_at`, a.TenantID, sum[:]).Scan(&createdAt)
	if err != nil {
		return FeedTokenResult{}, err
	}
	if err := database.Audit(ctx, tx, a, "booking_feed.rotated", "tenant", a.TenantID); err != nil {
		return FeedTokenResult{}, err
	}
	return FeedTokenResult{
		Token:     token,
		FeedPath:  "/v1/public/booking/feed/" + token + ".ics",
		CreatedAt: createdAt,
	}, nil
}

// RenderPublicFeedICS erzeugt einen RFC-5545-Abo-Feed aller aktiven Buchungen eines Mandanten.
func RenderPublicFeedICS(ctx context.Context, pool *pgxpool.Pool, rawToken string) ([]byte, error) {
	tok := strings.TrimSuffix(strings.TrimSpace(rawToken), ".ics")
	if tok == "" {
		return nil, ErrNotFound
	}
	sum := sha256.Sum256([]byte(tok))
	rows, err := pool.Query(ctx, `SELECT * FROM public_booking_feed_events($1)`, sum[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, "\r\n", `\n`)
		s = strings.ReplaceAll(s, "\n", `\n`)
		s = strings.ReplaceAll(s, "\r", `\n`) // einzelnes CR: manche Parser beginnen damit eine neue Zeile
		s = strings.ReplaceAll(s, ",", `\,`)
		s = strings.ReplaceAll(s, ";", `\;`)
		return s
	}

	found := false
	tenantName := "Manduo"
	now := time.Now().UTC().Format("20060102T150405Z")
	events := []string{}
	for rows.Next() {
		found = true
		var (
			tName                                         string
			bID                                           *uuid.UUID
			bNum, evTitle, gName, gEmail, location, notes *string
			startsAt, endsAt                              *time.Time
		)
		if err := rows.Scan(&tName, &bID, &bNum, &evTitle, &gName, &gEmail, &location, &notes, &startsAt, &endsAt); err != nil {
			return nil, err
		}
		tenantName = tName
		if bID == nil || startsAt == nil || endsAt == nil {
			continue
		}
		summary := ""
		if evTitle != nil {
			summary = *evTitle
		}
		if gName != nil && *gName != "" {
			summary += " · " + *gName
		}
		if bNum != nil && *bNum != "" {
			summary += " (" + *bNum + ")"
		}
		descParts := []string{}
		if gName != nil && gEmail != nil {
			descParts = append(descParts, "Gast: "+*gName+" <"+*gEmail+">")
		}
		if notes != nil && *notes != "" {
			descParts = append(descParts, *notes)
		}
		loc := ""
		if location != nil {
			loc = *location
		}
		events = append(events, strings.Join([]string{
			"BEGIN:VEVENT",
			"UID:" + bID.String() + "@manduo.app",
			"DTSTAMP:" + now,
			"DTSTART:" + startsAt.UTC().Format("20060102T150405Z"),
			"DTEND:" + endsAt.UTC().Format("20060102T150405Z"),
			"SUMMARY:" + esc(summary),
			"DESCRIPTION:" + esc(strings.Join(descParts, "\n")),
			"LOCATION:" + esc(loc),
			"END:VEVENT",
		}, "\r\n"))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Manduo//Booking Calendar Feed//DE",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:" + esc("Manduo Termine · "+tenantName),
	}
	lines = append(lines, events...)
	lines = append(lines, "END:VCALENDAR", "")
	return []byte(strings.Join(lines, "\r\n")), nil
}

// RenderICS erzeugt eine normgerechte RFC-5545-Kalenderdatei (.ics) für eine Buchung.
func RenderICS(uid, number, summary, description, location string, startsAt, endsAt time.Time) []byte {
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, "\r\n", `\n`)
		s = strings.ReplaceAll(s, "\n", `\n`)
		s = strings.ReplaceAll(s, "\r", `\n`) // einzelnes CR: manche Parser beginnen damit eine neue Zeile
		s = strings.ReplaceAll(s, ",", `\,`)
		s = strings.ReplaceAll(s, ";", `\;`)
		return s
	}
	now := time.Now().UTC().Format("20060102T150405Z")
	start := startsAt.UTC().Format("20060102T150405Z")
	end := endsAt.UTC().Format("20060102T150405Z")
	content := strings.Join([]string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Manduo//Booking Calendar//DE",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"BEGIN:VEVENT",
		"UID:" + uid + "@manduo.app",
		"DTSTAMP:" + now,
		"DTSTART:" + start,
		"DTEND:" + end,
		"SUMMARY:" + esc(summary+" ("+number+")"),
		"DESCRIPTION:" + esc(description),
		"LOCATION:" + esc(location),
		"END:VEVENT",
		"END:VCALENDAR",
		"",
	}, "\r\n")
	return []byte(content)
}
