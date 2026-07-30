package benchmark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/portfolio/polyglot/runner/internal/domain"
)

type Runner struct {
	client  *http.Client
	targets map[string]domain.Target
}

type workloadResponse struct {
	Runtime    string `json:"runtime"`
	Checksum   string `json:"checksum"`
	DurationUS int64  `json:"duration_us"`
}

type sample struct {
	latency  time.Duration
	serverUS int64
	runtime  string
	checksum string
	err      error
}

func New(targets []domain.Target) *Runner {
	index := make(map[string]domain.Target, len(targets))
	for _, target := range targets {
		index[target.Name] = target
	}
	transport := &http.Transport{
		MaxIdleConns:        500,
		MaxIdleConnsPerHost: 250,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Runner{
		client:  &http.Client{Transport: transport, Timeout: 30 * time.Second},
		targets: index,
	}
}

func (r *Runner) Run(ctx context.Context, config domain.ExperimentConfig) ([]domain.TargetResult, error) {
	results := make([]domain.TargetResult, 0, len(config.Targets))
	for _, name := range config.Targets {
		target, exists := r.targets[name]
		if !exists {
			return nil, fmt.Errorf("unknown target: %s", name)
		}
		result, err := r.runTarget(ctx, target, config)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		results = append(results, result)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].Throughput > results[j].Throughput
	})
	if len(results) > 0 {
		fastest := results[0].Throughput
		for index := range results {
			results[index].RelativeToFastest = round(fastest / math.Max(results[index].Throughput, 0.001))
		}
	}
	return results, nil
}

func (r *Runner) runTarget(
	ctx context.Context,
	target domain.Target,
	config domain.ExperimentConfig,
) (domain.TargetResult, error) {
	endpoint, err := buildURL(target.URL, config.Workload, config.Size)
	if err != nil {
		return domain.TargetResult{}, err
	}
	for index := 0; index < config.Warmup; index++ {
		if _, err := r.request(ctx, endpoint); err != nil {
			return domain.TargetResult{}, fmt.Errorf("warmup failed: %w", err)
		}
	}

	jobs := make(chan struct{})
	samples := make(chan sample, config.Requests)
	var workers sync.WaitGroup
	workerCount := min(config.Concurrency, config.Requests)
	workers.Add(workerCount)
	started := time.Now()
	for index := 0; index < workerCount; index++ {
		go func() {
			defer workers.Done()
			for range jobs {
				result, err := r.request(ctx, endpoint)
				result.err = err
				samples <- result
			}
		}()
	}
	go func() {
		defer close(jobs)
		for index := 0; index < config.Requests; index++ {
			select {
			case jobs <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}
	}()
	workers.Wait()
	close(samples)
	elapsed := time.Since(started)

	latencies := make([]float64, 0, config.Requests)
	var serverTotal int64
	var successful, failed int
	var runtime, checksum string
	for item := range samples {
		if item.err != nil {
			failed++
			continue
		}
		successful++
		latencies = append(latencies, float64(item.latency.Microseconds())/1000)
		serverTotal += item.serverUS
		runtime = item.runtime
		checksum = item.checksum
	}
	if successful == 0 {
		return domain.TargetResult{}, errors.New("all requests failed")
	}
	sort.Float64s(latencies)
	return domain.TargetResult{
		Target: target.Name, Runtime: runtime, Successful: successful, Failed: failed,
		Throughput: round(float64(successful) / elapsed.Seconds()),
		MeanMS:     round(mean(latencies)), P50MS: round(percentile(latencies, 0.50)),
		P95MS: round(percentile(latencies, 0.95)), P99MS: round(percentile(latencies, 0.99)),
		MinMS: round(latencies[0]), MaxMS: round(latencies[len(latencies)-1]),
		ServerMeanUS: round(float64(serverTotal) / float64(successful)),
		DurationMS:   elapsed.Milliseconds(), Checksum: checksum,
	}, nil
}

func (r *Runner) request(ctx context.Context, endpoint string) (sample, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return sample{}, err
	}
	started := time.Now()
	response, err := r.client.Do(request)
	latency := time.Since(started)
	if err != nil {
		return sample{latency: latency}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, response.Body)
		return sample{latency: latency}, fmt.Errorf("status %d", response.StatusCode)
	}
	var body workloadResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&body); err != nil {
		return sample{latency: latency}, err
	}
	return sample{
		latency: latency, serverUS: body.DurationUS,
		runtime: body.Runtime, checksum: body.Checksum,
	}, nil
}

func buildURL(base, workload string, size int) (string, error) {
	endpoint, err := url.Parse(base + "/workloads/" + workload)
	if err != nil {
		return "", err
	}
	query := endpoint.Query()
	query.Set("size", fmt.Sprintf("%d", size))
	endpoint.RawQuery = query.Encode()
	return endpoint.String(), nil
}

func mean(values []float64) float64 {
	var total float64
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func percentile(values []float64, quantile float64) float64 {
	if len(values) == 1 {
		return values[0]
	}
	position := quantile * float64(len(values)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return values[lower]
	}
	weight := position - float64(lower)
	return values[lower]*(1-weight) + values[upper]*weight
}

func round(value float64) float64 {
	return math.Round(value*1000) / 1000
}
