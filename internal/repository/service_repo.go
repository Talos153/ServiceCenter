package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"service-center/internal/models"
)

type ServiceRepo struct {
	db *sql.DB
}

func NewServiceRepo(db *sql.DB) *ServiceRepo {
	return &ServiceRepo{db: db}
}

func (r *ServiceRepo) Create(ctx context.Context, s *models.Service) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO services (name, description, price) VALUES (?,?,?)`,
		s.Name, s.Description, s.Price)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	s.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM services WHERE id=?`, id).Scan(&s.CreatedAt)
	return nil
}

func (r *ServiceRepo) GetByID(ctx context.Context, id int64) (*models.Service, error) {
	s := &models.Service{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(description,''), price, created_at FROM services WHERE id=?`, id,
	).Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *ServiceRepo) List(ctx context.Context, search, sortBy, sortDir string) ([]models.Service, error) {
	q := `SELECT id, name, COALESCE(description,''), price, created_at FROM services`
	var args []any
	
	if search != "" {
		q += " WHERE LOWER(name) LIKE ?"
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	
	allowedSort := map[string]string{
		"id":    "id",
		"name":  "name",
		"price": "price",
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
	
	var list []models.Service
	for rows.Next() {
		var s models.Service
		if err := rows.Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *ServiceRepo) Update(ctx context.Context, s *models.Service) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE services SET name=?, description=?, price=? WHERE id=?`,
		s.Name, s.Description, s.Price, s.ID)
	return err
}

func (r *ServiceRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM services WHERE id=?`, id)
	return err
}

func (r *ServiceRepo) FindByName(ctx context.Context, name string) (*models.Service, error) {
	s := &models.Service{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, COALESCE(description,''), price, created_at FROM services
		 WHERE LOWER(name)=LOWER(?) LIMIT 1`, name,
	).Scan(&s.ID, &s.Name, &s.Description, &s.Price, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *ServiceRepo) ListAll(ctx context.Context) ([]models.Service, error) {
	return r.List(ctx, "", "name", "asc")
}

func (r *ServiceRepo) ExistsByName(ctx context.Context, name string, excludeID int64) (bool, error) {
	q := `SELECT COUNT(*) FROM services WHERE LOWER(name)=LOWER(?)`
	args := []any{name}
	if excludeID > 0 {
		q += " AND id<>?"
		args = append(args, excludeID)
	}
	var n int
	err := r.db.QueryRowContext(ctx, q, args...).Scan(&n)
	return n > 0, err
}