package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"

	accrual "github.com/lebendig13/gophermart-diploma/internal/accrual"
	config "github.com/lebendig13/gophermart-diploma/internal/config"
	logger "github.com/lebendig13/gophermart-diploma/internal/logger"
	dbmigration "github.com/lebendig13/gophermart-diploma/internal/migrate"
	repository "github.com/lebendig13/gophermart-diploma/internal/repository"
	handler "github.com/lebendig13/gophermart-diploma/internal/service"
)

const shutdownTimeout = 5 * time.Second

func run(configP config.ServerConfig) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := dbmigration.Up(configP.DatabaseURI); err != nil {
		return fmt.Errorf("cannot migrate database: %w", err)
	}

	storage, err := repository.NewStorage(ctx, &configP)
	if err != nil {
		return fmt.Errorf("cannot initialize storage: %w", err)
	}
	closeStorage := func() {
		if err := storage.Close(context.Background()); err != nil {
			logger.Log.Error("Failed to close storage", zap.Error(err))
		} else {
			logger.Log.Info("Storage closed successfully")
		}
	}

	// poller использует свой контекст, чтобы обработать текущий заказ при остановке сервера
	pollerCtx, stopPoller := context.WithCancel(context.Background())
	defer stopPoller()

	var wg sync.WaitGroup
	if configP.AccrualSystemAddress != "" {
		poller := accrual.NewPoller(configP.AccrualSystemAddress, storage)
		wg.Add(1)
		go func() {
			defer wg.Done()
			poller.Run(pollerCtx)
		}()
	} else {
		logger.Log.Warn("ACCRUAL_SYSTEM_ADDRESS is empty: orders will not be processed")
	}

	server := handler.NewServer(storage, &configP)
	srv := &http.Server{Addr: configP.RunAddress, Handler: handler.GMRouter(server)}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		logger.Log.Info("Shutting down HTTP server")
		if err := srv.Shutdown(shCtx); err != nil {
			logger.Log.Error("HTTP server shutdown failed", zap.Error(err))
		}
	}()

	logger.Log.Info("Running server on", zap.String("address", configP.RunAddress))
	serveErr := srv.ListenAndServe()
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}

	// Порядок остановки: server -> poller -> storage.
	// stopPoller даёт поллеру завершить текущий заказ и выйти из Run,
	// wg.Wait дожидается его возврата, и только потом закрываем БД.
	stopPoller()
	wg.Wait()
	closeStorage()
	logger.Log.Info("Server stopped")
	return serveErr
}

func main() {
	if err := logger.Initialize("info"); err != nil {
		log.Fatal("Cannot initialize logger: ", err)
	}
	if err := run(config.GetServerConfig()); err != nil {
		logger.Log.Fatal("Server has finished with error", zap.Error(err))
	}
}
