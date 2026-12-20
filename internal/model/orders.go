package model

import "time"

type OrderStatus string

const (
	// заказ загружен, но ещё не попал в обработку
	StatusNew OrderStatus = "NEW"
	// вознаграждение за заказ рассчитывается
	StatusProcessing OrderStatus = "PROCESSING"
	// система расчёта отказала в расчёте (окончательный статус)
	StatusInvalid OrderStatus = "INVALID"
	// расчёт успешно завершён (окончательный статус)
	StatusProcessed OrderStatus = "PROCESSED"
)

type Order struct {
	OrderID     int64       `json:"-"`
	UserID      int64       `json:"-"`
	OrderNumber string      `json:"number"`
	Status      OrderStatus `json:"status"`
	Accrual     *float64    `json:"accrual,omitempty"`
	UploadTime  time.Time   `json:"uploaded_at"`
}
