package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

type update struct {
	number  string
	status  model.OrderStatus
	accrual *float64
}

// mockStorage реализует repository.Storage;
// используются только GetPendingOrders и UpdateOrderAccrual
type mockStorage struct {
	mu         sync.Mutex
	pending    []repository.PendingOrder
	pendingErr error
	updates    []update
}

func (m *mockStorage) CreateUser(context.Context, string, string) (int64, error) { return 0, nil }
func (m *mockStorage) GetUserByLogin(context.Context, string) (model.User, error) {
	return model.User{}, nil
}
func (m *mockStorage) AddOrder(context.Context, int64, string) error { return nil }
func (m *mockStorage) GetOrders(context.Context, int64) ([]model.Order, error) {
	return nil, nil
}
func (m *mockStorage) GetBalance(context.Context, int64) (model.Balance, error) {
	return model.Balance{}, nil
}
func (m *mockStorage) Withdraw(context.Context, int64, string, float64) error { return nil }
func (m *mockStorage) GetWithdrawals(context.Context, int64) ([]model.Withdrawal, error) {
	return nil, nil
}
func (m *mockStorage) Close(context.Context) error { return nil }
func (m *mockStorage) CheckDBConnection() error    { return nil }

func (m *mockStorage) GetPendingOrders(_ context.Context, afterID int64, limit int) ([]repository.PendingOrder, error) {
	if m.pendingErr != nil {
		return nil, m.pendingErr
	}
	var out []repository.PendingOrder
	for _, o := range m.pending { // pending отсортирован по id
		if o.ID <= afterID {
			continue
		}
		out = append(out, o)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *mockStorage) UpdateOrderAccrual(_ context.Context, number string, status model.OrderStatus, accrual *float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updates = append(m.updates, update{number, status, accrual})
	return nil
}

func (m *mockStorage) getUpdates() []update {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]update(nil), m.updates...)
}

// newAccrualServer эмулирует систему расчёта: ответы по номеру заказа
func newAccrualServer(t *testing.T, calls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		switch r.URL.Path {
		case "/api/orders/1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"order":"1","status":"PROCESSED","accrual":729.98}`))
		case "/api/orders/2":
			_, _ = w.Write([]byte(`{"order":"2","status":"INVALID"}`))
		case "/api/orders/3":
			_, _ = w.Write([]byte(`{"order":"3","status":"REGISTERED"}`))
		case "/api/orders/4":
			_, _ = w.Write([]byte(`{"order":"4","status":"PROCESSING"}`))
		case "/api/orders/5":
			w.WriteHeader(http.StatusNoContent)
		case "/api/orders/6":
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/api/orders/7":
			_, _ = w.Write([]byte(`{"order":"7","status":"WHAT"}`))
		case "/api/orders/8":
			_, _ = w.Write([]byte(`not json`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProcessOrder(t *testing.T) {
	srv := newAccrualServer(t, nil)

	tests := []struct {
		number      string
		wantWait    time.Duration
		wantErr     bool
		wantUpdate  bool
		wantStatus  model.OrderStatus
		wantAccrual *float64
	}{
		{number: "1", wantUpdate: true, wantStatus: model.StatusProcessed, wantAccrual: ptr(729.98)},
		{number: "2", wantUpdate: true, wantStatus: model.StatusInvalid},
		{number: "3", wantUpdate: true, wantStatus: model.StatusNew},
		{number: "4", wantUpdate: true, wantStatus: model.StatusProcessing},
		{number: "5"},
		{number: "6", wantWait: 7 * time.Second},
		{number: "7", wantErr: true},
		{number: "8", wantErr: true},
		{number: "9", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.number, func(t *testing.T) {
			stg := &mockStorage{}
			p := NewPoller(srv.URL, stg)

			wait, err := p.processOrder(context.Background(), tt.number)
			assert.Equal(t, tt.wantWait, wait)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			updates := stg.getUpdates()
			if !tt.wantUpdate {
				assert.Empty(t, updates)
				return
			}
			require.Len(t, updates, 1)
			assert.Equal(t, tt.number, updates[0].number)
			assert.Equal(t, tt.wantStatus, updates[0].status)
			assert.Equal(t, tt.wantAccrual, updates[0].accrual)
		})
	}
}

func TestProcessOrderConnectionError(t *testing.T) {
	p := NewPoller("http://127.0.0.1:1", &mockStorage{})
	_, err := p.processOrder(context.Background(), "1")
	assert.Error(t, err)
}

func TestProcessPendingStopsOn429(t *testing.T) {
	var calls atomic.Int32
	srv := newAccrualServer(t, &calls)
	stg := &mockStorage{pending: []repository.PendingOrder{
		{ID: 1, Number: "1"},
		{ID: 2, Number: "6"},
		{ID: 3, Number: "2"},
	}}
	p := NewPoller(srv.URL, stg)

	// Контекст отменяется сразу после ответа 429, чтобы не ждать Retry-After
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	p.processPending(ctx)

	assert.Equal(t, int32(2), calls.Load(), "после 429 заказ 2 запрашиваться не должен")
	updates := stg.getUpdates()
	require.Len(t, updates, 1)
	assert.Equal(t, "1", updates[0].number)
}

func TestProcessPendingNoStarvation(t *testing.T) {
	var calls atomic.Int32
	srv := newAccrualServer(t, &calls)

	// batchSize (50) "старых" заказов и 1 новый заказ, который должен быть обработан
	oldNumbers := make([]repository.PendingOrder, 0, batchSize)
	for i := 0; i < batchSize; i++ {
		oldNumbers = append(oldNumbers, repository.PendingOrder{ID: int64(i + 1), Number: "5"})
	}
	stg := &mockStorage{pending: append(oldNumbers, repository.PendingOrder{ID: batchSize + 1, Number: "1"})}
	p := NewPoller(srv.URL, stg)

	p.processPending(context.Background())

	updates := stg.getUpdates()
	require.Len(t, updates, 1)
	assert.Equal(t, "1", updates[0].number)
	assert.Equal(t, model.StatusProcessed, updates[0].status)
	assert.Equal(t, int32(batchSize+1), calls.Load(), "новый заказ должен быть опрошен")
}

func TestProcessPendingBatching(t *testing.T) {
	var calls atomic.Int32
	srv := newAccrualServer(t, &calls)

	orders := make([]repository.PendingOrder, 0, batchSize+3)
	for i := 0; i < batchSize+3; i++ {
		orders = append(orders, repository.PendingOrder{ID: int64(i + 1), Number: "2"})
	}
	stg := &mockStorage{pending: orders}
	p := NewPoller(srv.URL, stg)

	p.processPending(context.Background())

	assert.Equal(t, int32(batchSize+3), calls.Load(), "должны быть опрошены все заказы очереди")
	assert.Len(t, stg.getUpdates(), batchSize+3)
}

func TestProcessPendingStorageError(t *testing.T) {
	var calls atomic.Int32
	srv := newAccrualServer(t, &calls)
	p := NewPoller(srv.URL, &mockStorage{pendingErr: errors.New("db down")})
	p.processPending(context.Background())
	assert.Zero(t, calls.Load())
}

type gatingStorage struct {
	mockStorage
	entered chan struct{}
	unblock chan struct{}
}

func (g *gatingStorage) GetPendingOrders(ctx context.Context, afterID int64, limit int) ([]repository.PendingOrder, error) {
	close(g.entered)
	<-g.unblock
	return g.mockStorage.GetPendingOrders(ctx, afterID, limit)
}

func TestFinishPendingAfterCancel(t *testing.T) {
	var calls atomic.Int32
	srv := newAccrualServer(t, &calls)
	stg := &gatingStorage{
		mockStorage: mockStorage{pending: []repository.PendingOrder{
			{ID: 1, Number: "1"},
			{ID: 2, Number: "2"},
		}},
		entered: make(chan struct{}),
		unblock: make(chan struct{}),
	}
	p := NewPoller(srv.URL, stg)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.processPending(ctx)
	}()

	// ждём, пока poller входит в проход, затем отменяем контекст
	<-stg.entered
	cancel()
	close(stg.unblock)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("processPending did not finish")
	}

	// «1» обработан finishPending (контекст уже отменён), «2» пропущен
	updates := stg.getUpdates()
	require.Len(t, updates, 1)
	assert.Equal(t, "1", updates[0].number)
	assert.Equal(t, model.StatusProcessed, updates[0].status)
	assert.Equal(t, int32(1), calls.Load(), "после отмены второй заказ запрашиваться не должен")
}

func TestRun(t *testing.T) {
	srv := newAccrualServer(t, nil)
	stg := &mockStorage{pending: []repository.PendingOrder{{ID: 1, Number: "1"}}}
	p := NewPoller(srv.URL, stg)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		p.Run(ctx)
		close(done)
	}()

	require.Eventually(t, func() bool { return len(stg.getUpdates()) > 0 }, 3*time.Second, 50*time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after context cancel")
	}
}

func TestParseRetryAfter(t *testing.T) {
	assert.Equal(t, 60*time.Second, parseRetryAfter(""))
	assert.Equal(t, 60*time.Second, parseRetryAfter("abc"))
	assert.Equal(t, 60*time.Second, parseRetryAfter("0"))
	assert.Equal(t, 5*time.Second, parseRetryAfter("5"))
}

func ptr(v float64) *float64 { return &v }
