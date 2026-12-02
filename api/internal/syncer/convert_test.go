package syncer

import (
	"testing"

	"github.com/benouarets-dev/manduo/api/internal/sevdesk"
)

func TestCents(t *testing.T) {
	for in, want := range map[sevdesk.Text]int64{"": 0, "300": 30000, "1234.5": 123450, "0.005": 1, "0.004": 0, "-12.345": -1235, "99.99": 9999, "-0.01": -1} {
		if got, err := cents(in); err != nil || got != want {
			t.Errorf("cents(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []sevdesk.Text{"abc", "1,5", "1e3", ".5", "--1", "99999999999999"} {
		if _, err := cents(in); err == nil {
			t.Errorf("cents(%q) accepted", in)
		}
	}
}

func TestDayUsesBerlin(t *testing.T) {
	for in, want := range map[sevdesk.Text]string{"2026-11-12T00:00:00+01:00": "2026-11-12", "2026-06-30T22:30:00Z": "2026-07-01"} {
		if got, err := day(in); err != nil || got.Format("2006-01-02") != want {
			t.Errorf("day(%q) = %v, %v", in, got, err)
		}
	}
}

func TestPlain(t *testing.T) {
	for in, want := range map[sevdesk.Text]string{
		`<p><b><span>Plan</span></b></p><table><colgroup><col width="1"></colgroup><tbody><tr><td><b>1. Rate</b></td><td><span>fällig 2026</span></td></tr><tr><td>2. Rate</td><td>fällig 2027</td></tr></tbody></table>`: "Plan\n1. Rate: fällig 2026\n2. Rate: fällig 2027",
		"A<br>B &amp; C": "A\nB & C",
		"Intro<ul><li>eins</li><li>zwei</li></ul>": "Intro\n• eins\n• zwei",
		"Zeile 1\nZeile 2\n\n\nZeile 3":            "Zeile 1\nZeile 2\nZeile 3",
		"a &lt; b":                                 "a < b",
	} {
		if got := plain(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}
