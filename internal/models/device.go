package models

type Device struct {
	ID        int64
	ClientID  int64
	Kind      string
	Brand     string
	Model     string
	Serial    string
	Notes     string
	CreatedAt string
}