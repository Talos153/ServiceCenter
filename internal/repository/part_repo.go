package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"service-center/internal/models"
)

type PartRepo struct {
	db *sql.DB
}

func NewPartRepo(db *sql.DB) *PartRepo {
	return &PartRepo{db: db}
}

func (r *PartRepo) Create(ctx context.Context, p *models.Part) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO parts (name, sku, category, quantity, price) VALUES (?,?,?,?,?)`,
		p.Name, p.SKU, p.Category, p.Quantity, p.Price)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	p.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM parts WHERE id=?`, id).Scan(&p.CreatedAt)
	return nil
}

func (r *PartRepo) GetByID(ctx context.Context, id int64) (*models.Part, error) {
	p := &models.Part{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(sku,''), COALESCE(category,''), quantity, price, created_at FROM parts WHERE id=?`, id,
	).Scan(&p.ID, &p.Name, &p.SKU, &p.Category, &p.Quantity, &p.Price, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *PartRepo) ExistsByNameOrSKU(ctx context.Context, name, sku string, excludeID int64) (bool, error) {
	q := `SELECT COUNT(*) FROM parts WHERE (LOWER(name)=LOWER(?) OR (sku<>'' AND LOWER(sku)=LOWER(?)))`
	args := []any{name, sku}
	if excludeID > 0 {
		q += " AND id<>?"
		args = append(args, excludeID)
	}
	var n int
	err := r.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n > 0, err
}

func (r *PartRepo) List(ctx context.Context, search, category, sortBy, sortDir string) ([]models.Part, error) {
	q := `SELECT id, name, COALESCE(sku,''), COALESCE(category,''), quantity, price, created_at FROM parts`
	var args []any
	var conditions []string
	
	if category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, category)
	}
	
	if search != "" {
		searchLower := "%" + strings.ToLower(search) + "%"
		conditions = append(conditions, "(LOWER(name) LIKE ? OR LOWER(sku) LIKE ?)")
		args = append(args, searchLower, searchLower)
	}
	
	if len(conditions) > 0 {
		q += " WHERE " + strings.Join(conditions, " AND ")
	}
	
	allowedSort := map[string]string{
		"id":       "id",
		"name":     "name",
		"quantity": "quantity",
		"price":    "price",
	}
	col := allowedSort[sortBy]
	if col == "" {
		col = "id"
	}
	
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") {
		dir = "DESC"
	}
	
	q += " ORDER BY " + col + " " + dir
	
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var list []models.Part
	for rows.Next() {
		var p models.Part
		if err := rows.Scan(&p.ID, &p.Name, &p.SKU, &p.Category, &p.Quantity, &p.Price, &p.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (r *PartRepo) Update(ctx context.Context, p *models.Part) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE parts SET name=?, sku=?, category=?, quantity=?, price=? WHERE id=?`,
		p.Name, p.SKU, p.Category, p.Quantity, p.Price, p.ID)
	return err
}

func (r *PartRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM parts WHERE id=?`, id)
	return err
}

func (r *PartRepo) AddQuantity(ctx context.Context, id int64, delta int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE parts SET quantity = quantity + ? WHERE id=?`, delta, id)
	return err
}

func (r *PartRepo) DecreaseQuantity(ctx context.Context, id int64, delta int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE parts SET quantity = quantity - ? WHERE id=?`, delta, id)
	return err
}

func (r *PartRepo) AddToOrder(ctx context.Context, op *models.OrderPart) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO order_parts (order_id, part_id, quantity, price) VALUES (?,?,?,?)`,
		op.OrderID, op.PartID, op.Quantity, op.Price)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	op.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM order_parts WHERE id=?`, id).Scan(&op.CreatedAt)
	return nil
}

func (r *PartRepo) RemoveFromOrder(ctx context.Context, orderPartID int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM order_parts WHERE id=?`, orderPartID)
	return err
}

func (r *PartRepo) ListOrderParts(ctx context.Context, orderID int64) ([]models.OrderPart, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT op.id, op.order_id, op.part_id, p.name, op.quantity, op.price, op.created_at
		 FROM order_parts op
		 JOIN parts p ON p.id = op.part_id
		 WHERE op.order_id = ?
		 ORDER BY op.id ASC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.OrderPart
	for rows.Next() {
		var op models.OrderPart
		if err := rows.Scan(&op.ID, &op.OrderID, &op.PartID, &op.PartName, &op.Quantity, &op.Price, &op.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, op)
	}
	return list, rows.Err()
}

func (r *PartRepo) ListAll(ctx context.Context) ([]models.Part, error) {
	return r.List(ctx, "", "", "name", "asc")
}