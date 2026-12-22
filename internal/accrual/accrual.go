// Package accrual периодически опрашивает внешнюю систему расчёта баллов лояльности
// и обновляет статусы заказов и балансы пользователей
package accrual

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"

	"github.com/lebendig13/gophermart-diploma/internal/logger"
	"github.com/lebendig13/gophermart-diploma/internal/model"
	"github.com/lebendig13/gophermart-diploma/internal/repository"
)

const (
	// период опроса необработанных заказов
	pollInterval = time.Second
	// сколько заказов берётся за один проход
	batchSize = 50
	// пауза при ответе 429 без корректного Retry-After
	defaultRetryAfter = 60 * time.Second
	// сколько ждём обработку заказа при остановке, чтобы он был записан в БД
	defaultShutdownTimeout = 5 * time.Second
)

// ответ системы расчёта на GET /api/orders/{number}
type orderResponse struct {
	Order   string   `json:"order"`
	Status  string   `json:"status"`
	Accrual *float64 `json:"accrual"`
}

// Poller опрашивает систему расчёта начислений
type Poller struct {
	baseURL         string
	client          *http.Client
	storage         repository.Storage
	shutdownTimeout time.Duration
}

// для запросов используется http.Client по умолчанию
func NewPoller(baseURL string, stg repository.Storage) *Poller {
	return NewPollerWithClient(baseURL, &http.Client{Timeout: 5 * time.Second}, stg)
}

// для запросов используется заданный http.Client, например, подставной http.RoundTripper в тестах
func NewPollerWithClient(baseURL string, client *http.Client, stg repository.Storage) *Poller {
	return &Poller{
		baseURL:         baseURL,
		client:          client,
		storage:         stg,
		shutdownTimeout: defaultShutdownTimeout,
	}
}

// опрос системы расчёта раз в секунду до отмены ctx
func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.processPending(ctx)
		}
	}
}

// обработка очередной порции заказов в статусах NEW и PROCESSING
func (p *Poller) processPending(ctx context.Context) {
	var afterID int64
	for {
		orders, err := p.storage.GetPendingOrders(ctx, afterID, batchSize)
		if err != nil {
			logger.Log.Error("get pending orders", zap.Error(err))
			return
		}
		if len(orders) == 0 {
			return
		}

		for _, order := range orders {
			if ctx.Err() != nil {
				// доработка заказа при остановке сервера
				p.finishPending(order.Number)
				return
			}

			wait, err := p.processOrder(ctx, order.Number)
			if err != nil && ctx.Err() == nil {
				logger.Log.Warn("accrual request failed", zap.String("order", order.Number), zap.Error(err))
			}
			if wait > 0 { // 429: ждём и прекращаем текущий проход
				select {
				case <-ctx.Done():
				case <-time.After(wait):
				}
				return
			}
		}

		afterID = orders[len(orders)-1].ID
		if len(orders) < batchSize {
			return
		}
	}
}

func (p *Poller) finishPending(number string) {
	ctx, cancel := context.WithTimeout(context.Background(), p.shutdownTimeout)
	defer cancel()

	logger.Log.Info("finishing pending order before shutdown", zap.String("order", number))
	wait, err := p.processOrder(ctx, number)
	if err != nil {
		logger.Log.Warn("finish pending order failed", zap.String("order", number), zap.Error(err))
	}
	if wait > 0 {
		logger.Log.Warn("accrual system asked to retry, order stays pending",
			zap.String("order", number), zap.Duration("retry_after", wait))
	}
}

// Расчёт по одному заказу
// При ответе 429 возвращаем паузу > 0
func (p *Poller) processOrder(ctx context.Context, number string) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/orders/"+number, nil)
	if err != nil {
		return 0, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		var r orderResponse
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			return 0, fmt.Errorf("decode response: %w", err)
		}
		status, ok := mapStatus(r.Status)
		if !ok {
			return 0, fmt.Errorf("unknown accrual status %q", r.Status)
		}
		return 0, p.storage.UpdateOrderAccrual(ctx, number, status, r.Accrual)
	case http.StatusNoContent:
		return 0, nil // заказ ещё не зарегистрирован в системе расчёта
	case http.StatusTooManyRequests:
		return parseRetryAfter(resp.Header.Get("Retry-After")), nil
	default:
		return 0, fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}
}

// перевод статуса системы расчёта в статус заказа gophermart
func mapStatus(s string) (model.OrderStatus, bool) {
	switch s {
	case "REGISTERED":
		return model.StatusNew, true
	case "PROCESSING":
		return model.StatusProcessing, true
	case "INVALID":
		return model.StatusInvalid, true
	case "PROCESSED":
		return model.StatusProcessed, true
	default:
		return "", false
	}
}

// значение заголовка Retry-After в секундах
func parseRetryAfter(v string) time.Duration {
	sec, err := strconv.Atoi(v)
	if err != nil || sec <= 0 {
		return defaultRetryAfter
	}
	return time.Duration(sec) * time.Second
}
