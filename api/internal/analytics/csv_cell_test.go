package analytics

import "testing"

func TestCSVCellNeutralizesFormulas(t *testing.T) {
	for in, want := range map[string]string{
		`=HYPERLINK("https://evil")`: `'=HYPERLINK("https://evil")`,
		"+1":                         "'+1",
		"-2":                         "'-2",
		"@SUM(A1)":                   "'@SUM(A1)",
		"\tx":                        "'\tx",
		"abc-123":                    "abc-123",
		"https://example.com/":       "https://example.com/",
		"":                           "",
	} {
		if got := csvCell(in); got != want {
			t.Errorf("csvCell(%q) = %q, want %q", in, got, want)
		}
	}
}
