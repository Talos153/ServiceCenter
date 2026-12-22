package models

const (
	OrderNew        = "new"
	OrderInProgress = "in_progress"
	OrderDone       = "done"
	OrderCanceled   = "canceled"
)

type Order struct {
	ID           int64
	ClientID     int64
	DeviceID     int64
	AssigneeID   *int64
	AcceptedBy   *int64
	ServiceID    *int64
	ServiceName  string
	ReplacePart  string
	Description  string
	Status       string
	Price        float64
	TotalPrice   float64
	CancelReason string
	CreatedAt    string
	UpdatedAt    string
}

func StatusLabel(status string) string {
	switch status {
	case OrderNew:
		return "Принят"
	case OrderInProgress:
		return "В работе"
	case OrderDone:
		return "Готов"
	case OrderCanceled:
		return "Отменён"
	}
	return status
}