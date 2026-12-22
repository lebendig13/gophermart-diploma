package gmservice

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lebendig13/gophermart-diploma/internal/auth"
	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

func TestBalanceGetHandler(t *testing.T) {
	tests := []testCase{
		{
			name:   "success",
			method: http.MethodGet,
			storage: &mockStorage{getBalanceFn: func(_ context.Context, userID int64) (model.Balance, error) {
				if userID != testUserID {
					return model.Balance{}, errors.New("unexpected user")
				}
				return model.Balance{Current: 500.5, Withdrawn: 42}, nil
			}},
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				body:        `{"current":500.5,"withdrawn":42}`,
			},
		},
		{
			name:   "unauthorized",
			method: http.MethodGet,
			noAuth: true,
			want:   want{code: http.StatusUnauthorized},
		},
		{
			name:   "internal server error",
			method: http.MethodGet,
			storage: &mockStorage{getBalanceFn: func(context.Context, int64) (model.Balance, error) {
				return model.Balance{}, errDB
			}},
			want: want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/balance", tests)
}

func TestBalanceWithdrawHandler(t *testing.T) {
	withdrawReturns := func(err error) *mockStorage {
		return &mockStorage{withdrawFn: func(_ context.Context, userID int64, order string, sum float64) error {
			if userID != testUserID || order != "2377225624" || sum != 751 {
				return errors.New("unexpected args")
			}
			return err
		}}
	}
	body := `{"order":"2377225624","sum":751}`

	tests := []testCase{
		{
			name:    "success",
			method:  http.MethodPost,
			body:    body,
			storage: withdrawReturns(nil),
			want:    want{code: http.StatusOK},
		},
		{
			name:   "unauthorized",
			method: http.MethodPost,
			body:   body,
			noAuth: true,
			want:   want{code: http.StatusUnauthorized},
		},
		{
			name:   "bad request",
			method: http.MethodPost,
			body:   `{"order":`,
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:    "payment required",
			method:  http.MethodPost,
			body:    body,
			storage: withdrawReturns(repository.ErrInsufficientFunds),
			want:    want{code: http.StatusPaymentRequired},
		},
		{
			name:   "unprocessable entity: luhn",
			method: http.MethodPost,
			body:   `{"order":"2377225625","sum":751}`,
			want:   want{code: http.StatusUnprocessableEntity},
		},
		{
			name:   "unprocessable entity: non-positive sum",
			method: http.MethodPost,
			body:   `{"order":"2377225624","sum":0}`,
			want:   want{code: http.StatusUnprocessableEntity},
		},
		{
			name:    "unprocessable entity: withdrawal exists",
			method:  http.MethodPost,
			body:    body,
			storage: withdrawReturns(repository.ErrWithdrawalExists),
			want:    want{code: http.StatusUnprocessableEntity},
		},
		{
			name:    "internal server error",
			method:  http.MethodPost,
			body:    body,
			storage: withdrawReturns(errDB),
			want:    want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/balance/withdraw", tests)
}

func TestWithdrawalsHandler(t *testing.T) {
	processed := time.Date(2020, 12, 9, 16, 9, 57, 0, time.FixedZone("MSK", 3*3600))

	tests := []testCase{
		{
			name:   "success",
			method: http.MethodGet,
			storage: &mockStorage{getWithdrawalsFn: func(context.Context, int64) ([]model.Withdrawal, error) {
				return []model.Withdrawal{{OrderNumber: "2377225624", Sum: 500, ProcessTime: processed}}, nil
			}},
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				body:        `[{"order":"2377225624","sum":500,"processed_at":"2020-12-09T16:09:57+03:00"}]`,
			},
		},
		{
			name:   "no content",
			method: http.MethodGet,
			want:   want{code: http.StatusNoContent},
		},
		{
			name:   "unauthorized",
			method: http.MethodGet,
			noAuth: true,
			want:   want{code: http.StatusUnauthorized},
		},
		{
			name:   "internal server error",
			method: http.MethodGet,
			storage: &mockStorage{getWithdrawalsFn: func(context.Context, int64) ([]model.Withdrawal, error) {
				return nil, errDB
			}},
			want: want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/withdrawals", tests)
}

func TestRequireAuth(t *testing.T) {
	router, s := newTestRouter(&mockStorage{})

	tests := []struct {
		name   string
		header func() string
		code   int
	}{
		{name: "no header", header: func() string { return "" }, code: http.StatusUnauthorized},
		{name: "garbage token", header: func() string { return "Bearer garbage" }, code: http.StatusUnauthorized},
		{
			name: "foreign secret",
			header: func() string {
				tok, _ := auth.BuildToken([]byte("other"), testUserID, time.Hour)
				return "Bearer " + tok
			},
			code: http.StatusUnauthorized,
		},
		{
			name: "token without Bearer prefix",
			header: func() string {
				tok, _ := auth.BuildToken(s.secret, testUserID, time.Hour)
				return tok
			},
			code: http.StatusOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
			if h := tt.header(); h != "" {
				req.Header.Set("Authorization", h)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			assert.Equal(t, tt.code, w.Code)
		})
	}
}

func TestGzipResponse(t *testing.T) {
	router, s := newTestRouter(&mockStorage{getBalanceFn: func(context.Context, int64) (model.Balance, error) {
		return model.Balance{Current: 1, Withdrawn: 2}, nil
	}})
	tok, err := auth.BuildToken(s.secret, testUserID, time.Hour)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/user/balance", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	zr, err := gzip.NewReader(bytes.NewReader(w.Body.Bytes()))
	require.NoError(t, err)
	body, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.JSONEq(t, `{"current":1,"withdrawn":2}`, string(body))
}
