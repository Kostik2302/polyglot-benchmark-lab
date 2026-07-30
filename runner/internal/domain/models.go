package domain

import "time"

type ExperimentConfig struct {
	Name        string   `json:"name"`
	Workload    string   `json:"workload"`
	Size        int      `json:"size"`
	Requests    int      `json:"requests"`
	Concurrency int      `json:"concurrency"`
	Warmup      int      `json:"warmup"`
	Targets     []string `json:"targets"`
}

type TargetResult struct {
	Target            string  `json:"target"`
	Runtime           string  `json:"runtime"`
	Successful        int     `json:"successful"`
	Failed            int     `json:"failed"`
	Throughput        float64 `json:"throughput_rps"`
	MeanMS            float64 `json:"mean_ms"`
	P50MS             float64 `json:"p50_ms"`
	P95MS             float64 `json:"p95_ms"`
	P99MS             float64 `json:"p99_ms"`
	MinMS             float64 `json:"min_ms"`
	MaxMS             float64 `json:"max_ms"`
	ServerMeanUS      float64 `json:"server_mean_us"`
	DurationMS        int64   `json:"duration_ms"`
	Checksum          string  `json:"checksum"`
	RelativeToFastest float64 `json:"relative_to_fastest"`
}

type Experiment struct {
	ID          string           `json:"id"`
	Config      ExperimentConfig `json:"config"`
	Status      string           `json:"status"`
	Results     []TargetResult   `json:"results"`
	Error       string           `json:"error,omitempty"`
	Conclusion  string           `json:"conclusion,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	StartedAt   *time.Time       `json:"started_at,omitempty"`
	CompletedAt *time.Time       `json:"completed_at,omitempty"`
}

type Target struct {
	Name    string `json:"name"`
	Runtime string `json:"runtime"`
	URL     string `json:"-"`
	Color   string `json:"color"`
}
