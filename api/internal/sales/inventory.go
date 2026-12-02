package sales

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

var (
	ErrWarehouseInUse    = errors.New("warehouse is in use")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrWarehouseArchived = errors.New("warehouse is archived")
)

type WarehouseInput struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	Location    string `json:"location"`
	Description string `json:"description"`
	IsDefault   bool   `json:"isDefault"`
}

type Warehouse struct {
	WarehouseInput
	ID              uuid.UUID  `json:"id"`
	ArticleCount    int        `json:"articleCount"`
	TotalStockMilli int64      `json:"totalStockMilli"`
	ArchivedAt      *time.Time `json:"archivedAt"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type StockItem struct {
	ArticleID     uuid.UUID `json:"articleId"`
	ArticleNumber string    `json:"articleNumber"`
	ArticleName   string    `json:"articleName"`
	ArticleUnit   string    `json:"articleUnit"`
	WarehouseID   uuid.UUID `json:"warehouseId"`
	WarehouseName string    `json:"warehouseName"`
	WarehouseCode string    `json:"warehouseCode"`
	QuantityMilli int64     `json:"quantityMilli"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type MovementInput struct {
	ArticleID         uuid.UUID  `json:"articleId"`
	WarehouseID       uuid.UUID  `json:"warehouseId"`
	TargetWarehouseID *uuid.UUID `json:"targetWarehouseId,omitempty"`
	Kind              string     `json:"kind"` // in | out | transfer | adjustment
	QuantityMilli     int64      `json:"quantityMilli"`
	Reference         string     `json:"reference"`
	Note              string     `json:"note"`
}

type InventoryMovement struct {
	ID                  uuid.UUID  `json:"id"`
	ArticleID           uuid.UUID  `json:"articleId"`
	ArticleNumber       string     `json:"articleNumber"`
	ArticleName         string     `json:"articleName"`
	ArticleUnit         string     `json:"articleUnit"`
	WarehouseID         uuid.UUID  `json:"warehouseId"`
	WarehouseName       string     `json:"warehouseName"`
	TargetWarehouseID   *uuid.UUID `json:"targetWarehouseId,omitempty"`
	TargetWarehouseName *string    `json:"targetWarehouseName,omitempty"`
	Kind                string     `json:"kind"`
	QuantityMilli       int64      `json:"quantityMilli"`
	Reference           string     `json:"reference"`
	Note                string     `json:"note"`
	CreatedBy           string     `json:"createdBy"`
	CreatedAt           time.Time  `json:"createdAt"`
}

func (in *WarehouseInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.TrimSpace(in.Code)
	in.Location = strings.TrimSpace(in.Location)
	in.Description = strings.TrimSpace(in.Description)
	v := customers.ValidationError{}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || strings.ContainsRune(in.Name, 0) {
		v["name"] = "Gib einen Lagernamen mit höchstens 120 Zeichen an."
	}
	if utf8.RuneCountInString(in.Code) > 40 || strings.ContainsRune(in.Code, 0) {
		v["code"] = "Das Kürzel darf höchstens 40 Zeichen lang sein."
	}
	if utf8.RuneCountInString(in.Location) > 240 || strings.ContainsRune(in.Location, 0) {
		v["location"] = "Der Standort darf höchstens 240 Zeichen lang sein."
	}
	if utf8.RuneCountInString(in.Description) > 500 || strings.ContainsRune(in.Description, 0) {
		v["description"] = "Die Beschreibung darf höchstens 500 Zeichen lang sein."
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

const selectWarehouse = `
SELECT w.id, w.name, w.code, w.location, w.description, w.is_default,
       COALESCE((SELECT COUNT(*)::int FROM inventory_stock s WHERE s.tenant_id = w.tenant_id AND s.warehouse_id = w.id AND s.quantity_milli > 0), 0),
       COALESCE((SELECT SUM(s.quantity_milli)::bigint FROM inventory_stock s WHERE s.tenant_id = w.tenant_id AND s.warehouse_id = w.id), 0),
       w.archived_at, w.created_at
FROM inventory_warehouses w
WHERE w.tenant_id = $1`

func scanWarehouse(row pgx.CollectableRow) (w Warehouse, err error) {
	err = row.Scan(&w.ID, &w.Name, &w.Code, &w.Location, &w.Description, &w.IsDefault, &w.ArticleCount, &w.TotalStockMilli, &w.ArchivedAt, &w.CreatedAt)
	return w, err
}

func ListWarehouses(ctx context.Context, tx pgx.Tx, a database.Actor) ([]Warehouse, error) {
	rows, err := tx.Query(ctx, selectWarehouse+` ORDER BY w.archived_at NULLS FIRST, w.is_default DESC, lower(w.name), w.id`, a.TenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanWarehouse)
}

func getWarehouse(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (Warehouse, error) {
	rows, err := tx.Query(ctx, selectWarehouse+` AND w.id = $2`, a.TenantID, id)
	if err != nil {
		return Warehouse{}, err
	}
	w, err := pgx.CollectExactlyOneRow(rows, scanWarehouse)
	if errors.Is(err, pgx.ErrNoRows) {
		return Warehouse{}, customers.ErrNotFound
	}
	return w, err
}

func CreateWarehouse(ctx context.Context, tx pgx.Tx, a database.Actor, in WarehouseInput) (Warehouse, error) {
	if err := in.validate(); err != nil {
		return Warehouse{}, err
	}
	// Erstes Lager automatisch als Standard markieren, falls noch keins existiert.
	if !in.IsDefault {
		var hasAny bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inventory_warehouses WHERE tenant_id = $1 AND archived_at IS NULL)`, a.TenantID).Scan(&hasAny); err != nil {
			return Warehouse{}, err
		}
		if !hasAny {
			in.IsDefault = true
		}
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE inventory_warehouses SET is_default = false WHERE tenant_id = $1 AND is_default`, a.TenantID); err != nil {
			return Warehouse{}, err
		}
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
INSERT INTO inventory_warehouses (tenant_id, name, code, location, description, is_default)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		a.TenantID, in.Name, in.Code, in.Location, in.Description, in.IsDefault).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "inventory_warehouses_tenant_name" {
			return Warehouse{}, customers.ValidationError{"name": "Ein Lager mit diesem Namen existiert bereits."}
		}
		return Warehouse{}, err
	}
	if err := database.Audit(ctx, tx, a, "warehouse.created", "warehouse", id); err != nil {
		return Warehouse{}, err
	}
	return getWarehouse(ctx, tx, a, id)
}

func UpdateWarehouse(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID, in WarehouseInput) (Warehouse, error) {
	if err := in.validate(); err != nil {
		return Warehouse{}, err
	}
	cur, err := getWarehouse(ctx, tx, a, id)
	if err != nil {
		return Warehouse{}, err
	}
	if cur.ArchivedAt != nil {
		return Warehouse{}, ErrWarehouseArchived
	}
	if in.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE inventory_warehouses SET is_default = false WHERE tenant_id = $1 AND id <> $2 AND is_default`, a.TenantID, id); err != nil {
			return Warehouse{}, err
		}
	}
	_, err = tx.Exec(ctx, `
UPDATE inventory_warehouses
SET name = $3, code = $4, location = $5, description = $6, is_default = $7
WHERE tenant_id = $1 AND id = $2`,
		a.TenantID, id, in.Name, in.Code, in.Location, in.Description, in.IsDefault)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "inventory_warehouses_tenant_name" {
			return Warehouse{}, customers.ValidationError{"name": "Ein Lager mit diesem Namen existiert bereits."}
		}
		return Warehouse{}, err
	}
	if err := database.Audit(ctx, tx, a, "warehouse.updated", "warehouse", id); err != nil {
		return Warehouse{}, err
	}
	return getWarehouse(ctx, tx, a, id)
}

func DeleteWarehouse(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) error {
	if _, err := getWarehouse(ctx, tx, a, id); err != nil {
		return err
	}
	var used bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM inventory_movements WHERE tenant_id = $1 AND (warehouse_id = $2 OR target_warehouse_id = $2)
) OR EXISTS (
  SELECT 1 FROM inventory_stock WHERE tenant_id = $1 AND warehouse_id = $2 AND quantity_milli > 0
)`, a.TenantID, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrWarehouseInUse
	}
	tag, err := tx.Exec(ctx, `DELETE FROM inventory_warehouses WHERE tenant_id = $1 AND id = $2`, a.TenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return customers.ErrNotFound
	}
	return database.Audit(ctx, tx, a, "warehouse.deleted", "warehouse", id)
}

func ListStock(ctx context.Context, tx pgx.Tx, a database.Actor, warehouseID, articleID *uuid.UUID, search string) ([]StockItem, error) {
	rows, err := tx.Query(ctx, `
SELECT s.article_id, ar.number, ar.name, ar.unit,
       s.warehouse_id, w.name, w.code,
       s.quantity_milli, s.updated_at
FROM inventory_stock s
JOIN articles ar ON ar.tenant_id = s.tenant_id AND ar.id = s.article_id
JOIN inventory_warehouses w ON w.tenant_id = s.tenant_id AND w.id = s.warehouse_id
WHERE s.tenant_id = $1
  AND ($2::uuid IS NULL OR s.warehouse_id = $2)
  AND ($3::uuid IS NULL OR s.article_id = $3)
  AND s.quantity_milli > 0
  AND ($4 = '' OR strpos(lower(concat_ws(' ', ar.number, ar.name, w.name, w.code, w.location)), lower($4)) > 0)
ORDER BY lower(w.name), lower(ar.name)`, a.TenantID, warehouseID, articleID, search)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[StockItem])
}

func ListMovements(ctx context.Context, tx pgx.Tx, a database.Actor, warehouseID, articleID *uuid.UUID, kind, search string, limit int) ([]InventoryMovement, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	kind = strings.TrimSpace(kind)
	rows, err := tx.Query(ctx, `
SELECT m.id, m.article_id, ar.number, ar.name, ar.unit,
       m.warehouse_id, w.name,
       m.target_warehouse_id, tw.name,
       m.kind, m.quantity_milli, m.reference, m.note,
       u.display_name, m.created_at
FROM inventory_movements m
JOIN articles ar ON ar.tenant_id = m.tenant_id AND ar.id = m.article_id
JOIN inventory_warehouses w ON w.tenant_id = m.tenant_id AND w.id = m.warehouse_id
LEFT JOIN inventory_warehouses tw ON tw.tenant_id = m.tenant_id AND tw.id = m.target_warehouse_id
JOIN users u ON u.id = m.created_by
WHERE m.tenant_id = $1
  AND ($2::uuid IS NULL OR m.warehouse_id = $2 OR m.target_warehouse_id = $2)
  AND ($3::uuid IS NULL OR m.article_id = $3)
  AND ($4 = '' OR m.kind = $4)
  AND ($5 = '' OR strpos(lower(concat_ws(' ', ar.number, ar.name, w.name, w.code, w.location,
                                        tw.name, tw.code, tw.location, m.reference, m.note)), lower($5)) > 0)
ORDER BY m.created_at DESC, m.id DESC
LIMIT $6`, a.TenantID, warehouseID, articleID, kind, search, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[InventoryMovement])
}

func getMovement(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (InventoryMovement, error) {
	rows, err := tx.Query(ctx, `
SELECT m.id, m.article_id, ar.number, ar.name, ar.unit,
       m.warehouse_id, w.name,
       m.target_warehouse_id, tw.name,
       m.kind, m.quantity_milli, m.reference, m.note,
       u.display_name, m.created_at
FROM inventory_movements m
JOIN articles ar ON ar.tenant_id = m.tenant_id AND ar.id = m.article_id
JOIN inventory_warehouses w ON w.tenant_id = m.tenant_id AND w.id = m.warehouse_id
LEFT JOIN inventory_warehouses tw ON tw.tenant_id = m.tenant_id AND tw.id = m.target_warehouse_id
JOIN users u ON u.id = m.created_by
WHERE m.tenant_id = $1 AND m.id = $2`, a.TenantID, id)
	if err != nil {
		return InventoryMovement{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[InventoryMovement])
	if errors.Is(err, pgx.ErrNoRows) {
		return InventoryMovement{}, customers.ErrNotFound
	}
	return m, err
}

func adjustWarehouseStock(ctx context.Context, tx pgx.Tx, tenantID, articleID, warehouseID uuid.UUID, deltaMilli int64) error {
	var current int64
	err := tx.QueryRow(ctx, `
SELECT quantity_milli FROM inventory_stock
WHERE tenant_id = $1 AND article_id = $2 AND warehouse_id = $3
FOR UPDATE`, tenantID, articleID, warehouseID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		current = 0
	} else if err != nil {
		return err
	}
	next := current + deltaMilli
	if next < 0 {
		return customers.ValidationError{"quantityMilli": "Nicht genügend Bestand in diesem Lager verfügbar."}
	}
	_, err = tx.Exec(ctx, `
INSERT INTO inventory_stock (tenant_id, article_id, warehouse_id, quantity_milli, updated_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (tenant_id, article_id, warehouse_id)
DO UPDATE SET quantity_milli = $4, updated_at = now()`,
		tenantID, articleID, warehouseID, next)
	return err
}

func RecordMovement(ctx context.Context, tx pgx.Tx, a database.Actor, in MovementInput) (InventoryMovement, error) {
	in.Kind = strings.TrimSpace(in.Kind)
	in.Reference = strings.TrimSpace(in.Reference)
	in.Note = strings.TrimSpace(in.Note)
	v := customers.ValidationError{}
	if in.ArticleID == uuid.Nil {
		v["articleId"] = "Bitte wähle einen Artikel aus."
	}
	if in.WarehouseID == uuid.Nil {
		v["warehouseId"] = "Bitte wähle ein Lager aus."
	}
	switch in.Kind {
	case "in", "out":
		if in.QuantityMilli <= 0 {
			v["quantityMilli"] = "Die Menge muss größer als 0 sein."
		}
		in.TargetWarehouseID = nil
	case "transfer":
		if in.QuantityMilli <= 0 {
			v["quantityMilli"] = "Die Menge muss größer als 0 sein."
		}
		if in.TargetWarehouseID == nil || *in.TargetWarehouseID == uuid.Nil {
			v["targetWarehouseId"] = "Bitte wähle ein Ziellager aus."
		} else if *in.TargetWarehouseID == in.WarehouseID {
			v["targetWarehouseId"] = "Quell- und Ziellager müssen unterschiedlich sein."
		}
	case "adjustment":
		if in.QuantityMilli == 0 {
			v["quantityMilli"] = "Die Korrekturmenge darf nicht 0 sein."
		}
		in.TargetWarehouseID = nil
	default:
		v["kind"] = "Erlaubt sind Wareneingang (in), Warenausgang (out), Umlagerung (transfer) oder Korrektur (adjustment)."
	}
	if utf8.RuneCountInString(in.Reference) > 120 || strings.ContainsRune(in.Reference, 0) {
		v["reference"] = "Die Referenz darf höchstens 120 Zeichen lang sein."
	}
	if utf8.RuneCountInString(in.Note) > 500 || strings.ContainsRune(in.Note, 0) {
		v["note"] = "Die Notiz darf höchstens 500 Zeichen lang sein."
	}
	if len(v) > 0 {
		return InventoryMovement{}, v
	}

	// Artikel und Lager im Mandanten prüfen.
	var articleOK bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM articles WHERE tenant_id = $1 AND id = $2 AND archived_at IS NULL)`, a.TenantID, in.ArticleID).Scan(&articleOK); err != nil {
		return InventoryMovement{}, err
	}
	if !articleOK {
		return InventoryMovement{}, customers.ValidationError{"articleId": "Der ausgewählte Artikel wurde nicht gefunden oder ist archiviert."}
	}
	w, err := getWarehouse(ctx, tx, a, in.WarehouseID)
	if err != nil {
		if errors.Is(err, customers.ErrNotFound) {
			return InventoryMovement{}, customers.ValidationError{"warehouseId": "Das ausgewählte Lager wurde nicht gefunden."}
		}
		return InventoryMovement{}, err
	}
	if w.ArchivedAt != nil {
		return InventoryMovement{}, ErrWarehouseArchived
	}
	if in.TargetWarehouseID != nil {
		tw, err := getWarehouse(ctx, tx, a, *in.TargetWarehouseID)
		if err != nil {
			if errors.Is(err, customers.ErrNotFound) {
				return InventoryMovement{}, customers.ValidationError{"targetWarehouseId": "Das Ziellager wurde nicht gefunden."}
			}
			return InventoryMovement{}, err
		}
		if tw.ArchivedAt != nil {
			return InventoryMovement{}, ErrWarehouseArchived
		}
	}

	switch in.Kind {
	case "in":
		if err := adjustWarehouseStock(ctx, tx, a.TenantID, in.ArticleID, in.WarehouseID, in.QuantityMilli); err != nil {
			return InventoryMovement{}, err
		}
	case "out":
		if err := adjustWarehouseStock(ctx, tx, a.TenantID, in.ArticleID, in.WarehouseID, -in.QuantityMilli); err != nil {
			return InventoryMovement{}, err
		}
	case "transfer":
		if err := adjustWarehouseStock(ctx, tx, a.TenantID, in.ArticleID, in.WarehouseID, -in.QuantityMilli); err != nil {
			return InventoryMovement{}, err
		}
		if err := adjustWarehouseStock(ctx, tx, a.TenantID, in.ArticleID, *in.TargetWarehouseID, in.QuantityMilli); err != nil {
			return InventoryMovement{}, err
		}
	case "adjustment":
		if err := adjustWarehouseStock(ctx, tx, a.TenantID, in.ArticleID, in.WarehouseID, in.QuantityMilli); err != nil {
			return InventoryMovement{}, err
		}
	}

	var id uuid.UUID
	if err := tx.QueryRow(ctx, `
INSERT INTO inventory_movements (tenant_id, article_id, warehouse_id, target_warehouse_id, kind, quantity_milli, reference, note, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		a.TenantID, in.ArticleID, in.WarehouseID, in.TargetWarehouseID, in.Kind, in.QuantityMilli, in.Reference, in.Note, a.UserID).Scan(&id); err != nil {
		return InventoryMovement{}, err
	}
	if err := database.Audit(ctx, tx, a, "inventory.movement_created", "inventory_movement", id); err != nil {
		return InventoryMovement{}, err
	}
	return getMovement(ctx, tx, a, id)
}
