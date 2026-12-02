package customers

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

const maxCSVImportRows = 1000

type CSVImportInput struct {
	CSV            string `json:"csv"`
	DryRun         bool   `json:"dryRun"`
	SkipDuplicates bool   `json:"skipDuplicates"`
}

type CSVImportRow struct {
	Line        int        `json:"line"`
	DisplayName string     `json:"displayName"`
	Kind        Kind       `json:"kind"`
	Status      string     `json:"status"` // "ready", "imported", "duplicate", "error"
	Reason      string     `json:"reason,omitempty"`
	DuplicateID *uuid.UUID `json:"duplicateId,omitempty"`
	CustomerID  *uuid.UUID `json:"customerId,omitempty"`
}

type CSVImportResult struct {
	DryRun        bool           `json:"dryRun"`
	TotalRows     int            `json:"totalRows"`
	ValidRows     int            `json:"validRows"`
	DuplicateRows int            `json:"duplicateRows"`
	ErrorRows     int            `json:"errorRows"`
	ImportedCount int            `json:"importedCount"`
	Rows          []CSVImportRow `json:"rows"`
}

type existingIndex struct {
	byNumber   map[string]uuid.UUID
	byVAT      map[string]uuid.UUID
	byEmail    map[string]uuid.UUID
	byNameZip  map[string]uuid.UUID
	byNameOnly map[string]uuid.UUID
}

func newExistingIndex() *existingIndex {
	return &existingIndex{
		byNumber:   map[string]uuid.UUID{},
		byVAT:      map[string]uuid.UUID{},
		byEmail:    map[string]uuid.UUID{},
		byNameZip:  map[string]uuid.UUID{},
		byNameOnly: map[string]uuid.UUID{},
	}
}

func (idx *existingIndex) add(id uuid.UUID, number, vat, email, displayName, postalCode string) {
	if n := strings.ToLower(strings.TrimSpace(number)); n != "" {
		idx.byNumber[n] = id
	}
	if v := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(vat), " ", "")); v != "" {
		idx.byVAT[v] = id
	}
	if e := strings.ToLower(strings.TrimSpace(email)); e != "" {
		idx.byEmail[e] = id
	}
	name := strings.ToLower(strings.Join(strings.Fields(displayName), " "))
	zip := strings.ToLower(strings.TrimSpace(postalCode))
	if name != "" {
		if zip != "" {
			idx.byNameZip[name+"|"+zip] = id
		}
		if _, exists := idx.byNameOnly[name]; !exists {
			idx.byNameOnly[name] = id
		}
	}
}

func (idx *existingIndex) find(in Input) (uuid.UUID, string, bool) {
	if n := strings.ToLower(strings.TrimSpace(in.Number)); n != "" {
		if id, ok := idx.byNumber[n]; ok {
			return id, "Kundennummer bereits vorhanden", true
		}
	}
	if v := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(in.VATID), " ", "")); v != "" {
		if id, ok := idx.byVAT[v]; ok {
			return id, "USt-IdNr. bereits vorhanden", true
		}
	}
	if e := strings.ToLower(strings.TrimSpace(in.Email)); e != "" {
		if id, ok := idx.byEmail[e]; ok {
			return id, "E-Mail-Adresse bereits vorhanden", true
		}
	}
	name := strings.ToLower(strings.Join(strings.Fields(in.displayName()), " "))
	zip := strings.ToLower(strings.TrimSpace(in.PostalCode))
	if name != "" {
		if zip != "" {
			if id, ok := idx.byNameZip[name+"|"+zip]; ok {
				return id, "Name und PLZ bereits vorhanden", true
			}
		} else if id, ok := idx.byNameOnly[name]; ok {
			return id, "Kundenname bereits vorhanden", true
		}
	}
	return uuid.Nil, "", false
}

func detectDelimiter(headerLine string) rune {
	if strings.Count(headerLine, ";") > strings.Count(headerLine, ",") {
		return ';'
	}
	return ','
}

func normalizeHeader(h string) string {
	h = strings.TrimPrefix(strings.TrimSpace(h), "\ufeff")
	h = strings.ToLower(h)
	replacer := strings.NewReplacer(" ", "", "-", "", "_", "", ".", "", "ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
	return replacer.Replace(h)
}

func mapCSVHeaders(raw []string) map[string]int {
	cols := map[string]int{}
	for i, h := range raw {
		switch normalizeHeader(h) {
		case "kind", "art", "typ", "type":
			cols["kind"] = i
		case "number", "kundennummer", "nummer", "customernumber":
			cols["number"] = i
		case "name", "firma", "unternehmen", "organisation", "organization", "company":
			cols["name"] = i
		case "firstname", "vorname":
			cols["firstName"] = i
		case "lastname", "nachname", "familienname":
			cols["lastName"] = i
		case "email", "mail":
			cols["email"] = i
		case "phone", "telefon", "tel":
			cols["phone"] = i
		case "street", "strasse":
			cols["street"] = i
		case "postalcode", "plz", "postleitzahl", "zip":
			cols["postalCode"] = i
		case "city", "ort", "stadt":
			cols["city"] = i
		case "country", "land":
			cols["country"] = i
		case "vatid", "ustid", "ustidnr", "uid":
			cols["vatId"] = i
		case "leitwegid", "leitweg":
			cols["leitwegId"] = i
		}
	}
	return cols
}

func cell(rec []string, cols map[string]int, key string) string {
	idx, ok := cols[key]
	if !ok || idx < 0 || idx >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[idx])
}

func parseKind(raw string, name, first, last string) Kind {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "organization", "organisation", "firma", "b2b", "unternehmen":
		return Organization
	case "person", "privat", "privatkunde", "b2c":
		return Person
	case "":
		if name != "" {
			return Organization
		}
		if first != "" || last != "" {
			return Person
		}
		return Organization
	default:
		return Kind(strings.ToLower(strings.TrimSpace(raw)))
	}
}

func firstValidationMessage(err error) string {
	var v ValidationError
	if errors.As(err, &v) {
		for k, msg := range v {
			return k + ": " + msg
		}
	}
	return err.Error()
}

// ImportCSV prüft eine CSV-Liste gegen den bestehenden Kundenstamm auf Dubletten und importiert
// (außer bei dryRun=true) gültige Kunden transaktional.
func ImportCSV(ctx context.Context, tx pgx.Tx, a database.Actor, in CSVImportInput) (CSVImportResult, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(in.CSV), "\ufeff")
	if raw == "" {
		return CSVImportResult{}, ValidationError{"csv": "CSV-Inhalt darf nicht leer sein."}
	}
	firstLine, _, _ := strings.Cut(raw, "\n")
	reader := csv.NewReader(strings.NewReader(raw))
	reader.Comma = detectDelimiter(firstLine)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return CSVImportResult{}, ValidationError{"csv": "CSV-Kopfzeile konnte nicht gelesen werden."}
	}
	cols := mapCSVHeaders(header)
	if _, hasName := cols["name"]; !hasName {
		if _, hasLast := cols["lastName"]; !hasLast {
			return CSVImportResult{}, ValidationError{"csv": "Kopfzeile benötigt mindestens die Spalte name/firma oder nachname/lastName."}
		}
	}

	idx := newExistingIndex()
	rows, err := tx.Query(ctx, `
SELECT id, number, vat_id, email, display_name, postal_code
FROM customers
WHERE tenant_id = $1 AND archived_at IS NULL AND (source = 'sevdesk' OR NOT app_managed())`, a.TenantID)
	if err != nil {
		return CSVImportResult{}, err
	}
	for rows.Next() {
		var id uuid.UUID
		var number, vat, email, displayName, postalCode string
		if err := rows.Scan(&id, &number, &vat, &email, &displayName, &postalCode); err != nil {
			rows.Close()
			return CSVImportResult{}, err
		}
		idx.add(id, number, vat, email, displayName, postalCode)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return CSVImportResult{}, err
	}

	res := CSVImportResult{DryRun: in.DryRun, Rows: []CSVImportRow{}}
	type prepared struct {
		rowIdx int
		input  Input
	}
	var toCreate []prepared

	line := 1
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return CSVImportResult{}, ValidationError{"csv": "Ungültige CSV-Zeile."}
		}
		line++
		allEmpty := true
		for _, v := range rec {
			if strings.TrimSpace(v) != "" {
				allEmpty = false
				break
			}
		}
		if allEmpty {
			continue
		}
		if res.TotalRows >= maxCSVImportRows {
			return CSVImportResult{}, ValidationError{"csv": "Höchstens 1000 Zeilen pro Import zulässig."}
		}
		res.TotalRows++

		name := cell(rec, cols, "name")
		first := cell(rec, cols, "firstName")
		last := cell(rec, cols, "lastName")
		ci := Input{
			Kind:       parseKind(cell(rec, cols, "kind"), name, first, last),
			Number:     cell(rec, cols, "number"),
			Name:       name,
			FirstName:  first,
			LastName:   last,
			Email:      cell(rec, cols, "email"),
			Phone:      cell(rec, cols, "phone"),
			Street:     cell(rec, cols, "street"),
			PostalCode: cell(rec, cols, "postalCode"),
			City:       cell(rec, cols, "city"),
			Country:    cell(rec, cols, "country"),
			VATID:      cell(rec, cols, "vatId"),
			LeitwegID:  cell(rec, cols, "leitwegId"),
		}

		row := CSVImportRow{Line: line, Kind: ci.Kind, DisplayName: strings.TrimSpace(ci.displayName())}
		if err := ci.Validate(); err != nil {
			row.Status = "error"
			row.Reason = firstValidationMessage(err)
			res.ErrorRows++
			res.Rows = append(res.Rows, row)
			continue
		}
		if ci.VATID != "" && !ValidVATID(ci.VATID) {
			row.Status = "error"
			row.Reason = "vatId: Ungültiges USt-IdNr.-Format."
			res.ErrorRows++
			res.Rows = append(res.Rows, row)
			continue
		}
		row.DisplayName = ci.displayName()
		if dupID, reason, found := idx.find(ci); found {
			row.Status = "duplicate"
			row.Reason = reason
			if dupID != uuid.Nil {
				id := dupID
				row.DuplicateID = &id
			}
			res.DuplicateRows++
			res.Rows = append(res.Rows, row)
			continue
		}

		// Für interne Dublettenprüfung innerhalb derselben CSV-Datei vormerken.
		idx.add(uuid.Nil, ci.Number, ci.VATID, ci.Email, ci.displayName(), ci.PostalCode)
		row.Status = "ready"
		res.ValidRows++
		toCreate = append(toCreate, prepared{rowIdx: len(res.Rows), input: ci})
		res.Rows = append(res.Rows, row)
	}

	if in.DryRun {
		return res, nil
	}
	if res.ErrorRows > 0 || (res.DuplicateRows > 0 && !in.SkipDuplicates) {
		return res, nil
	}
	for _, p := range toCreate {
		created, err := Create(ctx, tx, a, p.input)
		if err != nil {
			return CSVImportResult{}, err
		}
		id := created.ID
		res.Rows[p.rowIdx].Status = "imported"
		res.Rows[p.rowIdx].CustomerID = &id
		res.ImportedCount++
	}
	if res.ImportedCount > 0 {
		if err := database.Audit(ctx, tx, a, "customer.csv_imported", "tenant", a.TenantID); err != nil {
			return CSVImportResult{}, err
		}
	}
	return res, nil
}
