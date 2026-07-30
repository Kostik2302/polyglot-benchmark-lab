package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"time"
)

type response struct {
	Runtime    string `json:"runtime"`
	Workload   string `json:"workload"`
	Size       int    `json:"size"`
	Checksum   string `json:"checksum"`
	DurationUS int64  `json:"duration_us"`
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "runtime": "go"})
	})
	mux.HandleFunc("GET /workloads/sort", sortWorkload)
	mux.HandleFunc("GET /workloads/hash", hashWorkload)
	mux.HandleFunc("GET /workloads/json", jsonWorkload)
	server := &http.Server{
		Addr:              env("HTTP_ADDR", ":8080"),
		Handler:           mux,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func sortWorkload(w http.ResponseWriter, r *http.Request) {
	size := parseSize(r, 100, 100000)
	started := time.Now()
	values := generate(size, 42)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	checksum := strconv.FormatUint(values[0]^values[len(values)-1], 16)
	writeJSON(w, http.StatusOK, response{
		Runtime: "go", Workload: "sort", Size: size, Checksum: checksum,
		DurationUS: time.Since(started).Microseconds(),
	})
}

func hashWorkload(w http.ResponseWriter, r *http.Request) {
	size := parseSize(r, 100, 100000)
	started := time.Now()
	value := []byte("polyglot-benchmark")
	for index := 0; index < size; index++ {
		sum := sha256.Sum256(value)
		value = sum[:]
	}
	writeJSON(w, http.StatusOK, response{
		Runtime: "go", Workload: "hash", Size: size,
		Checksum: hex.EncodeToString(value[:8]), DurationUS: time.Since(started).Microseconds(),
	})
}

func jsonWorkload(w http.ResponseWriter, r *http.Request) {
	size := parseSize(r, 100, 20000)
	started := time.Now()
	type item struct {
		ID     int      `json:"id"`
		Name   string   `json:"name"`
		Score  float64  `json:"score"`
		Active bool     `json:"active"`
		Tags   []string `json:"tags"`
	}
	items := make([]item, size)
	for index := range items {
		items[index] = item{
			ID: index, Name: "record-" + strconv.Itoa(index),
			Score: float64((index*7919)%10000) / 100, Active: index%3 != 0,
			Tags: []string{"benchmark", "polyglot", "json"},
		}
	}
	payload, _ := json.Marshal(items)
	sum := sha256.Sum256(payload)
	writeJSON(w, http.StatusOK, response{
		Runtime: "go", Workload: "json", Size: size,
		Checksum: hex.EncodeToString(sum[:8]), DurationUS: time.Since(started).Microseconds(),
	})
}

func generate(size int, seed uint64) []uint64 {
	result := make([]uint64, size)
	value := seed
	for index := range result {
		value ^= value << 13
		value ^= value >> 7
		value ^= value << 17
		value &= 0x7fffffffffffffff
		result[index] = value
	}
	return result
}

func parseSize(r *http.Request, minimum, maximum int) int {
	size, err := strconv.Atoi(r.URL.Query().Get("size"))
	if err != nil || size < minimum {
		return minimum
	}
	if size > maximum {
		return maximum
	}
	return size
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
