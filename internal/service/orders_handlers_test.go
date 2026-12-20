package gmservice

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

func TestOrdersPostHandler(t *testing.T) {
	addOrderReturns := func(err error) *mockStorage {
		return &mockStorage{addOrderFn: func(_ context.Context, userID int64, number string) error {
			if userID != testUserID || number != validOrder {
				return errors.New("unexpected args")
			}
			return err
		}}
	}

	tests := []testCase{
		{
			name:    "success: order already exists",
			method:  http.MethodPost,
			body:    validOrder,
			storage: addOrderReturns(repository.ErrOrderExistsSameUser),
			want:    want{code: http.StatusOK},
		},
		{
			name:    "success: start order process",
			method:  http.MethodPost,
			body:    validOrder,
			storage: addOrderReturns(nil),
			want:    want{code: http.StatusAccepted},
		},
		{
			name:   "method not allowed",
			method: http.MethodPatch,
			body:   validOrder,
			want:   want{code: http.StatusMethodNotAllowed},
		},
		{
			name:   "bad request: empty body",
			method: http.MethodPost,
			body:   "",
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:   "unauthorized",
			method: http.MethodPost,
			body:   validOrder,
			noAuth: true,
			want:   want{code: http.StatusUnauthorized},
		},
		{
			name:    "conflict",
			method:  http.MethodPost,
			body:    validOrder,
			storage: addOrderReturns(repository.ErrOrderExistsOtherUser),
			want:    want{code: http.StatusConflict},
		},
		{
			name:   "unprocessable entity: luhn",
			method: http.MethodPost,
			body:   invalidLuhn,
			want:   want{code: http.StatusUnprocessableEntity},
		},
		{
			name:   "unprocessable entity: not digits",
			method: http.MethodPost,
			body:   "abc",
			want:   want{code: http.StatusUnprocessableEntity},
		},
		{
			name:    "internal server error",
			method:  http.MethodPost,
			body:    validOrder,
			storage: addOrderReturns(errDB),
			want:    want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/orders", tests)
}

func TestOrdersGetHandler(t *testing.T) {
	accrual := 500.0
	uploaded := time.Date(2020, 12, 10, 15, 15, 45, 0, time.FixedZone("MSK", 3*3600))

	tests := []testCase{
		{
			name:   "success",
			method: http.MethodGet,
			storage: &mockStorage{getOrdersFn: func(context.Context, int64) ([]model.Order, error) {
				return []model.Order{
					{OrderNumber: "9278923470", Status: model.StatusProcessed, Accrual: &accrual, UploadTime: uploaded},
					{OrderNumber: validOrder, Status: model.StatusProcessing, UploadTime: uploaded},
				}, nil
			}},
			want: want{
				code:        http.StatusOK,
				contentType: "application/json",
				body: `[
					{"number":"9278923470","status":"PROCESSED","accrual":500,"uploaded_at":"2020-12-10T15:15:45+03:00"},
					{"number":"12345678903","status":"PROCESSING","uploaded_at":"2020-12-10T15:15:45+03:00"}
				]`,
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
			storage: &mockStorage{getOrdersFn: func(context.Context, int64) ([]model.Order, error) {
				return nil, errDB
			}},
			want: want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/orders", tests)
}
