package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"golang.org/x/time/rate"

	"hw2-user-manager/handlers"
	"hw2-user-manager/integrations"
	"hw2-user-manager/metrics"
	"hw2-user-manager/repository"
	"hw2-user-manager/services"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, log); err != nil {
		log.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	observability := metrics.New()
	startupCtx, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
	audit, err := integrations.NewAudit(startupCtx, cfg.audit, log, observability.RecordAuditFailure)
	cancelStartup()
	if err != nil {
		return err
	}

	auditCtx, cancelAudit := context.WithCancel(context.Background())
	defer cancelAudit()
	go audit.Run(auditCtx)

	users := services.NewUsers(repository.NewUsers(), audit)
	server := &http.Server{
		Addr:              ":8080",
		Handler:           newRouter(users, log, observability, rate.NewLimiter(cfg.rateLimit, cfg.rateBurst)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()
	log.Info("starting HTTP server", "address", server.Addr, "rate_limit", cfg.rateLimit, "rate_burst", cfg.rateBurst)

	select {
	case <-ctx.Done():
	case err = <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
		_ = server.Close()
		return errors.Join(err, fmt.Errorf("shut down HTTP server: %w", shutdownErr))
	}
	if shutdownErr := audit.Shutdown(shutdownCtx); shutdownErr != nil {
		return errors.Join(err, fmt.Errorf("drain audit queue: %w", shutdownErr))
	}
	return err
}

func newRouter(users *services.Users, log *slog.Logger, observability *metrics.Metrics, limiter *rate.Limiter) http.Handler {
	router := mux.NewRouter()
	router.Handle("/metrics", observability.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}).Methods(http.MethodGet)

	api := router.PathPrefix("/api").Subrouter()
	api.Use(observability.Observe, handlers.RateLimit(limiter))
	handlers.RegisterUsers(api, users, log)
	return router
}
