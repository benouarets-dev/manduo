package billing

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

// Gesetzliche Grenzen nach § 19 Abs. 1 UStG (Fassung ab 01.01.2025, Jahressteuergesetz 2024):
// - Vorjahresumsatz maximal 25.000,00 € (Netto)
// - Laufender Jahresumsatz maximal 100.000,00 € (Netto, sofortiger Wegfall ab Überschreiten)
// - Im Gründungsjahr maximal 25.000,00 € (Netto, sofortiger Wegfall ab Überschreiten)
const (
	SmallBusinessPriorYearLimitCents    int64 = 2_500_000
	SmallBusinessCurrentYearLimitCents  int64 = 10_000_000
	SmallBusinessFoundingYearLimitCents int64 = 2_500_000
)

// SmallBusinessStatus bildet die aktuelle Prüfung gegen § 19 Abs. 1 UStG ab.
type SmallBusinessStatus struct {
	Year                  int    `json:"year"`
	PriorYear             int    `json:"priorYear"`
	PriorYearNetCents     int64  `json:"priorYearNetCents"`
	PriorYearLimitCents   int64  `json:"priorYearLimitCents"`
	CurrentYearNetCents   int64  `json:"currentYearNetCents"`
	CurrentYearLimitCents int64  `json:"currentYearLimitCents"`
	IsFoundingYear        bool   `json:"isFoundingYear"`
	PriorYearExceeded     bool   `json:"priorYearExceeded"`
	CurrentYearExceeded   bool   `json:"currentYearExceeded"`
	Exceeded              bool   `json:"exceeded"`
	AutoSwitched          bool   `json:"autoSwitched"`
	Reason                string `json:"reason,omitempty"`
}

// TaxSettings liefert die zentrale Steuereinstellung des Mandanten samt Ausstellerprofil und § 19-Prüfung.
type TaxSettings struct {
	Profile             *Profile            `json:"profile"`
	TaxRegime           string              `json:"taxRegime"`
	DefaultVATRate      int64               `json:"defaultVatRate"`
	Locked              bool                `json:"locked"`
	SmallBusinessStatus SmallBusinessStatus `json:"smallBusinessStatus"`
}

var berlinTZ = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		return time.UTC
	}
	return loc
}()

func currentBerlinYear() int {
	return time.Now().In(berlinTZ).Year()
}

func formatEuroDE(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	p := message.NewPrinter(language.German)
	out := fmt.Sprintf("%s,%02d €", p.Sprintf("%d", cents/100), cents%100)
	if neg {
		return "-" + out
	}
	return out
}

func loadRawProfile(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (*Profile, error) {
	var p *Profile
	err := tx.QueryRow(ctx, `SELECT billing_profile FROM tenants WHERE id = $1`, tenantID).Scan(&p)
	return p, err
}

// EvaluateSmallBusinessStatus berechnet Vorjahres- und laufenden Jahresumsatz gegen § 19 Abs. 1 UStG.
// Verrechnete Abschläge auf Schlussrechnungen werden abgezogen, damit Umsätze nicht doppelt zählen.
func EvaluateSmallBusinessStatus(
	ctx context.Context,
	tx pgx.Tx,
	tenantID uuid.UUID,
	profile *Profile,
	refYear int,
	pendingNetCents int64,
) (SmallBusinessStatus, error) {
	if refYear <= 0 {
		refYear = currentBerlinYear()
	}
	priorYear := refYear - 1
	rows, err := tx.Query(ctx, `
SELECT EXTRACT(YEAR FROM invoice_date)::int AS yr,
       COALESCE(SUM(net_cents - COALESCE((final_settlement->>'deductedNetCents')::bigint, 0)), 0)::bigint
FROM invoices
WHERE tenant_id = $1
  AND kind = 'invoice'
  AND removed_at IS NULL
  AND status <> 'cancelled'
  AND type <> 'cancellation'
  AND EXTRACT(YEAR FROM invoice_date)::int IN ($2, $3)
GROUP BY 1`, tenantID, priorYear, refYear)
	if err != nil {
		return SmallBusinessStatus{}, err
	}
	defer rows.Close()

	var priorNet, currentNet int64
	for rows.Next() {
		var yr int
		var sum int64
		if err := rows.Scan(&yr, &sum); err != nil {
			return SmallBusinessStatus{}, err
		}
		if yr == priorYear {
			priorNet = sum
		} else if yr == refYear {
			currentNet = sum
		}
	}
	if err := rows.Err(); err != nil {
		return SmallBusinessStatus{}, err
	}
	if priorNet < 0 {
		priorNet = 0
	}
	if currentNet < 0 {
		currentNet = 0
	}
	if profile != nil {
		priorNet += profile.PriorYearExternalTurnoverCents
		currentNet += profile.CurrentYearExternalTurnoverCents
	}

	isFounding := profile != nil && profile.FoundedYear != nil && *profile.FoundedYear == refYear
	currentLimit := SmallBusinessCurrentYearLimitCents
	if isFounding {
		currentLimit = SmallBusinessFoundingYearLimitCents
	}
	priorExceeded := !isFounding && priorNet > SmallBusinessPriorYearLimitCents
	projectedCurrent := currentNet + max(0, pendingNetCents)
	currentExceeded := projectedCurrent > currentLimit

	st := SmallBusinessStatus{
		Year:                  refYear,
		PriorYear:             priorYear,
		PriorYearNetCents:     priorNet,
		PriorYearLimitCents:   SmallBusinessPriorYearLimitCents,
		CurrentYearNetCents:   currentNet,
		CurrentYearLimitCents: currentLimit,
		IsFoundingYear:        isFounding,
		PriorYearExceeded:     priorExceeded,
		CurrentYearExceeded:   currentExceeded,
		Exceeded:              priorExceeded || currentExceeded,
	}
	switch {
	case priorExceeded:
		st.Reason = fmt.Sprintf(
			"Vorjahresumsatz %d (%s) überschreitet die gesetzliche Grenze von %s gemäß § 19 Abs. 1 UStG – automatische Umstellung auf Regelbesteuerung.",
			priorYear, formatEuroDE(priorNet), formatEuroDE(SmallBusinessPriorYearLimitCents),
		)
	case currentExceeded && isFounding:
		st.Reason = fmt.Sprintf(
			"Umsatz im Gründungsjahr %d (%s) überschreitet die gesetzliche Grenze von %s gemäß § 19 Abs. 1 UStG – sofortige Umstellung auf Regelbesteuerung.",
			refYear, formatEuroDE(projectedCurrent), formatEuroDE(currentLimit),
		)
	case currentExceeded:
		st.Reason = fmt.Sprintf(
			"Laufender Jahresumsatz %d (%s) überschreitet die gesetzliche Sofortgrenze von %s gemäß § 19 Abs. 1 UStG – sofortige Umstellung auf Regelbesteuerung.",
			refYear, formatEuroDE(projectedCurrent), formatEuroDE(currentLimit),
		)
	}
	return st, nil
}

func persistAutoSwitchToStandard(ctx context.Context, tx pgx.Tx, a database.Actor, profile *Profile, status *SmallBusinessStatus) error {
	now := time.Now().UTC().Format(time.RFC3339)
	profile.TaxRegime = TaxStandard
	if profile.DefaultVATRate == 0 {
		profile.DefaultVATRate = 1900
	}
	profile.SmallBusinessAutoSwitchedAt = &now
	profile.SmallBusinessAutoSwitchReason = status.Reason
	status.AutoSwitched = true

	stored := *profile
	stored.SmallBusinessStatus = nil
	if _, err := tx.Exec(ctx, `UPDATE tenants SET billing_profile = $2 WHERE id = $1`, a.TenantID, stored); err != nil {
		return err
	}
	if err := database.Audit(ctx, tx, a, "billing.tax_regime_auto_switched", "tenant", a.TenantID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT notify_tenant_staff($1, $2, $3, $4, $5)`,
		a.TenantID,
		"billing.tax_regime_auto_switched",
		"Kleinunternehmerregelung automatisch auf Regelbesteuerung umgestellt",
		status.Reason,
		"/settings?tab=invoice-profile",
	)
	return err
}

// GetTaxSettings liefert die zentrale Steuereinstellung inkl. Profil und § 19-Status.
// Ist die Kleinunternehmerregelung aktiv, aber die gesetzliche Grenze bereits überschritten,
// wird die Einstellung automatisch auf Regelbesteuerung umgestellt.
func GetTaxSettings(ctx context.Context, tx pgx.Tx, a database.Actor) (TaxSettings, error) {
	profile, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil {
		return TaxSettings{}, err
	}
	status, err := EvaluateSmallBusinessStatus(ctx, tx, a.TenantID, profile, currentBerlinYear(), 0)
	if err != nil {
		return TaxSettings{}, err
	}
	if profile != nil && profile.TaxRegime == TaxSmallBusiness && status.Exceeded {
		if err := persistAutoSwitchToStandard(ctx, tx, a, profile, &status); err != nil {
			return TaxSettings{}, err
		}
	}
	if profile != nil {
		stCopy := status
		profile.SmallBusinessStatus = &stCopy
	}
	regime := TaxStandard
	defaultRate := int64(1900)
	locked := false
	if profile != nil && profile.TaxRegime != "" {
		regime = profile.TaxRegime
		locked = true
		if regime == TaxSmallBusiness {
			defaultRate = 0
		} else if profile.DefaultVATRate == 700 || profile.DefaultVATRate == 1900 || profile.DefaultVATRate == 0 {
			if profile.DefaultVATRate != 0 {
				defaultRate = profile.DefaultVATRate
			}
		}
	}
	return TaxSettings{
		Profile:             profile,
		TaxRegime:           regime,
		DefaultVATRate:      defaultRate,
		Locked:              locked,
		SmallBusinessStatus: status,
	}, nil
}

// EstimatePendingNetCents summiert die vorläufigen Positionsnettos für die § 19-Prüfung.
func EstimatePendingNetCents(raw []NativeInvoiceItemInput) int64 {
	var sum int64
	for _, it := range raw {
		if it.QuantityMilli <= 0 || it.PriceCents <= 0 {
			continue
		}
		sum += (it.QuantityMilli*it.PriceCents + 500) / 1000
	}
	return sum
}

// ResolveTaxRegimeForInvoice setzt die zentrale Steuereinstellung aus dem Rechnungsprofil durch
// und führt bei Überschreiten der § 19 UStG-Grenzen sofort den gesetzlichen Wechsel auf Regelbesteuerung durch.
func ResolveTaxRegimeForInvoice(
	ctx context.Context,
	tx pgx.Tx,
	a database.Actor,
	requestedRegime string,
	invoiceDate string,
	items []NativeInvoiceItemInput,
	pendingNetCents int64,
) (string, []NativeInvoiceItemInput, bool, error) {
	return resolveTaxRegimeForInvoice(ctx, tx, a, requestedRegime, invoiceDate, items, pendingNetCents, true, SubscriptionChargeProjection{})
}

func resolveTaxRegimeForInvoice(
	ctx context.Context,
	tx pgx.Tx,
	a database.Actor,
	requestedRegime string,
	invoiceDate string,
	items []NativeInvoiceItemInput,
	pendingNetCents int64,
	persist bool,
	projection SubscriptionChargeProjection,
) (string, []NativeInvoiceItemInput, bool, error) {
	requestedRegime = strings.TrimSpace(requestedRegime)
	profile, err := loadRawProfile(ctx, tx, a.TenantID)
	if err != nil {
		return "", nil, false, err
	}
	// Abwärtskompatibilität für Mandate ohne im Rechnungsprofil festgelegte Steuereinstellung.
	if profile == nil || profile.TaxRegime == "" {
		if requestedRegime == "" {
			return TaxStandard, items, false, nil
		}
		return requestedRegime, items, false, nil
	}

	refYear := currentBerlinYear()
	if day, err := time.Parse(time.DateOnly, invoiceDate); err == nil && day.Year() > 0 {
		refYear = day.Year()
	}

	if profile.TaxRegime == TaxSmallBusiness && !projection.SwitchedToStandard {
		switch projection.InvoiceYear {
		case refYear:
			pendingNetCents += projection.NetCents
		case refYear - 1:
			profile.PriorYearExternalTurnoverCents += projection.NetCents
		}
		status, err := EvaluateSmallBusinessStatus(ctx, tx, a.TenantID, profile, refYear, pendingNetCents)
		if err != nil {
			return "", nil, false, err
		}
		if status.Exceeded {
			if persist {
				if err := persistAutoSwitchToStandard(ctx, tx, a, profile, &status); err != nil {
					return "", nil, false, err
				}
			}
			// § 19 Abs. 1 UStG (ab 2025): Bereits der die Grenze überschreitende Umsatz ist regulär steuerpflichtig.
			defaultRate := profile.DefaultVATRate
			if defaultRate == 0 {
				defaultRate = 1900
			}
			adjusted := make([]NativeInvoiceItemInput, len(items))
			copy(adjusted, items)
			for i := range adjusted {
				if adjusted[i].TaxRate == 0 {
					adjusted[i].TaxRate = defaultRate
				}
			}
			return TaxStandard, adjusted, true, nil
		}
		if requestedRegime != "" && requestedRegime != TaxSmallBusiness {
			return "", nil, false, customers.ValidationError{
				"taxRegime": "Die Steuereinstellung wird zentral im Rechnungsprofil (Kleinunternehmer § 19 UStG) gesteuert.",
			}
		}
		return TaxSmallBusiness, items, false, nil
	}

	// Profil steht auf Regelbesteuerung (standard): Kleinunternehmer darf nicht versehentlich gewählt werden.
	if requestedRegime == "" {
		return TaxStandard, items, false, nil
	}
	if requestedRegime == TaxSmallBusiness {
		return "", nil, false, customers.ValidationError{
			"taxRegime": "Die Kleinunternehmerregelung (§ 19 UStG) ist im Rechnungsprofil nicht aktiviert.",
		}
	}
	return requestedRegime, items, false, nil
}
