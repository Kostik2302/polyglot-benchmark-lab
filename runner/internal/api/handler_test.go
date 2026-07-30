package api

import (
	"testing"

	"github.com/portfolio/polyglot/runner/internal/domain"
)

func targets() []domain.Target {
	return []domain.Target{
		{Name: "go"}, {Name: "java"}, {Name: "python"},
	}
}

func TestNormalizeDefaults(t *testing.T) {
	var config domain.ExperimentConfig
	normalize(&config, targets())
	if config.Workload != "sort" || config.Size != 10000 {
		t.Fatalf("unexpected defaults: %#v", config)
	}
	if len(config.Targets) != 3 {
		t.Fatal("all targets must be selected by default")
	}
}

func TestValidate(t *testing.T) {
	config := domain.ExperimentConfig{
		Name: "test", Workload: "sort", Size: 10000,
		Requests: 100, Concurrency: 10, Warmup: 10, Targets: []string{"go"},
	}
	if err := validate(config, targets()); err != nil {
		t.Fatal(err)
	}
	config.Workload = "unknown"
	if err := validate(config, targets()); err == nil {
		t.Fatal("unknown workload must be rejected")
	}
}

func TestConclusion(t *testing.T) {
	config := domain.ExperimentConfig{Workload: "sort"}
	results := []domain.TargetResult{
		{Runtime: "Go 1.23", Throughput: 1000, P95MS: 2},
		{Runtime: "Java 21", Throughput: 800, P95MS: 3},
	}
	value := conclusion(config, results)
	if value == "" {
		t.Fatal("conclusion must not be empty")
	}
}
