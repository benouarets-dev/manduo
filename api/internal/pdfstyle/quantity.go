package pdfstyle

import "strings"

var documentPeriods = map[string]string{
	"sek": "Sekunde", "sekunde": "Sekunde", "sekunden": "Sekunde",
	"min": "Minute", "minute": "Minute", "minuten": "Minute",
	"std": "Stunde", "h": "Stunde", "stunde": "Stunde", "stunden": "Stunde",
	"tag": "Tag", "tage": "Tag", "tagen": "Tag",
	"woche": "Woche", "wochen": "Woche",
	"monat": "Monat", "monate": "Monat", "monaten": "Monat",
	"quartal": "Quartal", "quartale": "Quartal",
	"halbjahr": "Halbjahr", "halbjahre": "Halbjahr",
	"jahr": "Jahr", "jahre": "Jahr", "jahren": "Jahr",
}

// FormatDocumentQuantity setzt Zeiteinheiten als Bezugszeitraum. Bei mehreren
// Einheiten bleibt der Multiplikator sichtbar.
func FormatDocumentQuantity(milli int64, formatted, unit string) string {
	unit = strings.TrimSpace(unit)
	key := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(unit), "pro "), ".")
	if period := documentPeriods[key]; period != "" {
		if milli == 1000 {
			return "pro " + period
		}
		return formatted + " × pro " + period
	}
	return strings.TrimSpace(formatted + " " + unit)
}
