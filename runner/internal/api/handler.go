package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/portfolio/polyglot/runner/internal/benchmark"
	"github.com/portfolio/polyglot/runner/internal/domain"
	"github.com/portfolio/polyglot/runner/internal/storage"
	"github.com/prometheus/client_golang/prometheus"
)

type Handler struct {
	store     *storage.Postgres
	runner    *benchmark.Runner
	targets   []domain.Target
	logger    *slog.Logger
	started   prometheus.Counter
	completed prometheus.Counter
	failed    prometheus.Counter
	duration  prometheus.Histogram
}

func New(
	store *storage.Postgres,
	runner *benchmark.Runner,
	targets []domain.Target,
	logger *slog.Logger,
) *Handler {
	handler := &Handler{
		store: store, runner: runner, targets: targets, logger: logger,
		started: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "polyglot", Name: "experiments_started_total",
		}),
		completed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "polyglot", Name: "experiments_completed_total",
		}),
		failed: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "polyglot", Name: "experiments_failed_total",
		}),
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "polyglot", Name: "experiment_duration_seconds",
			Buckets: []float64{1, 2, 5, 10, 20, 30, 60, 120, 300},
		}),
	}
	prometheus.MustRegister(
		handler.started, handler.completed, handler.failed, handler.duration,
	)
	return handler
}

func (h *Handler) Routes(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/experiments", h.create)
	mux.HandleFunc("GET /api/v1/experiments", h.list)
	mux.HandleFunc("GET /api/v1/experiments/{id}", h.get)
	mux.HandleFunc("GET /api/v1/targets", h.listTargets)
	mux.HandleFunc("GET /health/live", h.live)
	mux.HandleFunc("GET /health/ready", h.ready)
	mux.Handle("/", static)
	return mux
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var config domain.ExperimentConfig
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	normalize(&config, h.targets)
	if err := validate(config, h.targets); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", err.Error())
		return
	}
	id, err := newID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "id_generation_failed", err.Error())
		return
	}
	experiment := domain.Experiment{
		ID: id, Config: config, Status: "queued", CreatedAt: time.Now().UTC(),
		Results: []domain.TargetResult{},
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := h.store.Create(ctx, experiment); err != nil {
		h.logger.Error("experiment create failed", "error", err)
		writeError(w, http.StatusInternalServerError, "storage_error", "не удалось создать эксперимент")
		return
	}
	h.started.Inc()
	go h.execute(experiment)
	writeJSON(w, http.StatusAccepted, experiment)
}

func (h *Handler) execute(experiment domain.Experiment) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	started := time.Now().UTC()
	_ = h.store.MarkRunning(ctx, experiment.ID, started)
	results, err := h.runner.Run(ctx, experiment.Config)
	completed := time.Now().UTC()
	h.duration.Observe(completed.Sub(started).Seconds())
	if err != nil {
		h.failed.Inc()
		_ = h.store.Fail(ctx, experiment.ID, err.Error(), completed)
		h.logger.Error("experiment failed", "id", experiment.ID, "error", err)
		return
	}
	conclusion := conclusion(experiment.Config, results)
	if err := h.store.Complete(ctx, experiment.ID, results, conclusion, completed); err != nil {
		h.failed.Inc()
		h.logger.Error("experiment save failed", "id", experiment.ID, "error", err)
		return
	}
	h.completed.Inc()
	h.logger.Info("experiment completed", "id", experiment.ID, "duration_ms", completed.Sub(started).Milliseconds())
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit должен быть от 1 до 100")
			return
		}
		limit = value
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	experiments, err := h.store.List(ctx, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "storage_error", "не удалось загрузить эксперименты")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": experiments})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	experiment, err := h.store.Get(ctx, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "эксперимент не найден")
		return
	}
	writeJSON(w, http.StatusOK, experiment)
}

func (h *Handler) listTargets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": h.targets})
}

func (h *Handler) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func normalize(config *domain.ExperimentConfig, targets []domain.Target) {
	config.Name = strings.TrimSpace(config.Name)
	config.Workload = strings.TrimSpace(config.Workload)
	if config.Name == "" {
		config.Name = "Эксперимент " + time.Now().Format("02.01 15:04")
	}
	if config.Workload == "" {
		config.Workload = "sort"
	}
	if config.Size == 0 {
		config.Size = 10000
	}
	if config.Requests == 0 {
		config.Requests = 300
	}
	if config.Concurrency == 0 {
		config.Concurrency = 20
	}
	if config.Warmup == 0 {
		config.Warmup = 20
	}
	if len(config.Targets) == 0 {
		for _, target := range targets {
			config.Targets = append(config.Targets, target.Name)
		}
	}
}

func validate(config domain.ExperimentConfig, targets []domain.Target) error {
	if len(config.Name) > 120 {
		return fmt.Errorf("название должно быть короче 120 символов")
	}
	if !slices.Contains([]string{"sort", "hash", "json"}, config.Workload) {
		return fmt.Errorf("неизвестная нагрузка: %s", config.Workload)
	}
	maxSize := 100000
	if config.Workload == "json" {
		maxSize = 20000
	}
	if config.Size < 100 || config.Size > maxSize {
		return fmt.Errorf("size должен быть от 100 до %d", maxSize)
	}
	if config.Requests < 10 || config.Requests > 10000 {
		return fmt.Errorf("requests должен быть от 10 до 10000")
	}
	if config.Concurrency < 1 || config.Concurrency > 500 {
		return fmt.Errorf("concurrency должен быть от 1 до 500")
	}
	if config.Warmup < 1 || config.Warmup > 1000 {
		return fmt.Errorf("warmup должен быть от 1 до 1000")
	}
	if len(config.Targets) == 0 {
		return fmt.Errorf("нужно выбрать хотя бы одну реализацию")
	}
	available := make(map[string]bool, len(targets))
	for _, target := range targets {
		available[target.Name] = true
	}
	for _, target := range config.Targets {
		if !available[target] {
			return fmt.Errorf("неизвестная реализация: %s", target)
		}
	}
	return nil
}

func conclusion(config domain.ExperimentConfig, results []domain.TargetResult) string {
	if len(results) == 0 {
		return ""
	}
	winner := results[0]
	if len(results) == 1 {
		return fmt.Sprintf(
			"%s обработал нагрузку «%s» со скоростью %.1f запросов/с и p95 %.2f мс.",
			winner.Runtime, config.Workload, winner.Throughput, winner.P95MS,
		)
	}
	second := results[1]
	advantage := (winner.Throughput/second.Throughput - 1) * 100
	return fmt.Sprintf(
		"Лучший результат показал %s: %.1f запросов/с при p95 %.2f мс. "+
			"По пропускной способности он опередил ближайшую реализацию на %.1f%%.",
		winner.Runtime, winner.Throughput, winner.P95MS, advantage,
	)
}

func newID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	raw := hex.EncodeToString(value[:])
	return raw[0:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:32], nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
