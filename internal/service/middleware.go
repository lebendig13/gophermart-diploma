package gmservice

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/lebendig13/gophermart-diploma/internal/auth"
)

type ctxKey struct{}

// ключ, под которым RequireAuth кладёт userID в контекст запроса
var userIDKey = ctxKey{}

// RequireAuth пропускает запрос дальше, только если в заголовке Authorization передан валидный JWT (с префиксом "Bearer " или без него).
// Идентификатор пользователя кладётся в контекст запроса.
// Если токена нет или он невалиден, отвечает 401.
func RequireAuth(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			if token == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			userID, err := auth.ParseToken(secret, token)
			if err != nil {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), userIDKey, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func userIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey).(int64)
	return id, ok
}

func RequestLogger(log *zap.Logger) func(h http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lw := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			h.ServeHTTP(lw, r)

			log.Info("got incoming HTTP request",
				zap.String("method", r.Method),
				zap.String("uri", r.RequestURI),
				zap.Int("status", lw.Status()),
				zap.Int("size", lw.BytesWritten()),
				zap.String("content-type", lw.Header().Get("Content-Type")),
			)
		})
	}
}
