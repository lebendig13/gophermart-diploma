package gmservice

import (
	"context"

	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

// Ручной мок repository.Storage. Незаданные функции возвращают нулевые значения.
type mockStorage struct {
	createUserFn     func(ctx context.Context, login, hash string) (int64, error)
	getUserByLoginFn func(ctx context.Context, login string) (model.User, error)
	addOrderFn       func(ctx context.Context, userID int64, number string) error
	getOrdersFn      func(ctx context.Context, userID int64) ([]model.Order, error)
	getBalanceFn     func(ctx context.Context, userID int64) (model.Balance, error)
	withdrawFn       func(ctx context.Context, userID int64, order string, sum float64) error
	getWithdrawalsFn func(ctx context.Context, userID int64) ([]model.Withdrawal, error)
}

func (m *mockStorage) CreateUser(ctx context.Context, login, hash string) (int64, error) {
	if m.createUserFn == nil {
		return 1, nil
	}
	return m.createUserFn(ctx, login, hash)
}

func (m *mockStorage) GetUserByLogin(ctx context.Context, login string) (model.User, error) {
	if m.getUserByLoginFn == nil {
		return model.User{}, nil
	}
	return m.getUserByLoginFn(ctx, login)
}

func (m *mockStorage) AddOrder(ctx context.Context, userID int64, number string) error {
	if m.addOrderFn == nil {
		return nil
	}
	return m.addOrderFn(ctx, userID, number)
}

func (m *mockStorage) GetOrders(ctx context.Context, userID int64) ([]model.Order, error) {
	if m.getOrdersFn == nil {
		return nil, nil
	}
	return m.getOrdersFn(ctx, userID)
}

func (m *mockStorage) GetBalance(ctx context.Context, userID int64) (model.Balance, error) {
	if m.getBalanceFn == nil {
		return model.Balance{}, nil
	}
	return m.getBalanceFn(ctx, userID)
}

func (m *mockStorage) Withdraw(ctx context.Context, userID int64, order string, sum float64) error {
	if m.withdrawFn == nil {
		return nil
	}
	return m.withdrawFn(ctx, userID, order, sum)
}

func (m *mockStorage) GetWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	if m.getWithdrawalsFn == nil {
		return nil, nil
	}
	return m.getWithdrawalsFn(ctx, userID)
}

func (m *mockStorage) GetPendingOrders(context.Context, int64, int) ([]repository.PendingOrder, error) {
	return nil, nil
}

func (m *mockStorage) UpdateOrderAccrual(context.Context, string, model.OrderStatus, *float64) error {
	return nil
}

func (m *mockStorage) Close(context.Context) error { return nil }

func (m *mockStorage) CheckDBConnection() error { return nil }
