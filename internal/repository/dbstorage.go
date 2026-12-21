package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"

	db "github.com/lebendig13/gophermart-diploma/internal/config/db"
	"github.com/lebendig13/gophermart-diploma/internal/model"
)

// код ошибки PostgreSQL при нарушении ограничения уникальности
const pgUniqueViolation = "23505"

type DBStorage struct {
	sqldb *db.SQLDB
}

func NewDBStorage(dbDSN string) (*DBStorage, error) {
	sdb, err := db.InitDBConnection(dbDSN)
	if err != nil {
		return nil, err
	}
	return &DBStorage{sqldb: sdb}, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

func (dbs *DBStorage) CreateUser(ctx context.Context, login, passwordHash string) (int64, error) {
	tx, err := dbs.sqldb.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	err = tx.QueryRowContext(ctx,
		`INSERT INTO users (login, password_hash) VALUES ($1, $2) RETURNING id`,
		login, passwordHash,
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrLoginTaken
		}
		return 0, fmt.Errorf("insert user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO balances (user_id) VALUES ($1)`, id); err != nil {
		return 0, fmt.Errorf("insert balance: %w", err)
	}
	return id, tx.Commit()
}

func (dbs *DBStorage) GetUserByLogin(ctx context.Context, login string) (model.User, error) {
	var u model.User
	err := dbs.sqldb.QueryRowContext(ctx,
		`SELECT id, login, password_hash FROM users WHERE login = $1`, login,
	).Scan(&u.UserID, &u.Login, &u.PasswordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	return u, err
}

func (dbs *DBStorage) AddOrder(ctx context.Context, userID int64, number string) error {
	res, err := dbs.sqldb.ExecContext(ctx,
		`INSERT INTO orders (user_id, order_number) VALUES ($1, $2)
		 ON CONFLICT (order_number) DO NOTHING`,
		userID, number,
	)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}

	var ownerID int64
	if err := dbs.sqldb.QueryRowContext(ctx,
		`SELECT user_id FROM orders WHERE order_number = $1`, number,
	).Scan(&ownerID); err != nil {
		return fmt.Errorf("select order owner: %w", err)
	}
	if ownerID == userID {
		return ErrOrderExistsSameUser
	}
	return ErrOrderExistsOtherUser
}

func (dbs *DBStorage) GetOrders(ctx context.Context, userID int64) ([]model.Order, error) {
	rows, err := dbs.sqldb.QueryContext(ctx,
		`SELECT id, user_id, order_number, status, accrual, upload_time
		 FROM orders WHERE user_id = $1 ORDER BY upload_time DESC`, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []model.Order
	for rows.Next() {
		var (
			o       model.Order
			accrual sql.NullFloat64
		)
		if err := rows.Scan(&o.OrderID, &o.UserID, &o.OrderNumber, &o.Status, &accrual, &o.UploadTime); err != nil {
			return nil, err
		}
		if accrual.Valid {
			v := accrual.Float64
			o.Accrual = &v
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (dbs *DBStorage) GetBalance(ctx context.Context, userID int64) (model.Balance, error) {
	var b model.Balance
	err := dbs.sqldb.QueryRowContext(ctx,
		`SELECT current, withdrawn FROM balances WHERE user_id = $1`, userID,
	).Scan(&b.Current, &b.Withdrawn)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Balance{}, ErrNotFound
	}
	return b, err
}

func (dbs *DBStorage) Withdraw(ctx context.Context, userID int64, order string, sum float64) error {
	tx, err := dbs.sqldb.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE balances SET current = current - $2, withdrawn = withdrawn + $2
		 WHERE user_id = $1 AND current >= $2`,
		userID, sum,
	)
	if err != nil {
		return fmt.Errorf("update balance: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInsufficientFunds
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO withdrawals (user_id, order_number, sum) VALUES ($1, $2, $3)`,
		userID, order, sum,
	); err != nil {
		if isUniqueViolation(err) {
			return ErrWithdrawalExists
		}
		return fmt.Errorf("insert withdrawal: %w", err)
	}
	return tx.Commit()
}

func (dbs *DBStorage) GetWithdrawals(ctx context.Context, userID int64) ([]model.Withdrawal, error) {
	rows, err := dbs.sqldb.QueryContext(ctx,
		`SELECT order_number, sum, processed_at
		 FROM withdrawals WHERE user_id = $1 ORDER BY processed_at DESC`, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Withdrawal
	for rows.Next() {
		var w model.Withdrawal
		if err := rows.Scan(&w.OrderNumber, &w.Sum, &w.ProcessTime); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, rows.Err()
}

func (dbs *DBStorage) GetPendingOrders(ctx context.Context, afterID int64, limit int) ([]PendingOrder, error) {
	rows, err := dbs.sqldb.QueryContext(ctx,
		`SELECT id, order_number FROM orders
		 WHERE status IN ('NEW', 'PROCESSING') AND id > $1
		 ORDER BY id LIMIT $2`, afterID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []PendingOrder
	for rows.Next() {
		var o PendingOrder
		if err := rows.Scan(&o.ID, &o.Number); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (dbs *DBStorage) UpdateOrderAccrual(ctx context.Context, number string, status model.OrderStatus, accrual *float64) error {
	tx, err := dbs.sqldb.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var userID int64
	err = tx.QueryRowContext(ctx,
		`UPDATE orders SET status = $2, accrual = $3
		 WHERE order_number = $1 AND status NOT IN ('INVALID', 'PROCESSED')
		 RETURNING user_id`,
		number, string(status), accrual,
	).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // заказ не найден или уже в окончательном статусе
	}
	if err != nil {
		return fmt.Errorf("update order: %w", err)
	}

	if status == model.StatusProcessed && accrual != nil && *accrual > 0 {
		if _, err := tx.ExecContext(ctx,
			`UPDATE balances SET current = current + $2 WHERE user_id = $1`,
			userID, *accrual,
		); err != nil {
			return fmt.Errorf("update balance: %w", err)
		}
	}
	return tx.Commit()
}

func (dbs *DBStorage) Close(_ context.Context) error {
	if dbs.sqldb != nil {
		return dbs.sqldb.Close()
	}
	return nil
}

func (dbs *DBStorage) CheckDBConnection() error {
	return dbs.sqldb.CheckDBConnection()
}
