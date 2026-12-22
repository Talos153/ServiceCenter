package repository

import (
	"context"
	"database/sql"
	"strings"

	"service-center/internal/models"
)

type AuditRepo struct {
	db *sql.DB
}

func NewAuditRepo(db *sql.DB) *AuditRepo {
	return &AuditRepo{db: db}
}

func (r *AuditRepo) Log(ctx context.Context, userID *int64, username, action, entity string, entityID *int64, details string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO audit_log (user_id, username, action, entity, entity_id, details)
		 VALUES (?,?,?,?,?,?)`,
		nullableInt(userID), username, action, entity, nullableInt(entityID), details)
	return err
}

func (r *AuditRepo) ListFiltered(ctx context.Context, limit int, search, action, entity string) ([]models.AuditEntry, error) {
	q := `SELECT id, user_id, COALESCE(username,''), action, entity, entity_id, COALESCE(details,''), created_at 
		  FROM audit_log`
	var conds []string
	var args []any
	
	if action != "" {
		conds = append(conds, "action = ?")
		args = append(args, action)
	}
	if entity != "" {
		conds = append(conds, "entity = ?")
		args = append(args, entity)
	}
	if search != "" {
		searchLower := "%" + strings.ToLower(search) + "%"
		conds = append(conds, "(LOWER(username) LIKE ? OR LOWER(details) LIKE ?)")
		args = append(args, searchLower, searchLower)
	}
	
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	
	q += " ORDER BY id DESC LIMIT ?"
	args = append(args, limit)
	
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	var list []models.AuditEntry
	for rows.Next() {
		var e models.AuditEntry
		var uid, eid sql.NullInt64
		if err := rows.Scan(&e.ID, &uid, &e.Username, &e.Action, &e.Entity, &eid, &e.Details, &e.CreatedAt); err != nil {
			return nil, err
		}
		if uid.Valid {
			v := uid.Int64
			e.UserID = &v
		}
		if eid.Valid {
			v := eid.Int64
			e.EntityID = &v
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (r *AuditRepo) List(ctx context.Context, limit int) ([]models.AuditEntry, error) {
	return r.ListFiltered(ctx, limit, "", "", "")
}