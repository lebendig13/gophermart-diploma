package gmservice

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/lebendig13/gophermart-diploma/internal/auth"
	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

func TestRegisterHandler(t *testing.T) {
	tests := []testCase{
		{
			name:   "success",
			method: http.MethodPost,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			storage: &mockStorage{createUserFn: func(_ context.Context, login, hash string) (int64, error) {
				if login != "test_user" || !auth.CheckPassword(hash, "pass123") {
					return 0, errors.New("unexpected args")
				}
				return testUserID, nil
			}},
			want: want{code: http.StatusOK, authHeader: true},
		},
		{
			name:   "method not allowed",
			method: http.MethodPatch,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			want:   want{code: http.StatusMethodNotAllowed},
		},
		{
			name:   "bad request: no password",
			method: http.MethodPost,
			body:   `{"login":"test_user"}`,
			noAuth: true,
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:   "bad request: broken json",
			method: http.MethodPost,
			body:   `{"login":`,
			noAuth: true,
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:   "conflict",
			method: http.MethodPost,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			storage: &mockStorage{createUserFn: func(context.Context, string, string) (int64, error) {
				return 0, repository.ErrLoginTaken
			}},
			want: want{code: http.StatusConflict},
		},
		{
			name:   "internal server error",
			method: http.MethodPost,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			storage: &mockStorage{createUserFn: func(context.Context, string, string) (int64, error) {
				return 0, errDB
			}},
			want: want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/register", tests)
}

func TestLoginHandler(t *testing.T) {
	hash, err := auth.HashPassword("pass123")
	require.NoError(t, err)
	userStorage := &mockStorage{getUserByLoginFn: func(_ context.Context, login string) (model.User, error) {
		if login != "test_user" {
			return model.User{}, repository.ErrNotFound
		}
		return model.User{UserID: testUserID, Login: login, PasswordHash: hash}, nil
	}}

	tests := []testCase{
		{
			name:    "success",
			method:  http.MethodPost,
			body:    `{"login":"test_user", "password":"pass123"}`,
			noAuth:  true,
			storage: userStorage,
			want:    want{code: http.StatusOK, authHeader: true},
		},
		{
			name:   "method not allowed",
			method: http.MethodPatch,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			want:   want{code: http.StatusMethodNotAllowed},
		},
		{
			name:   "bad request",
			method: http.MethodPost,
			body:   `{"login":"test_user"}`,
			noAuth: true,
			want:   want{code: http.StatusBadRequest},
		},
		{
			name:    "unauthorized: wrong password",
			method:  http.MethodPost,
			body:    `{"login":"test_user", "password":"wrong"}`,
			noAuth:  true,
			storage: userStorage,
			want:    want{code: http.StatusUnauthorized},
		},
		{
			name:    "unauthorized: unknown user",
			method:  http.MethodPost,
			body:    `{"login":"nobody", "password":"pass123"}`,
			noAuth:  true,
			storage: userStorage,
			want:    want{code: http.StatusUnauthorized},
		},
		{
			name:   "internal server error",
			method: http.MethodPost,
			body:   `{"login":"test_user", "password":"pass123"}`,
			noAuth: true,
			storage: &mockStorage{getUserByLoginFn: func(context.Context, string) (model.User, error) {
				return model.User{}, errDB
			}},
			want: want{code: http.StatusInternalServerError},
		},
	}
	runCases(t, "/api/user/login", tests)
}
