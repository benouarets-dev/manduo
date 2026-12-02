package booking

import (
	"strings"
	"testing"
	"time"
)

// Ein Gastname aus dem öffentlichen Formular darf keine eigenen ICS-Eigenschaften einschleusen.
func TestRenderICSEscapesLineBreaks(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	out := string(RenderICS("uid", "B-1", "Termin\rATTENDEE:mailto:evil@example.com", "a\nb\r\nc", "Ort", start, start.Add(time.Hour)))
	for _, line := range strings.Split(out, "\r\n") {
		if strings.Contains(line, "\r") || strings.Contains(line, "\n") {
			t.Fatalf("raw line break inside property: %q", line)
		}
		if strings.HasPrefix(line, "ATTENDEE") {
			t.Fatalf("injected property: %q", line)
		}
	}
}
