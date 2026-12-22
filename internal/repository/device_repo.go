package repository

import (
	"context"
	"database/sql"
	"errors"

	"service-center/internal/models"
)

type DeviceRepo struct {
	db *sql.DB
}

func NewDeviceRepo(db *sql.DB) *DeviceRepo {
	return &DeviceRepo{db: db}
}

func (r *DeviceRepo) Create(ctx context.Context, d *models.Device) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO devices (client_id, kind, brand, model, serial, notes) VALUES (?,?,?,?,?,?)`,
		d.ClientID, d.Kind, d.Brand, d.Model, d.Serial, d.Notes)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	d.ID = id
	_ = r.db.QueryRowContext(ctx, `SELECT created_at FROM devices WHERE id=?`, id).Scan(&d.CreatedAt)
	return nil
}

func (r *DeviceRepo) GetByID(ctx context.Context, id int64) (*models.Device, error) {
	d := &models.Device{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, client_id, kind, COALESCE(brand,''), COALESCE(model,''),
		        COALESCE(serial,''), COALESCE(notes,''), created_at
		 FROM devices WHERE id=?`, id,
	).Scan(&d.ID, &d.ClientID, &d.Kind, &d.Brand, &d.Model, &d.Serial, &d.Notes, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

func (r *DeviceRepo) ListByClient(ctx context.Context, clientID int64) ([]models.Device, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, client_id, kind, COALESCE(brand,''), COALESCE(model,''),
		        COALESCE(serial,''), COALESCE(notes,''), created_at
		 FROM devices WHERE client_id=? ORDER BY id DESC`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Device
	for rows.Next() {
		var d models.Device
		if err := rows.Scan(&d.ID, &d.ClientID, &d.Kind, &d.Brand, &d.Model,
			&d.Serial, &d.Notes, &d.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func (r *DeviceRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM devices WHERE id=?`, id)
	return err
}

func (r *DeviceRepo) Update(ctx context.Context, d *models.Device) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE devices SET kind=?, brand=?, model=?, serial=?, notes=? WHERE id=?`,
		d.Kind, d.Brand, d.Model, d.Serial, d.Notes, d.ID)
	return err
}