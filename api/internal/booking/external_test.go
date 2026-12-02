package booking

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type fakeCalendar struct {
	busy     []Interval
	err      error
	exclude  uuid.UUID
	hostBusy map[uuid.UUID][]Interval
	hostErr  map[uuid.UUID]error
}

func (f *fakeCalendar) Busy(_ context.Context, _, _ uuid.UUID, _, _ time.Time, exclude uuid.UUID) ([]Interval, error) {
	f.exclude = exclude
	return f.busy, f.err
}

func (f *fakeCalendar) HostBusy(_ context.Context, _, user uuid.UUID, _, _ time.Time, _ uuid.UUID) ([]Interval, error) {
	return f.hostBusy[user], f.hostErr[user]
}

func TestOverlapsBusyRespectsBuffers(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, time.UTC) }
	busy := []Interval{{Start: at(10, 0), End: at(11, 0)}}
	cases := []struct {
		name          string
		start         time.Time
		before, after time.Duration
		want          bool
	}{
		{"davor frei", at(9, 0), 0, 0, false},
		{"endet genau bei Beginn", at(9, 30), 0, 0, false},
		{"Puffer danach berührt", at(9, 30), 0, 15 * time.Minute, true},
		{"überschneidet", at(10, 30), 0, 0, true},
		{"beginnt genau bei Ende", at(11, 0), 0, 0, false},
		{"Puffer davor berührt", at(11, 0), 10 * time.Minute, 0, true},
	}
	for _, c := range cases {
		if got := overlapsBusy(busy, c.start, c.start.Add(30*time.Minute), c.before, c.after); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCheckExternal(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	self := uuid.New()

	if err := checkExternal(ctx, nil, uuid.Nil, uuid.Nil, uuid.Nil, start, end, 0, 0); err != nil {
		t.Fatalf("ohne Kalender: %v", err)
	}
	cal := &fakeCalendar{busy: []Interval{{Start: start.Add(15 * time.Minute), End: start.Add(time.Hour)}}}
	if err := checkExternal(ctx, cal, uuid.Nil, uuid.Nil, self, start, end, 0, 0); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("Outlook-Termin belegt: %v", err)
	}
	if cal.exclude != self {
		t.Fatal("eigene Buchung wird beim Verschieben nicht ausgenommen")
	}
	cal.busy = []Interval{{Start: end, End: end.Add(time.Hour)}}
	if err := checkExternal(ctx, cal, uuid.Nil, uuid.Nil, uuid.Nil, start, end, 0, 0); err != nil {
		t.Fatalf("angrenzender Termin: %v", err)
	}
	// Fällt Outlook aus, wird nicht gebucht, damit keine Doppelbuchung entsteht.
	cal.err = errors.New("graph down")
	if err := checkExternal(ctx, cal, uuid.Nil, uuid.Nil, uuid.Nil, start, end, 0, 0); !errors.Is(err, ErrCalendarUnavailable) {
		t.Fatalf("Ausfall: %v", err)
	}
}

func TestHostAvailability(t *testing.T) {
	ctx := context.Background()
	at := func(h int) time.Time { return time.Date(2026, 12, 2, h, 0, 0, 0, time.UTC) }
	anna, ben, carla := uuid.New(), uuid.New(), uuid.New()
	var sched schedulePayload
	addBooking := func(host *uuid.UUID, start time.Time) {
		sched.Busy = append(sched.Busy, struct {
			ID           uuid.UUID  `json:"id"`
			HostUserID   *uuid.UUID `json:"hostUserId"`
			StartsAt     time.Time  `json:"startsAt"`
			EndsAt       time.Time  `json:"endsAt"`
			BufferBefore int        `json:"bufferBefore"`
			BufferAfter  int        `json:"bufferAfter"`
		}{ID: uuid.New(), HostUserID: host, StartsAt: start, EndsAt: start.Add(time.Hour)})
	}
	addBooking(&anna, at(9)) // blockiert nur Anna
	addBooking(nil, at(14))  // Buchung ohne Mitarbeiter blockiert alle
	cal := &fakeCalendar{
		hostBusy: map[uuid.UUID][]Interval{ben: {{Start: at(9), End: at(10)}}},
		hostErr:  map[uuid.UUID]error{carla: errors.New("graph down")},
	}
	avail, err := gatherAvailability(ctx, cal, sched, uuid.Nil, uuid.Nil, []uuid.UUID{anna, ben, carla}, at(0), at(23), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	free := func(h int) []uuid.UUID { return avail.free(at(h), at(h+1), 0, 0, true) }
	// Carlas Kalender ist nicht erreichbar: Sie gilt als belegt, die anderen bleiben buchbar.
	if got := free(9); len(got) != 0 {
		t.Fatalf("9 Uhr: Anna gebucht, Ben in Outlook belegt: %v", got)
	}
	if got := free(11); len(got) != 2 || got[0] != anna || got[1] != ben {
		t.Fatalf("11 Uhr: beide frei, in Reihenfolge der Terminart: %v", got)
	}
	if got := free(14); len(got) != 0 {
		t.Fatalf("14 Uhr: Buchung ohne Mitarbeiter blockiert alle: %v", got)
	}
	// Ohne Mitarbeiterzuordnung blockiert jede Buchung den Slot.
	plain, err := gatherAvailability(ctx, nil, sched, uuid.Nil, uuid.Nil, nil, at(0), at(23), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := plain.free(at(9), at(10), 0, 0, false); len(got) != 0 {
		t.Fatalf("ohne Mitarbeiter: %v", got)
	}
	if got := plain.free(at(11), at(12), 0, 0, false); len(got) != 1 || got[0] != anyone {
		t.Fatalf("ohne Mitarbeiter frei: %v", got)
	}
	// Sind alle Mitarbeiterkalender unerreichbar, gibt es keine Zeiten statt Doppelbuchungen.
	if _, err := gatherAvailability(ctx, cal, sched, uuid.Nil, uuid.Nil, []uuid.UUID{carla}, at(0), at(23), uuid.Nil); !errors.Is(err, ErrCalendarUnavailable) {
		t.Fatalf("alle unerreichbar: %v", err)
	}
}
