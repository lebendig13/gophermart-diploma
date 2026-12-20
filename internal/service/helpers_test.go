package gmservice

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lebendig13/gophermart-diploma/internal/auth"
	"github.com/lebendig13/gophermart-diploma/internal/config"
	"github.com/lebendig13/gophermart-diploma/internal/logger"
)

const (
	testUserID  int64 = 42
	validOrder        = "12345678903"
	invalidLuhn       = "12345678900"
)

var errDB = errors.New("db is down")

func TestMain(m *testing.M) {
	// Настраиваем логгер один раз перед запуском всех тестов в пакете
	_ = logger.Initialize("error")
	os.Exit(m.Run())
}

type want struct {
	code        int
	contentType string
	body        string // если не пусто — ожидаемый JSON
	authHeader  bool   // ожидается заголовок Authorization с токеном testUserID
}

type testCase struct {
	name    string
	method  string
	body    string
	noAuth  bool // не передавать токен
	storage *mockStorage
	want    want
}

func newTestRouter(stg *mockStorage) (http.Handler, *Server) {
	s := NewServer(stg, &config.ServerConfig{SecretKey: "test-secret"})
	return GMRouter(s), s
}

func runCases(t *testing.T, path string, tests []testCase) {
	t.Helper()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stg := test.storage
			if stg == nil {
				stg = &mockStorage{}
			}
			router, s := newTestRouter(stg)

			request := httptest.NewRequest(test.method, path, strings.NewReader(test.body))
			if !test.noAuth {
				token, err := auth.BuildToken(s.secret, testUserID, time.Hour)
				require.NoError(t, err)
				request.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, request)

			res := w.Result()
			defer res.Body.Close()
			assert.Equal(t, test.want.code, res.StatusCode)

			if test.want.contentType != "" {
				assert.Equal(t, test.want.contentType, res.Header.Get("Content-Type"))
			}
			if test.want.body != "" {
				body, err := io.ReadAll(res.Body)
				require.NoError(t, err)
				assert.JSONEq(t, test.want.body, string(body))
			}
			if test.want.authHeader {
				h := res.Header.Get("Authorization")
				require.True(t, strings.HasPrefix(h, "Bearer "))
				id, err := auth.ParseToken(s.secret, strings.TrimPrefix(h, "Bearer "))
				require.NoError(t, err)
				assert.Equal(t, testUserID, id)
			}
		})
	}
}
