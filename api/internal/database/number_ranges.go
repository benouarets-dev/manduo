package database

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// NumberRange konfiguriert einen dynamischen Nummernkreis je Mandant und Objekttyp.
type NumberRange struct {
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	Pattern     string     `json:"pattern"`
	MinDigits   int        `json:"minDigits"`
	NextValue   int        `json:"nextValue"`
	ResetPeriod string     `json:"resetPeriod"`
	Preview     string     `json:"preview"`
	Configured  bool       `json:"configured"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

// NumberRangeInput speichert die Konfiguration eines Nummernkreises.
type NumberRangeInput struct {
	Pattern     string `json:"pattern"`
	MinDigits   int    `json:"minDigits"`
	NextValue   int    `json:"nextValue"`
	ResetPeriod string `json:"resetPeriod"`
}

type numberRangeSpec struct {
	Kind        string
	Label       string
	Prefix      string
	Pattern     string
	MinDigits   int
	NextValue   int
	ResetPeriod string
}

var defaultNumberRanges = []numberRangeSpec{
	{Kind: "customer", Label: "Kundennummern", Prefix: "KD", Pattern: "KD-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1001, ResetPeriod: "never"},
	{Kind: "article", Label: "Artikelnummern", Prefix: "ART", Pattern: "ART-{NR:4}", MinDigits: 4, NextValue: 1001, ResetPeriod: "never"},
	{Kind: "contract", Label: "Verträge", Prefix: "VT", Pattern: "VT-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "quote", Label: "Angebote", Prefix: "AN", Pattern: "AN-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "order", Label: "Aufträge", Prefix: "AU", Pattern: "AU-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "project", Label: "Projekte", Prefix: "PR", Pattern: "PR-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "invoice", Label: "Rechnungen", Prefix: "RE", Pattern: "RE-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "credit_note", Label: "Gutschriften", Prefix: "GS", Pattern: "GS-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "cancellation", Label: "Stornorechnungen", Prefix: "ST", Pattern: "ST-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "delivery_note", Label: "Lieferscheine", Prefix: "LS", Pattern: "LS-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "reminder", Label: "Mahnungen", Prefix: "MH", Pattern: "MH-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "ticket", Label: "Tickets", Prefix: "TK", Pattern: "TK-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "letter", Label: "Geschäftsbriefe (Referenz)", Prefix: "BR", Pattern: "{JAHR}{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
	{Kind: "withdrawal", Label: "Widerrufsbestätigungen", Prefix: "WD", Pattern: "WD-{JAHR}-{NR:4}", MinDigits: 4, NextValue: 1, ResetPeriod: "yearly"},
}

var (
	reSeqToken      = regexp.MustCompile(`\{NR(?::([1-8]))?\}`)
	berlinLoc, _    = time.LoadLocation("Europe/Berlin")
	ErrInvalidRange = errors.New("invalid number range configuration")
)

func rangeSpecByKind(kind string) (numberRangeSpec, bool) {
	for _, s := range defaultNumberRanges {
		if s.Kind == kind {
			return s, true
		}
	}
	return numberRangeSpec{}, false
}

func kindForPrefix(prefix string) string {
	switch strings.ToUpper(strings.TrimSpace(prefix)) {
	case "KD":
		return "customer"
	case "ART":
		return "article"
	case "VT":
		return "contract"
	case "AN":
		return "quote"
	case "AU":
		return "order"
	case "PR":
		return "project"
	case "RE":
		return "invoice"
	case "GS":
		return "credit_note"
	case "ST":
		return "cancellation"
	case "LS":
		return "delivery_note"
	case "MH":
		return "reminder"
	case "TK":
		return "ticket"
	case "BR":
		return "letter"
	case "WD":
		return "withdrawal"
	default:
		return ""
	}
}

// FormatNumberPattern wertet dynamische Platzhalter ({JAHR}, {JAHR2}, {MONAT}, {TAG}, {NR}, {NR:N}) aus.
func FormatNumberPattern(pattern string, now time.Time, seq, minDigits int) string {
	if berlinLoc != nil {
		now = now.In(berlinLoc)
	}
	if minDigits < 1 || minDigits > 8 {
		minDigits = 4
	}
	out := strings.NewReplacer(
		"{JAHR}", fmt.Sprintf("%04d", now.Year()),
		"{JAHR2}", fmt.Sprintf("%02d", now.Year()%100),
		"{MONAT}", fmt.Sprintf("%02d", int(now.Month())),
		"{TAG}", fmt.Sprintf("%02d", now.Day()),
		"{YEAR}", fmt.Sprintf("%04d", now.Year()),
		"{MONTH}", fmt.Sprintf("%02d", int(now.Month())),
		"{DAY}", fmt.Sprintf("%02d", now.Day()),
	).Replace(pattern)

	replaced := false
	out = reSeqToken.ReplaceAllStringFunc(out, func(match string) string {
		replaced = true
		digits := minDigits
		if sub := reSeqToken.FindStringSubmatch(match); len(sub) == 2 && sub[1] != "" {
			if d, err := strconv.Atoi(sub[1]); err == nil && d >= 1 && d <= 8 {
				digits = d
			}
		}
		return fmt.Sprintf("%0*d", digits, seq)
	})
	if !replaced {
		out = fmt.Sprintf("%s-%0*d", out, minDigits, seq)
	}
	return out
}

func counterKey(kind, resetPeriod string, now time.Time) string {
	if berlinLoc != nil {
		now = now.In(berlinLoc)
	}
	switch resetPeriod {
	case "never":
		return "range:" + kind
	case "monthly":
		return fmt.Sprintf("range:%s:%04d-%02d", kind, now.Year(), int(now.Month()))
	default:
		return fmt.Sprintf("range:%s:%04d", kind, now.Year())
	}
}

// NumberIfConfigured erzeugt eine Nummer nach Mandanten-Nummernkreis, sofern dieser konfiguriert ist.
func NumberIfConfigured(ctx context.Context, tx pgx.Tx, a Actor, kind string) (string, bool, error) {
	var (
		pattern     string
		minDigits   int
		nextValue   int
		resetPeriod string
	)
	err := tx.QueryRow(ctx, `
SELECT pattern, min_digits, next_value, reset_period
FROM number_ranges
WHERE tenant_id = $1 AND kind = $2`, a.TenantID, kind).Scan(&pattern, &minDigits, &nextValue, &resetPeriod)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	now := time.Now()
	bucket := counterKey(kind, resetPeriod, now)
	var value int
	err = tx.QueryRow(ctx, `
INSERT INTO counters (tenant_id, name, value)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, name) DO UPDATE
SET value = GREATEST(counters.value + 1, $3)
RETURNING value`, a.TenantID, bucket, nextValue).Scan(&value)
	if err != nil {
		return "", false, err
	}
	return FormatNumberPattern(pattern, now, value, minDigits), true, nil
}

func effectiveRangeConfig(ctx context.Context, tx pgx.Tx, a Actor, kind string) (pattern string, minDigits int, baseNext int, resetPeriod string, ok bool, err error) {
	spec, specOK := rangeSpecByKind(kind)
	if !specOK {
		return "", 0, 0, "", false, nil
	}
	err = tx.QueryRow(ctx, `
SELECT pattern, min_digits, next_value, reset_period
FROM number_ranges
WHERE tenant_id = $1 AND kind = $2`, a.TenantID, kind).Scan(&pattern, &minDigits, &baseNext, &resetPeriod)
	if errors.Is(err, pgx.ErrNoRows) {
		return spec.Pattern, spec.MinDigits, spec.NextValue, spec.ResetPeriod, true, nil
	}
	if err != nil {
		return "", 0, 0, "", false, err
	}
	return pattern, minDigits, baseNext, resetPeriod, true, nil
}

// ResolveNumber löst eine vorausgefüllte oder leere Nummer gegen den Nummernkreis auf.
// Ist submitted leer, wird atomar die nächste Nummer vergeben. Entspricht submitted der
// aktuellen Vorschau, wird der Zähler fortgeschrieben, damit die nächste Vorschau hochzählt.
func ResolveNumber(ctx context.Context, tx pgx.Tx, a Actor, kind, submitted string) (string, error) {
	submitted = strings.TrimSpace(submitted)
	pattern, minDigits, baseNext, resetPeriod, ok, err := effectiveRangeConfig(ctx, tx, a, kind)
	if err != nil || !ok {
		return submitted, err
	}
	now := time.Now()
	bucket := counterKey(kind, resetPeriod, now)

	if submitted == "" {
		var value int
		err = tx.QueryRow(ctx, `
INSERT INTO counters (tenant_id, name, value)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, name) DO UPDATE
SET value = GREATEST(counters.value + 1, $3)
RETURNING value`, a.TenantID, bucket, baseNext).Scan(&value)
		if err != nil {
			return "", err
		}
		return FormatNumberPattern(pattern, now, value, minDigits), nil
	}

	var currentVal int
	err = tx.QueryRow(ctx, `SELECT value FROM counters WHERE tenant_id = $1 AND name = $2`, a.TenantID, bucket).Scan(&currentVal)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	expectedSeq := baseNext
	if currentVal+1 > expectedSeq {
		expectedSeq = currentVal + 1
	}
	expectedFormatted := FormatNumberPattern(pattern, now, expectedSeq, minDigits)
	if strings.EqualFold(submitted, expectedFormatted) {
		_, err = tx.Exec(ctx, `
INSERT INTO counters (tenant_id, name, value)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, name) DO UPDATE
SET value = GREATEST(counters.value, $3)`, a.TenantID, bucket, expectedSeq)
		if err != nil {
			return "", err
		}
	}
	return submitted, nil
}

// ListNumberRanges liefert alle konfigurierbaren Nummernkreise eines Mandanten inkl. Live-Vorschau.
func ListNumberRanges(ctx context.Context, tx pgx.Tx, a Actor) ([]NumberRange, error) {
	rows, err := tx.Query(ctx, `
SELECT kind, pattern, min_digits, next_value, reset_period, updated_at
FROM number_ranges
WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return nil, err
	}
	type stored struct {
		pattern     string
		minDigits   int
		nextValue   int
		resetPeriod string
		updatedAt   time.Time
	}
	byKind := map[string]stored{}
	defer rows.Close()
	for rows.Next() {
		var (
			kind string
			st   stored
		)
		if err := rows.Scan(&kind, &st.pattern, &st.minDigits, &st.nextValue, &st.resetPeriod, &st.updatedAt); err != nil {
			return nil, err
		}
		byKind[kind] = st
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	counterRows, err := tx.Query(ctx, `SELECT name, value FROM counters WHERE tenant_id = $1`, a.TenantID)
	if err != nil {
		return nil, err
	}
	countersByName := map[string]int{}
	defer counterRows.Close()
	for counterRows.Next() {
		var name string
		var val int
		if err := counterRows.Scan(&name, &val); err != nil {
			return nil, err
		}
		countersByName[name] = val
	}
	if err := counterRows.Err(); err != nil {
		return nil, err
	}

	var invoicePrefix string
	if err := tx.QueryRow(ctx, `SELECT invoice_prefix FROM tenants WHERE id = $1`, a.TenantID).Scan(&invoicePrefix); err != nil {
		return nil, err
	}

	now := time.Now()
	nowBerlin := now
	if berlinLoc != nil {
		nowBerlin = now.In(berlinLoc)
	}
	out := make([]NumberRange, 0, len(defaultNumberRanges))
	for _, spec := range defaultNumberRanges {
		item := NumberRange{
			Kind:        spec.Kind,
			Label:       spec.Label,
			Pattern:     spec.Pattern,
			MinDigits:   spec.MinDigits,
			NextValue:   spec.NextValue,
			ResetPeriod: spec.ResetPeriod,
			Configured:  false,
		}
		if st, ok := byKind[spec.Kind]; ok {
			item.Pattern = st.pattern
			item.MinDigits = st.minDigits
			item.NextValue = st.nextValue
			item.ResetPeriod = st.resetPeriod
			item.Configured = true
			ts := st.updatedAt
			item.UpdatedAt = &ts
		}
		bucket := counterKey(spec.Kind, item.ResetPeriod, now)
		if cVal, ok := countersByName[bucket]; ok && cVal+1 > item.NextValue {
			item.NextValue = cVal + 1
		}
		if !item.Configured {
			prefix := spec.Prefix
			if spec.Kind == "invoice" && invoicePrefix != "" {
				prefix = invoicePrefix
				item.Pattern = prefix + "-{JAHR}-{NR:4}"
			}
			legacyBucket := fmt.Sprintf("%s-%04d", prefix, nowBerlin.Year())
			if cVal, ok := countersByName[legacyBucket]; ok && cVal+1 > item.NextValue {
				item.NextValue = cVal + 1
			}
		}
		item.Preview = FormatNumberPattern(item.Pattern, now, item.NextValue, item.MinDigits)
		if spec.Kind == "quote" || spec.Kind == "invoice" || spec.Kind == "credit_note" || spec.Kind == "cancellation" {
			for seq := item.NextValue; ; seq++ {
				taken, err := documentNumberTaken(ctx, tx, a, spec.Kind == "quote", item.Preview)
				if err != nil {
					return nil, err
				}
				if !taken {
					break
				}
				item.Preview = FormatNumberPattern(item.Pattern, now, seq+1, item.MinDigits)
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// UpdateNumberRange speichert Muster, Zählerstart, Stellenanzahl und Reset-Zyklus eines Nummernkreises.
func UpdateNumberRange(ctx context.Context, tx pgx.Tx, a Actor, kind string, in NumberRangeInput) (NumberRange, error) {
	spec, ok := rangeSpecByKind(strings.TrimSpace(kind))
	if !ok {
		return NumberRange{}, ErrInvalidRange
	}
	pattern := strings.TrimSpace(in.Pattern)
	if pattern == "" || utf8.RuneCountInString(pattern) > 64 || !reSeqToken.MatchString(pattern) {
		return NumberRange{}, fmt.Errorf("%w: Muster muss {NR} oder {NR:4} enthalten (max. 64 Zeichen)", ErrInvalidRange)
	}
	minDigits := in.MinDigits
	if minDigits == 0 {
		minDigits = 4
	}
	if minDigits < 1 || minDigits > 8 {
		return NumberRange{}, fmt.Errorf("%w: Stellenanzahl zwischen 1 und 8", ErrInvalidRange)
	}
	nextValue := in.NextValue
	if nextValue < 1 {
		nextValue = 1
	}
	resetPeriod := strings.TrimSpace(in.ResetPeriod)
	if resetPeriod == "" {
		resetPeriod = "yearly"
	}
	if resetPeriod != "never" && resetPeriod != "yearly" && resetPeriod != "monthly" {
		return NumberRange{}, fmt.Errorf("%w: ungültiger Reset-Zyklus", ErrInvalidRange)
	}

	var updatedAt time.Time
	err := tx.QueryRow(ctx, `
INSERT INTO number_ranges (tenant_id, kind, pattern, min_digits, next_value, reset_period, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, now())
ON CONFLICT (tenant_id, kind) DO UPDATE
SET pattern = EXCLUDED.pattern,
    min_digits = EXCLUDED.min_digits,
    next_value = EXCLUDED.next_value,
    reset_period = EXCLUDED.reset_period,
    updated_at = now()
RETURNING updated_at`, a.TenantID, spec.Kind, pattern, minDigits, nextValue, resetPeriod).Scan(&updatedAt)
	if err != nil {
		return NumberRange{}, err
	}
	if err := Audit(ctx, tx, a, "number_range.updated", "tenant", a.TenantID); err != nil {
		return NumberRange{}, err
	}
	return NumberRange{
		Kind:        spec.Kind,
		Label:       spec.Label,
		Pattern:     pattern,
		MinDigits:   minDigits,
		NextValue:   nextValue,
		ResetPeriod: resetPeriod,
		Preview:     FormatNumberPattern(pattern, time.Now(), nextValue, minDigits),
		Configured:  true,
		UpdatedAt:   &updatedAt,
	}, nil
}
