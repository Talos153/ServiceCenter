package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"service-center/internal/models"
)

type OrderRepo struct {
	db *sql.DB
}

func NewOrderRepo(db *sql.DB) *OrderRepo {
	return &OrderRepo{db: db}
}

func (r *OrderRepo) Create(ctx context.Context, o *models.Order) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO orders (client_id, device_id, assignee_id, accepted_by, service_id, service_name, replace_part,
		description, status, price, total_price, cancel_reason)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.ClientID, o.DeviceID, nullableInt(o.AssigneeID), nullableInt(o.AcceptedBy), nullableInt(o.ServiceID),
		o.ServiceName, o.ReplacePart, o.Description, o.Status, o.Price, o.TotalPrice, o.CancelReason)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	o.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at, updated_at FROM orders WHERE id=?`, id).
		Scan(&o.CreatedAt, &o.UpdatedAt)
	return nil
}

func (r *OrderRepo) GetByID(ctx context.Context, id int64) (*models.Order, error) {
	o := &models.Order{}
	var assignee, acceptedBy, serviceID sql.NullInt64
	err := r.db.QueryRowContext(ctx,
		`SELECT id, client_id, device_id, assignee_id, accepted_by, service_id, COALESCE(service_name,''),
		COALESCE(replace_part,''), description, status, price, total_price,
		COALESCE(cancel_reason,''), created_at, updated_at
		FROM orders WHERE id=?`, id,
	).Scan(&o.ID, &o.ClientID, &o.DeviceID, &assignee, &acceptedBy, &serviceID, &o.ServiceName,
		&o.ReplacePart, &o.Description, &o.Status, &o.Price, &o.TotalPrice,
		&o.CancelReason, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if assignee.Valid {
		v := assignee.Int64
		o.AssigneeID = &v
	}
	if acceptedBy.Valid {
		v := acceptedBy.Int64
		o.AcceptedBy = &v
	}
	if serviceID.Valid {
		v := serviceID.Int64
		o.ServiceID = &v
	}
	return o, err
}

func (r *OrderRepo) Update(ctx context.Context, o *models.Order) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE orders SET assignee_id=?, accepted_by=?, service_id=?, service_name=?, replace_part=?,
		description=?, status=?, price=?, total_price=?, cancel_reason=?, updated_at=datetime('now')
		WHERE id=?`,
		nullableInt(o.AssigneeID), nullableInt(o.AcceptedBy), nullableInt(o.ServiceID),
		o.ServiceName, o.ReplacePart, o.Description, o.Status, o.Price, o.TotalPrice,
		o.CancelReason, o.ID)
	return err
}

func (r *OrderRepo) UpdateTotals(ctx context.Context, id int64, total float64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE orders SET total_price=?, price=?, updated_at=datetime('now') WHERE id=?`,
		total, total, id)
	return err
}

func (r *OrderRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM orders WHERE id=?`, id)
	return err
}

type OrderListItem struct {
	models.Order
	ClientName   string
	ClientPhone  string
	DeviceLabel  string
	AssigneeName string
	AcceptedName string
}

func scanOrderList(rows *sql.Rows) ([]OrderListItem, error) {
	var list []OrderListItem
	for rows.Next() {
		var it OrderListItem
		var assignee, acceptedBy, serviceID sql.NullInt64
		if err := rows.Scan(
			&it.ID, &it.ClientID, &it.DeviceID, &assignee, &acceptedBy, &serviceID,
			&it.ServiceName, &it.ReplacePart,
			&it.Description, &it.Status, &it.Price, &it.TotalPrice,
			&it.CancelReason,
			&it.CreatedAt, &it.UpdatedAt,
			&it.ClientName, &it.ClientPhone, &it.DeviceLabel, &it.AssigneeName, &it.AcceptedName,
		); err != nil {
			return nil, err
		}
		if assignee.Valid {
			v := assignee.Int64
			it.AssigneeID = &v
		}
		if acceptedBy.Valid {
			v := acceptedBy.Int64
			it.AcceptedBy = &v
		}
		if serviceID.Valid {
			v := serviceID.Int64
			it.ServiceID = &v
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

const orderListSelect = `SELECT o.id, o.client_id, o.device_id, o.assignee_id, o.accepted_by, o.service_id,
COALESCE(o.service_name,''), COALESCE(o.replace_part,''),
o.description, o.status, o.price, o.total_price, COALESCE(o.cancel_reason,''),
o.created_at, o.updated_at,
c.full_name, c.phone,
d.kind || ' ' || COALESCE(d.brand,'') || ' ' || COALESCE(d.model,''),
COALESCE(u.full_name, ''),
COALESCE(a.full_name, '')
FROM orders o
JOIN clients c ON c.id = o.client_id
JOIN devices d ON d.id = o.device_id
LEFT JOIN users u ON u.id = o.assignee_id
LEFT JOIN users a ON a.id = o.accepted_by`

func (r *OrderRepo) List(ctx context.Context, status string, restrictAssigneeID *int64, onlyUnassignedOrMine bool, currentUserID int64, sortBy, sortDir string) ([]OrderListItem, error) {
	var conds []string
	var args []any
	if status != "" {
		conds = append(conds, "o.status=?")
		args = append(args, status)
	}
	if restrictAssigneeID != nil {
		conds = append(conds, "o.assignee_id=?")
		args = append(args, *restrictAssigneeID)
	}
	if onlyUnassignedOrMine {
		conds = append(conds, "(o.assignee_id IS NULL OR o.assignee_id=?)")
		args = append(args, currentUserID)
	}
	q := orderListSelect
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	allowed := map[string]string{
		"id":     "o.id",
		"client": "c.full_name",
		"sum":    "o.total_price",
		"device": "d.kind",
	}
	col, ok := allowed[sortBy]
	if !ok {
		col = "o.id"
	}
	dir := "DESC"
	if strings.EqualFold(sortDir, "asc") {
		dir = "ASC"
	}
	q += " ORDER BY " + col + " " + dir
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListPaginated(ctx context.Context, status string, restrictAssigneeID *int64, 
	onlyUnassignedOrMine bool, currentUserID int64, sortBy, sortDir string, page, perPage int) ([]OrderListItem, int, error) {
	
	var conds []string
	var args []any
	
	if status != "" {
		conds = append(conds, "o.status=?")
		args = append(args, status)
	}
	if restrictAssigneeID != nil {
		conds = append(conds, "o.assignee_id=?")
		args = append(args, *restrictAssigneeID)
	}
	if onlyUnassignedOrMine {
		conds = append(conds, "(o.assignee_id IS NULL OR o.assignee_id=?)")
		args = append(args, currentUserID)
	}
	
	q := orderListSelect
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	
	allowed := map[string]string{
		"id":     "o.id",
		"client": "c.full_name",
		"sum":    "o.total_price",
		"device": "d.kind",
	}
	col, ok := allowed[sortBy]
	if !ok {
		col = "o.id"
	}
	
	dir := "DESC"
	if strings.EqualFold(sortDir, "asc") {
		dir = "ASC"
	}
	
	q += " ORDER BY " + col + " " + dir
	
	countQ := "SELECT COUNT(*) FROM (" + q + ") as sub"
	var total int
	if err := r.db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	
	offset := (page - 1) * perPage
	q += " LIMIT ? OFFSET ?"
	args = append(args, perPage, offset)
	
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	
	items, err := scanOrderList(rows)
	return items, total, err
}

func (r *OrderRepo) ListByClientID(ctx context.Context, clientID int64) ([]OrderListItem, error) {
	q := orderListSelect + " WHERE o.client_id=? ORDER BY o.id DESC"
	rows, err := r.db.QueryContext(ctx, q, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListActive(ctx context.Context) ([]OrderListItem, error) {
	q := orderListSelect + " WHERE o.status IN ('new','in_progress') ORDER BY CASE WHEN o.status='new' THEN 0 ELSE 1 END, o.id DESC"
	rows, err := r.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListActiveByAssignee(ctx context.Context, userID int64) ([]OrderListItem, error) {
	q := orderListSelect + " WHERE o.assignee_id=? AND o.status IN ('new','in_progress') ORDER BY o.id DESC"
	rows, err := r.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListDoneByAssigneeFiltered(ctx context.Context, userID int64, search, sortBy, sortDir string) ([]OrderListItem, error) {
	q := orderListSelect + " WHERE o.assignee_id=? AND o.status IN ('done','canceled')"
	args := []any{userID}
	
	if search != "" {
		q += " AND LOWER(c.full_name) LIKE ?"
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	
	allowed := map[string]string{
		"id":       "o.id",
		"client":   "c.full_name",
		"assignee": "u.full_name",
		"sum":      "o.total_price",
	}
	col := allowed[sortBy]
	if col == "" {
		col = "o.id"
	}
	
	dir := "DESC"
	if strings.EqualFold(sortDir, "asc") {
		dir = "ASC"
	}
	
	q += " ORDER BY " + col + " " + dir
	
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListAllDoneFiltered(ctx context.Context, search, sortBy, sortDir string) ([]OrderListItem, error) {
	q := orderListSelect + " WHERE o.status IN ('done','canceled')"
	var args []any
	
	if search != "" {
		q += " AND LOWER(c.full_name) LIKE ?"
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	
	allowed := map[string]string{
		"id":       "o.id",
		"client":   "c.full_name",
		"assignee": "u.full_name",
		"sum":      "o.total_price",
	}
	col := allowed[sortBy]
	if col == "" {
		col = "o.id"
	}
	
	dir := "DESC"
	if strings.EqualFold(sortDir, "asc") {
		dir = "ASC"
	}
	
	q += " ORDER BY " + col + " " + dir
	
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanOrderList(rows)
}

func (r *OrderRepo) ListDoneByAssignee(ctx context.Context, userID int64) ([]OrderListItem, error) {
	return r.ListDoneByAssigneeFiltered(ctx, userID, "", "id", "desc")
}

func (r *OrderRepo) ListAllDone(ctx context.Context) ([]OrderListItem, error) {
	return r.ListAllDoneFiltered(ctx, "", "id", "desc")
}

type StatusCount struct {
	Status string
	Count  int
}

func (r *OrderRepo) CountByStatus(ctx context.Context, assigneeID *int64) ([]StatusCount, error) {
	var rows *sql.Rows
	var err error
	if assigneeID != nil {
		rows, err = r.db.QueryContext(ctx,
			`SELECT status, COUNT(*) FROM orders WHERE assignee_id=? GROUP BY status ORDER BY status`, *assigneeID)
	} else {
		rows, err = r.db.QueryContext(ctx,
			`SELECT status, COUNT(*) FROM orders GROUP BY status ORDER BY status`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatusCount
	for rows.Next() {
		var sc StatusCount
		if err := rows.Scan(&sc.Status, &sc.Count); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (r *OrderRepo) AddService(ctx context.Context, os *models.OrderService) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO order_services (order_id, service_id, price) VALUES (?,?,?)`,
		os.OrderID, os.ServiceID, os.Price)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	os.ID = id
	return nil
}

func (r *OrderRepo) RemoveService(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM order_services WHERE id=?`, id)
	return err
}

func (r *OrderRepo) ListOrderServices(ctx context.Context, orderID int64) ([]models.OrderService, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT os.id, os.order_id, os.service_id, s.name, os.price, os.created_at
		FROM order_services os
		JOIN services s ON s.id = os.service_id
		WHERE os.order_id=? ORDER BY os.id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.OrderService
	for rows.Next() {
		var os models.OrderService
		if err := rows.Scan(&os.ID, &os.OrderID, &os.ServiceID, &os.ServiceName, &os.Price, &os.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, os)
	}
	return list, rows.Err()
}

func nullableInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}