package flows

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Schedule ist ein Cron-Ausdruck mit fünf Feldern (Minute Stunde Tag Monat Wochentag) oder
// eine Abkürzung: @hourly, @daily, @weekly, @monthly oder @every <Dauer> (mindestens 1 min).
type Schedule struct {
	every                         time.Duration
	minute, hour, dom, month, dow uint64
	domStar, dowStar              bool
}

// ParseSchedule liest einen Zeitplan.
func ParseSchedule(expr string) (Schedule, error) {
	expr = strings.TrimSpace(expr)
	switch expr {
	case "@hourly":
		expr = "0 * * * *"
	case "@daily":
		expr = "0 0 * * *"
	case "@weekly":
		expr = "0 0 * * 0"
	case "@monthly":
		expr = "0 0 1 * *"
	}
	if rest, ok := strings.CutPrefix(expr, "@every "); ok {
		d, err := time.ParseDuration(strings.TrimSpace(rest))
		if err != nil || d < time.Minute {
			return Schedule{}, fmt.Errorf("Intervall ab 1 Minute angeben, etwa @every 15m")
		}
		return Schedule{every: d}, nil
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return Schedule{}, fmt.Errorf("Zeitplan braucht fünf Felder: Minute Stunde Tag Monat Wochentag")
	}
	var s Schedule
	var err error
	bounds := [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	targets := [5]*uint64{&s.minute, &s.hour, &s.dom, &s.month, &s.dow}
	for i, f := range fields {
		if *targets[i], err = parseField(f, bounds[i][0], bounds[i][1]); err != nil {
			return Schedule{}, fmt.Errorf("Feld %d: %w", i+1, err)
		}
	}
	if s.dow&(1<<7) != 0 {
		s.dow |= 1
	}
	s.domStar = fields[2] == "*"
	s.dowStar = fields[4] == "*"
	return s, nil
}

func parseField(f string, lo, hi int) (uint64, error) {
	var bits uint64
	for part := range strings.SplitSeq(f, ",") {
		rng, stepRaw, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepRaw)
			if err != nil || n < 1 {
				return 0, fmt.Errorf("ungültige Schrittweite %q", stepRaw)
			}
			step = n
		}
		start, end := lo, hi
		if rng != "*" {
			a, b, isRange := strings.Cut(rng, "-")
			var err error
			if start, err = strconv.Atoi(a); err != nil {
				return 0, fmt.Errorf("ungültiger Wert %q", a)
			}
			end = start
			if isRange {
				if end, err = strconv.Atoi(b); err != nil {
					return 0, fmt.Errorf("ungültiger Wert %q", b)
				}
			} else if hasStep {
				end = hi
			}
		}
		if start < lo || end > hi || start > end {
			return 0, fmt.Errorf("Wert außerhalb %d–%d", lo, hi)
		}
		for v := start; v <= end; v += step {
			bits |= 1 << v
		}
	}
	return bits, nil
}

// Next liefert den ersten Zeitpunkt nach after in der Zeitzone loc.
func (s Schedule) Next(after time.Time, loc *time.Location) time.Time {
	if s.every > 0 {
		return after.Add(s.every).Truncate(time.Minute)
	}
	if loc == nil {
		loc = time.UTC
	}
	t := after.In(loc).Truncate(time.Minute).Add(time.Minute)
	// Höchstens fünf Jahre suchen (29. Februar und seltene Kombinationen).
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		if s.month&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, loc)
			continue
		}
		if !s.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, loc)
			continue
		}
		if s.hour&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, loc)
			continue
		}
		if s.minute&(1<<uint(t.Minute())) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t.UTC()
	}
	return time.Time{}
}

func (s Schedule) dayMatches(t time.Time) bool {
	dom := s.dom&(1<<uint(t.Day())) != 0
	dow := s.dow&(1<<uint(t.Weekday())) != 0
	// Wie cron: Sind Tag und Wochentag eingeschränkt, genügt einer von beiden.
	if !s.domStar && !s.dowStar {
		return dom || dow
	}
	return dom && dow
}
