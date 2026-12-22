package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"service-center/internal/models"
)

type ClientRepo struct {
	db *sql.DB
}

func NewClientRepo(db *sql.DB) *ClientRepo {
	return &ClientRepo{db: db}
}

func (r *ClientRepo) Create(ctx context.Context, c *models.Client) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO clients (full_name, phone, email, address, comment) VALUES (?,?,?,?,?)`,
		c.FullName, c.Phone, c.Email, c.Address, c.Comment)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	c.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM clients WHERE id=?`, id).Scan(&c.CreatedAt)
	return nil
}

func (r *ClientRepo) GetByID(ctx context.Context, id int64) (*models.Client, error) {
	c := &models.Client{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, full_name, phone, COALESCE(email,''), COALESCE(address,''), COALESCE(comment,''), created_at
		FROM clients WHERE id=?`, id,
	).Scan(&c.ID, &c.FullName, &c.Phone, &c.Email, &c.Address, &c.Comment, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (r *ClientRepo) List(ctx context.Context) ([]models.Client, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, full_name, phone, COALESCE(email,''), COALESCE(address,''), COALESCE(comment,''), created_at
		FROM clients ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []models.Client
	for rows.Next() {
		var c models.Client
		if err := rows.Scan(&c.ID, &c.FullName, &c.Phone, &c.Email, &c.Address, &c.Comment, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (r *ClientRepo) Update(ctx context.Context, c *models.Client) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE clients SET full_name=?, phone=?, email=?, address=?, comment=? WHERE id=?`,
		c.FullName, c.Phone, c.Email, c.Address, c.Comment, c.ID)
	return err
}

func (r *ClientRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM clients WHERE id=?`, id)
	return err
}

func (r *ClientRepo) ListFiltered(ctx context.Context, search, sortBy, sortDir string) ([]models.Client, error) {
	q := `SELECT id, full_name, phone, COALESCE(email,''), COALESCE(address,''), COALESCE(comment,''), created_at 
		  FROM clients`
	
	var args []any
	
	if search != "" {
		q += " WHERE LOWER(full_name) LIKE ?"
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	
	allowedSort := map[string]string{
		"id":   "id",
		"name": "full_name",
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
	
	var list []models.Client
	for rows.Next() {
		var c models.Client
		if err := rows.Scan(&c.ID, &c.FullName, &c.Phone, &c.Email, &c.Address, &c.Comment, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}