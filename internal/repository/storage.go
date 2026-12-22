// Package repository реализует хранение данных системы лояльности в PostgreSQL
package repository

import (
	"context"
	"errors"

	"github.com/lebendig13/gophermart-diploma/internal/config"
	"github.com/lebendig13/gophermart-diploma/internal/model"
)

type PendingOrder struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
}

type Storage interface {
	CreateUser(ctx context.Context, login, passwordHash string) (int64, error)
	GetUserByLogin(ctx context.Context, login string) (model.User, error)
	AddOrder(ctx context.Context, userID int64, number string) error
	GetOrders(ctx context.Context, userID int64) ([]model.Order, error)
	GetBalance(ctx context.Context, userID int64) (model.Balance, error)
	Withdraw(ctx context.Context, userID int64, order string, sum float64) error
	GetWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error)
	// GetPendingOrders возвращает заказы в статусах NEW и PROCESSING с id > afterID, упорядоченные по возрастанию id, не более limit штук
	GetPendingOrders(ctx context.Context, afterID int64, limit int) ([]PendingOrder, error)
	UpdateOrderAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *float64) error
	Close(ctx context.Context) error
	CheckDBConnection() error
}

func NewStorage(ctx context.Context, configP *config.ServerConfig) (Storage, error) {
	if configP.DatabaseURI == "" {
		return nil, errors.New("database URI is empty")
	}
	return NewDBStorage(configP.DatabaseURI)
}
