package main

import (
	"net/http/httptest"
	"testing"
)

func TestGenerateIsDeterministic(t *testing.T) {
	first := generate(100, 42)
	second := generate(100, 42)
	for index := range first {
		if first[index] != second[index] {
			t.Fatal("generator must be deterministic")
		}
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		query    string
		expected int
	}{
		{"", 100},
		{"?size=50", 100},
		{"?size=500", 500},
		{"?size=200000", 100000},
	}
	for _, test := range tests {
		request := httptest.NewRequest("GET", "/"+test.query, nil)
		if actual := parseSize(request, 100, 100000); actual != test.expected {
			t.Fatalf("expected %d, got %d", test.expected, actual)
		}
	}
}
