package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestAwairCollector_Smoke(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/air-data/latest" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		response := SensorData{
			Timestamp:      time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
			Score:          91,
			DewPoint:       10.5,
			Temp:           21.2,
			Humid:          45.0,
			AbsHumid:       8.1,
			Co2:            650,
			Co2Est:         640,
			Co2EstBaseline: 400,
			Voc:            120,
			VocBaseline:    100,
			VocH2Raw:       50,
			VocEthanolRaw:  60,
			Pm25:           5,
			Pm10Est:        7,
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("failed to encode response: %v", err)
		}
	}))
	defer mockServer.Close()

	sensors := []Sensor{
		{Name: "living-room", Address: mockServer.Listener.Addr().String()},
	}

	collector := NewAwairCollector(sensors)

	metricCount := testutil.CollectAndCount(collector)
	if metricCount != 15 {
		t.Errorf("expected 15 metrics, got %d", metricCount)
	}

	expected := `# HELP awair_score Awair score (%)
# TYPE awair_score gauge
awair_score{sensor="living-room"} 91
# HELP awair_temp Temperature (C)
# TYPE awair_temp gauge
awair_temp{sensor="living-room"} 21.2
# HELP awair_up Indicates if the Awair sensor is reachable
# TYPE awair_up gauge
awair_up{sensor="living-room"} 1
`

	if err := testutil.CollectAndCompare(collector, strings.NewReader(expected),
		"awair_up", "awair_score", "awair_temp"); err != nil {
		t.Errorf("unexpected collecting result:\n%s", err)
	}
}

func TestAwairCollector_ProbeFailure(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}))
	defer mockServer.Close()

	sensors := []Sensor{
		{Name: "offline-sensor", Address: mockServer.Listener.Addr().String()},
	}

	collector := NewAwairCollector(sensors)

	// Unreachable sensors should only emit awair_up=0 — no stale readings.
	metricCount := testutil.CollectAndCount(collector)
	if metricCount != 1 {
		t.Errorf("expected 1 metric for failed sensor, got %d", metricCount)
	}

	expected := `# HELP awair_up Indicates if the Awair sensor is reachable
# TYPE awair_up gauge
awair_up{sensor="offline-sensor"} 0
`

	if err := testutil.CollectAndCompare(collector, strings.NewReader(expected), "awair_up"); err != nil {
		t.Errorf("unexpected collecting result:\n%s", err)
	}
}

func TestAwairCollector_OmitsStaleAfterFailure(t *testing.T) {
	var succeed bool
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !succeed {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		response := SensorData{Score: 80, Temp: 20.0}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer mockServer.Close()

	sensors := []Sensor{
		{Name: "living-room", Address: mockServer.Listener.Addr().String()},
	}
	collector := NewAwairCollector(sensors)

	succeed = true
	if n := testutil.CollectAndCount(collector); n != 15 {
		t.Fatalf("expected 15 metrics when up, got %d", n)
	}

	succeed = false
	if n := testutil.CollectAndCount(collector); n != 1 {
		t.Fatalf("expected only awair_up after failure, got %d metrics", n)
	}

	expected := `# HELP awair_up Indicates if the Awair sensor is reachable
# TYPE awair_up gauge
awair_up{sensor="living-room"} 0
`
	if err := testutil.CollectAndCompare(collector, strings.NewReader(expected),
		"awair_up", "awair_score", "awair_temp"); err != nil {
		t.Errorf("stale metrics still reported after failure:\n%s", err)
	}
}

func TestParseSensors(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []Sensor
	}{
		{
			name:  "valid single sensor",
			input: "living-room:192.168.1.100",
			expected: []Sensor{
				{Name: "living-room", Address: "192.168.1.100"},
			},
		},
		{
			name:  "valid multiple sensors",
			input: "living-room:192.168.1.100,bedroom:192.168.1.101",
			expected: []Sensor{
				{Name: "living-room", Address: "192.168.1.100"},
				{Name: "bedroom", Address: "192.168.1.101"},
			},
		},
		{
			name:  "with whitespace",
			input: " living-room : 192.168.1.100 , bedroom : 192.168.1.101 ",
			expected: []Sensor{
				{Name: "living-room", Address: "192.168.1.100"},
				{Name: "bedroom", Address: "192.168.1.101"},
			},
		},
		{
			name:  "address with port",
			input: "living-room:192.168.1.100:8080",
			expected: []Sensor{
				{Name: "living-room", Address: "192.168.1.100:8080"},
			},
		},
		{
			name:     "empty input",
			input:    "",
			expected: []Sensor{},
		},
		{
			name:     "invalid format",
			input:    "invalid",
			expected: []Sensor{},
		},
		{
			name:     "missing address",
			input:    "living-room:",
			expected: []Sensor{},
		},
		{
			name:     "missing name",
			input:    ":192.168.1.100",
			expected: []Sensor{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseSensors(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("expected %d sensors, got %d", len(tt.expected), len(result))
				return
			}
			for i, expected := range tt.expected {
				if result[i].Name != expected.Name || result[i].Address != expected.Address {
					t.Errorf("sensor %d: expected %+v, got %+v", i, expected, result[i])
				}
			}
		})
	}
}
