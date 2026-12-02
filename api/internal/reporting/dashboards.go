package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
)

// ErrStale meldet, dass das Dashboard inzwischen von jemand anderem geändert wurde.
var ErrStale = errors.New("stale")

// Visualization ist die Darstellungsart einer Karte.
type Visualization string

const (
	VizStat  Visualization = "stat"
	VizLine  Visualization = "line"
	VizBar   Visualization = "bar"
	VizPie   Visualization = "pie"
	VizTable Visualization = "table"
)

// allowed legt fest, welche Darstellung zu welcher Ergebnisform passt.
var allowed = map[Kind][]Visualization{
	KindSeries:     {VizLine, VizBar, VizStat, VizTable},
	KindCategories: {VizBar, VizPie, VizTable, VizStat},
	KindValue:      {VizStat, VizTable},
}

// Panel ist eine Karte im Raster: Breite in zwölf Spalten, Höhe in Rasterzeilen.
type Panel struct {
	ID            string        `json:"id"`
	Title         string        `json:"title"`
	Metric        string        `json:"metric"`
	Visualization Visualization `json:"visualization"`
	// Range überschreibt den Zeitraum des Dashboards; leer heißt übernehmen.
	Range  string `json:"range"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Dashboard struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	TimeRange   string    `json:"timeRange"`
	Panels      []Panel   `json:"panels"`
	Version     int       `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type DashboardInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	TimeRange   string  `json:"timeRange"`
	Panels      []Panel `json:"panels"`
	// Version ist beim Ändern Pflicht und schützt vor überschriebenen Änderungen.
	Version int `json:"version"`
}

const maxPanels = 40

func (in *DashboardInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 120 || utf8.RuneCountInString(in.Description) > 500 {
		return ErrInvalid
	}
	if in.TimeRange == "" {
		in.TimeRange = "90d"
	}
	if !ValidRange(in.TimeRange) {
		return ErrInvalidRange
	}
	if in.Panels == nil {
		in.Panels = []Panel{}
	}
	if len(in.Panels) > maxPanels {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for i := range in.Panels {
		p := &in.Panels[i]
		p.Title = strings.TrimSpace(p.Title)
		if _, err := uuid.Parse(p.ID); err != nil || seen[p.ID] {
			return ErrInvalid
		}
		seen[p.ID] = true
		m, ok := findMetric(p.Metric)
		if !ok {
			return ErrUnknownMetric
		}
		if p.Title == "" {
			p.Title = m.Label
		}
		if utf8.RuneCountInString(p.Title) > 120 {
			return ErrInvalid
		}
		fits := false
		for _, v := range allowed[m.Kind] {
			fits = fits || v == p.Visualization
		}
		if !fits {
			return ErrInvalid
		}
		if p.Range != "" && !ValidRange(p.Range) {
			return ErrInvalidRange
		}
		p.Width = min(max(p.Width, 2), 12)
		p.Height = min(max(p.Height, 1), 4)
	}
	return nil
}

const dashboardColumns = `id, title, description, time_range, panels, version, created_at, updated_at`

func scanDashboard(row pgx.Row) (Dashboard, error) {
	var d Dashboard
	var panels []byte
	if err := row.Scan(&d.ID, &d.Title, &d.Description, &d.TimeRange, &panels, &d.Version, &d.CreatedAt, &d.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return d, ErrNotFound
		}
		return d, err
	}
	if err := json.Unmarshal(panels, &d.Panels); err != nil || d.Panels == nil {
		d.Panels = []Panel{}
	}
	return d, nil
}

func ListDashboards(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Dashboard, error) {
	rows, err := tx.Query(ctx, `SELECT `+dashboardColumns+` FROM reporting_dashboards
WHERE tenant_id = $1 ORDER BY position, created_at`, a.TenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dashboard{}
	for rows.Next() {
		d, err := scanDashboard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func GetDashboard(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Dashboard, error) {
	return scanDashboard(tx.QueryRow(ctx, `SELECT `+dashboardColumns+` FROM reporting_dashboards
WHERE tenant_id = $1 AND id = $2`, a.TenantID, id))
}

func CreateDashboard(ctx context.Context, tx pgx.Tx, a database.Actor, in DashboardInput) (Dashboard, error) {
	if err := in.normalize(); err != nil {
		return Dashboard{}, err
	}
	panels, err := json.Marshal(in.Panels)
	if err != nil {
		return Dashboard{}, err
	}
	d, err := scanDashboard(tx.QueryRow(ctx, `
INSERT INTO reporting_dashboards (tenant_id, title, description, time_range, panels, position, created_by)
VALUES ($1, $2, $3, $4, $5,
        (SELECT COALESCE(MAX(position), -1) + 1 FROM reporting_dashboards WHERE tenant_id = $1), $6)
RETURNING `+dashboardColumns, a.TenantID, in.Title, in.Description, in.TimeRange, panels, a.UserID))
	if err != nil {
		return d, err
	}
	return d, database.Audit(ctx, tx, a, "reporting_dashboard.created", "reporting_dashboard", d.ID)
}

func UpdateDashboard(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in DashboardInput) (Dashboard, error) {
	if err := in.normalize(); err != nil {
		return Dashboard{}, err
	}
	panels, err := json.Marshal(in.Panels)
	if err != nil {
		return Dashboard{}, err
	}
	d, err := scanDashboard(tx.QueryRow(ctx, `
UPDATE reporting_dashboards
SET title = $3, description = $4, time_range = $5, panels = $6, version = version + 1, updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND version = $7
RETURNING `+dashboardColumns, a.TenantID, id, in.Title, in.Description, in.TimeRange, panels, in.Version))
	if errors.Is(err, ErrNotFound) {
		if _, getErr := GetDashboard(ctx, tx, a, id); getErr == nil {
			return Dashboard{}, ErrStale
		}
	}
	if err != nil {
		return d, err
	}
	return d, database.Audit(ctx, tx, a, "reporting_dashboard.updated", "reporting_dashboard", d.ID)
}

func DeleteDashboard(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM reporting_dashboards WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return database.Audit(ctx, tx, a, "reporting_dashboard.deleted", "reporting_dashboard", id)
}
