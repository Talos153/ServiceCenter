package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"service-center/internal/models"
)

var ErrNotFound = errors.New("not found")

type UserRepo struct {
	db *sql.DB
}

func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) Create(ctx context.Context, u *models.User) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, password_hash, full_name, role, is_active)
		 VALUES (?,?,?,?,?)`,
		u.Username, u.PasswordHash, u.FullName, u.Role, boolToInt(u.IsActive))
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	u.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM users WHERE id=?`, id).Scan(&u.CreatedAt)
	return nil
}

func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*models.User, error) {
	u := &models.User{}
	var active int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, full_name, role, is_active, created_at
		 FROM users WHERE username=?`, username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &active, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	u.IsActive = active != 0
	return u, err
}

func (r *UserRepo) GetByID(ctx context.Context, id int64) (*models.User, error) {
	u := &models.User{}
	var active int
	err := r.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, full_name, role, is_active, created_at
		 FROM users WHERE id=?`, id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &active, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	u.IsActive = active != 0
	return u, err
}

func (r *UserRepo) List(ctx context.Context) ([]models.User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, username, password_hash, full_name, role, is_active, created_at
		 FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.User
	for rows.Next() {
		var u models.User
		var active int
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName,
			&u.Role, &active, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.IsActive = active != 0
		list = append(list, u)
	}
	return list, rows.Err()
}

func (r *UserRepo) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (r *UserRepo) Update(ctx context.Context, u *models.User) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET full_name=?, role=?, is_active=? WHERE id=?`,
		u.FullName, u.Role, boolToInt(u.IsActive), u.ID)
	return err
}

func (r *UserRepo) UpdatePassword(ctx context.Context, id int64, hash string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, hash, id)
	return err
}

func (r *UserRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id=?`, id)
	return err
}

func (r *UserRepo) ActiveCount(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role='admin' AND is_active=1`).Scan(&n)
	return n, err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (r *UserRepo) ListFiltered(ctx context.Context, search, sortBy, sortDir string) ([]models.User, error) {
	q := `SELECT id, username, password_hash, full_name, role, is_active, created_at FROM users`
	var args []any
	
	if search != "" {
		searchLower := "%" + strings.ToLower(search) + "%"
		q += " WHERE (LOWER(full_name) LIKE ? OR LOWER(username) LIKE ?)"
		args = append(args, searchLower, searchLower)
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
	
	var list []models.User
	for rows.Next() {
		var u models.User
		var active int
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.FullName, &u.Role, &active, &u.CreatedAt); err != nil {
			return nil, err
		}
		u.IsActive = active != 0
		list = append(list, u)
	}
	return list, rows.Err()
}