package models

type OrderPart struct {
	ID        int64
	OrderID   int64
	PartID    int64
	PartName  string
	Quantity  int
	Price     float64
	CreatedAt string
}