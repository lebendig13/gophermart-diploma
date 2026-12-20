package gmservice

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/lebendig13/gophermart-diploma/internal/auth"
	"github.com/lebendig13/gophermart-diploma/internal/config"
	"github.com/lebendig13/gophermart-diploma/internal/logger"
	"github.com/lebendig13/gophermart-diploma/internal/luhn"
	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

// срок жизни выдаваемого JWT
const TokenTTL = 24 * time.Hour

type Server struct {
	storage repository.Storage
	config  *config.ServerConfig
	secret  []byte
}

func NewServer(stg repository.Storage, cnf *config.ServerConfig) *Server {
	secret := cnf.SecretKey
	if secret == "" {
		secret = config.DefaultSecretKey
	}
	return &Server{
		storage: stg,
		config:  cnf,
		secret:  []byte(secret),
	}
}

func GMRouter(s *Server) chi.Router {
	router := chi.NewRouter()
	router.Use(RequestLogger(logger.Log))
	router.Use(middleware.Compress(5))

	router.Post("/api/user/register", s.RegisterHandler)
	router.Post("/api/user/login", s.LoginHandler)

	router.Group(func(r chi.Router) {
		r.Use(RequireAuth(s.secret))
		r.Post("/api/user/orders", s.OrdersPostHandler)
		r.Get("/api/user/orders", s.OrdersGetHandler)
		r.Get("/api/user/balance", s.BalanceGetHandler)
		r.Post("/api/user/balance/withdraw", s.BalanceWithdrawHandler)
		r.Get("/api/user/withdrawals", s.WithdrawalsHandler)
	})

	return router
}

func decodeUser(req *http.Request) (model.UserIn, bool) {
	var in model.UserIn
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		return in, false
	}
	if strings.TrimSpace(in.Login) == "" || in.Password == "" {
		return in, false
	}
	return in, true
}

func (s *Server) writeToken(res http.ResponseWriter, userID int64) {
	token, err := auth.BuildToken(s.secret, userID, TokenTTL)
	if err != nil {
		logger.Log.Error("cannot build token", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}
	res.Header().Set("Authorization", "Bearer "+token)
	res.WriteHeader(http.StatusOK)
}

func writeJSON(res http.ResponseWriter, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		logger.Log.Error("cannot encode response JSON", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}
	res.Header().Set("Content-Type", "application/json")
	res.WriteHeader(http.StatusOK)
	if _, err := res.Write(body); err != nil {
		logger.Log.Error("cannot write response", zap.Error(err))
	}
}

func (s *Server) RegisterHandler(res http.ResponseWriter, req *http.Request) {
	in, ok := decodeUser(req)
	if !ok {
		res.WriteHeader(http.StatusBadRequest)
		return
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		logger.Log.Error("cannot hash password", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}

	userID, err := s.storage.CreateUser(req.Context(), in.Login, hash)
	if err != nil {
		if errors.Is(err, repository.ErrLoginTaken) {
			res.WriteHeader(http.StatusConflict)
			return
		}
		logger.Log.Error("cannot create user", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.writeToken(res, userID)
}

func (s *Server) LoginHandler(res http.ResponseWriter, req *http.Request) {
	in, ok := decodeUser(req)
	if !ok {
		res.WriteHeader(http.StatusBadRequest)
		return
	}

	user, err := s.storage.GetUserByLogin(req.Context(), in.Login)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			res.WriteHeader(http.StatusUnauthorized)
			return
		}
		logger.Log.Error("cannot get user", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}

	if !auth.CheckPassword(user.PasswordHash, in.Password) {
		res.WriteHeader(http.StatusUnauthorized)
		return
	}

	s.writeToken(res, user.UserID)
}

func (s *Server) OrdersPostHandler(res http.ResponseWriter, req *http.Request) {
	userID, _ := userIDFromContext(req.Context())

	body, err := io.ReadAll(req.Body)
	if err != nil {
		res.WriteHeader(http.StatusBadRequest)
		return
	}
	number := strings.TrimSpace(string(body))
	if number == "" {
		res.WriteHeader(http.StatusBadRequest)
		return
	}
	if !luhn.Valid(number) {
		res.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	err = s.storage.AddOrder(req.Context(), userID, number)
	switch {
	case err == nil:
		res.WriteHeader(http.StatusAccepted)
	case errors.Is(err, repository.ErrOrderExistsSameUser):
		res.WriteHeader(http.StatusOK)
	case errors.Is(err, repository.ErrOrderExistsOtherUser):
		res.WriteHeader(http.StatusConflict)
	default:
		logger.Log.Error("cannot add order", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
	}
}

func (s *Server) OrdersGetHandler(res http.ResponseWriter, req *http.Request) {
	userID, _ := userIDFromContext(req.Context())

	orders, err := s.storage.GetOrders(req.Context(), userID)
	if err != nil {
		logger.Log.Error("cannot get orders", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(orders) == 0 {
		res.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(res, orders)
}

func (s *Server) BalanceGetHandler(res http.ResponseWriter, req *http.Request) {
	userID, _ := userIDFromContext(req.Context())

	balance, err := s.storage.GetBalance(req.Context(), userID)
	if err != nil {
		logger.Log.Error("cannot get balance", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(res, balance)
}

func (s *Server) BalanceWithdrawHandler(res http.ResponseWriter, req *http.Request) {
	userID, _ := userIDFromContext(req.Context())

	var in model.WithdrawIn
	if err := json.NewDecoder(req.Body).Decode(&in); err != nil {
		res.WriteHeader(http.StatusBadRequest)
		return
	}
	if !luhn.Valid(in.Order) || in.Sum <= 0 {
		res.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	err := s.storage.Withdraw(req.Context(), userID, in.Order, in.Sum)
	switch {
	case err == nil:
		res.WriteHeader(http.StatusOK)
	case errors.Is(err, repository.ErrInsufficientFunds):
		res.WriteHeader(http.StatusPaymentRequired)
	case errors.Is(err, repository.ErrWithdrawalExists):
		res.WriteHeader(http.StatusUnprocessableEntity)
	default:
		logger.Log.Error("cannot withdraw", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
	}
}

func (s *Server) WithdrawalsHandler(res http.ResponseWriter, req *http.Request) {
	userID, _ := userIDFromContext(req.Context())

	withdrawals, err := s.storage.GetWithdrawals(req.Context(), userID)
	if err != nil {
		logger.Log.Error("cannot get withdrawals", zap.Error(err))
		res.WriteHeader(http.StatusInternalServerError)
		return
	}
	if len(withdrawals) == 0 {
		res.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(res, withdrawals)
}
