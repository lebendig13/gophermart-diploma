package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"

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

	server := handler.NewServer(storage, &configP)
	srv := &http.Server{Addr: configP.RunAddress, Handler: handler.GMRouter(server)}

	// poller использует свой контекст, чтобы обработать текущий заказ при остановке сервера
	pollerCtx, stopPoller := context.WithCancel(context.Background())
	defer stopPoller()

	// serveDone закрывается, когда srv перестал принимать запросы.
	serveDone := make(chan struct{})

	// errgroup управляет всеми фоновыми задачами и ждёт их завершения.
	// Порядок остановки обеспечивается тем, что poller ждёт закрытия serveDone, а storage закрывается уже после g.Wait().
	var g errgroup.Group

	g.Go(func() error {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		logger.Log.Info("Shutting down HTTP server")
		return srv.Shutdown(shCtx)
	})

	g.Go(func() error {
		// Сначала дожидаемся, пока сервер перестанет принимать запросы, и только потом останавливаем poller
		<-serveDone
		stopPoller()
		return nil
	})

	g.Go(func() error {
		if configP.AccrualSystemAddress == "" {
			logger.Log.Warn("ACCRUAL_SYSTEM_ADDRESS is empty: orders will not be processed")
			<-serveDone
			return nil
		}
		poller := accrual.NewPoller(configP.AccrualSystemAddress, storage)
		poller.Run(pollerCtx)
		return nil
	})

	logger.Log.Info("Running server on", zap.String("address", configP.RunAddress))
	serveErr := srv.ListenAndServe()
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	// Сервер завершился (по сигналу или из-за ошибки) — будим poller
	close(serveDone)

	groupErr := g.Wait()
	closeStorage()

	if serveErr != nil {
		return fmt.Errorf("http server: %w", serveErr)
	}
	if groupErr != nil {
		return fmt.Errorf("graceful shutdown: %w", groupErr)
	}
	logger.Log.Info("Server stopped")
	return nil
}

func main() {
	if err := logger.Initialize("info"); err != nil {
		log.Fatal("Cannot initialize logger: ", err)
	}
	if err := run(config.GetServerConfig()); err != nil {
		logger.Log.Fatal("Server has finished with error", zap.Error(err))
	}
}
