package benchmark

import (
	"math"
	"testing"
)

func TestPercentile(t *testing.T) {
	values := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	tests := []struct {
		quantile float64
		expected float64
	}{
		{0.0, 1},
		{0.5, 5.5},
		{0.95, 9.55},
		{1.0, 10},
	}
	for _, test := range tests {
		if actual := percentile(values, test.quantile); math.Abs(actual-test.expected) > 0.001 {
			t.Fatalf("q=%.2f expected %.2f, got %.2f", test.quantile, test.expected, actual)
		}
	}
}

func TestBuildURL(t *testing.T) {
	actual, err := buildURL("http://target:8080", "sort", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if actual != "http://target:8080/workloads/sort?size=1000" {
		t.Fatalf("unexpected URL: %s", actual)
	}
}
