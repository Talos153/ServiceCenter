package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

type Session struct {
	ID        string
	UserID    int64
	Username  string
	Role      string
	FullName  string
	ExpiresAt time.Time
}

type SessionStore struct {
	db  *sql.DB
	ttl time.Duration
}

func NewSessionStore(db *sql.DB, ttl time.Duration) *SessionStore {
	s := &SessionStore{db: db, ttl: ttl}
	go s.cleanupLoop()
	return s
}

func (s *SessionStore) Create(userID int64, username, role, fullName string) (string, error) {
	id, err := randomID()
	if err != nil {
		return "", err
	}
	exp := time.Now().Add(s.ttl).UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(context.Background(),
		`INSERT INTO sessions (id, user_id, username, role, full_name, expires_at)
		 VALUES (?,?,?,?,?,?)`,
		id, userID, username, role, fullName, exp)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *SessionStore) Get(id string) (Session, bool) {
	var sess Session
	var expStr string
	err := s.db.QueryRowContext(context.Background(),
		`SELECT id, user_id, username, role, full_name, expires_at FROM sessions WHERE id=?`, id,
	).Scan(&sess.ID, &sess.UserID, &sess.Username, &sess.Role, &sess.FullName, &expStr)
	if err != nil {
		return Session{}, false
	}
	exp, err := time.Parse(time.RFC3339, expStr)
	if err != nil || time.Now().After(exp) {
		s.Delete(id)
		return Session{}, false
	}
	sess.ExpiresAt = exp
	return sess, true
}

func (s *SessionStore) Delete(id string) {
	_, _ = s.db.ExecContext(context.Background(), `DELETE FROM sessions WHERE id=?`, id)
}

func (s *SessionStore) cleanupLoop() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now().UTC().Format(time.RFC3339)
		_, _ = s.db.ExecContext(context.Background(), `DELETE FROM sessions WHERE expires_at < ?`, now)
	}
}

func randomID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

var ErrNotFound = errors.New("session not found")