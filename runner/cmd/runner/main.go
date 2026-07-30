package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/portfolio/polyglot/runner/internal/api"
	"github.com/portfolio/polyglot/runner/internal/benchmark"
	"github.com/portfolio/polyglot/runner/internal/domain"
	"github.com/portfolio/polyglot/runner/internal/storage"
	"github.com/portfolio/polyglot/runner/web"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "runner")
	store := connect(ctx, env("POSTGRES_DSN", "postgres://polyglot:polyglot@localhost:5432/polyglot?sslmode=disable"), logger)
	defer store.Close()
	targets := []domain.Target{
		{Name: "go", Runtime: "Go 1.23", URL: env("GO_TARGET_URL", "http://localhost:8081"), Color: "#1769ff"},
		{Name: "java", Runtime: "Java 21 / Spring Boot", URL: env("JAVA_TARGET_URL", "http://localhost:8082"), Color: "#ff5c35"},
		{Name: "python", Runtime: "Python 3.12 / FastAPI", URL: env("PYTHON_TARGET_URL", "http://localhost:8083"), Color: "#00a878"},
	}
	engine := benchmark.New(targets)
	handler := api.New(store, engine, targets, logger)
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.Handle("/", handler.Routes(web.Handler()))
	server := &http.Server{
		Addr: env("HTTP_ADDR", ":8080"), Handler: requestLog(mux, logger),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	errs := make(chan error, 1)
	go func() {
		logger.Info("runner started", "address", server.Addr)
		errs <- server.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
	case err := <-errs:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}

func connect(ctx context.Context, dsn string, logger *slog.Logger) *storage.Postgres {
	for {
		store, err := storage.Connect(ctx, dsn)
		if err == nil {
			return store
		}
		logger.Warn("waiting for postgres", "error", err)
		select {
		case <-ctx.Done():
			panic(ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func requestLog(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			logger.Info("request", "method", r.Method, "path", r.URL.Path, "duration_ms", time.Since(started).Milliseconds())
		}
	})
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
