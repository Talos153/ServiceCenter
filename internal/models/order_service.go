package models

type OrderService struct {
	ID          int64
	OrderID     int64
	ServiceID   int64
	ServiceName string
	Price       float64
	CreatedAt   string
}