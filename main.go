package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/term"
)

// Sensor is an Awair device with a friendly name and network address.
type Sensor struct {
	Name    string
	Address string
}

// AwairCollector implements prometheus.Collector by probing sensors on each scrape.
type AwairCollector struct {
	sensors []Sensor
	client  *http.Client

	score          *prometheus.GaugeVec
	dewPoint       *prometheus.GaugeVec
	temp           *prometheus.GaugeVec
	humid          *prometheus.GaugeVec
	absHumid       *prometheus.GaugeVec
	co2            *prometheus.GaugeVec
	co2Est         *prometheus.GaugeVec
	co2EstBaseline *prometheus.GaugeVec
	voc            *prometheus.GaugeVec
	vocBaseline    *prometheus.GaugeVec
	vocH2Raw       *prometheus.GaugeVec
	vocEthanolRaw  *prometheus.GaugeVec
	pm25           *prometheus.GaugeVec
	pm10Est        *prometheus.GaugeVec
	up             *prometheus.GaugeVec
}

func NewAwairCollector(sensors []Sensor) *AwairCollector {
	labels := []string{"sensor"}
	return &AwairCollector{
		sensors: sensors,
		client:  &http.Client{},
		score: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_score",
			Help: "Awair score (%)",
		}, labels),
		dewPoint: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_dew_point",
			Help: "Dew point (C)",
		}, labels),
		temp: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_temp",
			Help: "Temperature (C)",
		}, labels),
		humid: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_humid",
			Help: "Relative humidity (%)",
		}, labels),
		absHumid: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_abs_humid",
			Help: "Absolute humidity (g/m^3)",
		}, labels),
		co2: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_co2",
			Help: "CO2 level (ppm)",
		}, labels),
		co2Est: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_co2_est",
			Help: "Estimated CO2 level (ppm)",
		}, labels),
		co2EstBaseline: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_co2_est_baseline",
			Help: "Estimated CO2 baseline",
		}, labels),
		voc: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_voc",
			Help: "Volatile organic compounds (ppb)",
		}, labels),
		vocBaseline: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_voc_baseline",
			Help: "VOC baseline",
		}, labels),
		vocH2Raw: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_voc_h2_raw",
			Help: "VOC H2 raw sensor reading",
		}, labels),
		vocEthanolRaw: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_voc_ethanol_raw",
			Help: "VOC ethanol raw sensor reading",
		}, labels),
		pm25: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_pm25",
			Help: "Particulate matter (ug/m^3)",
		}, labels),
		pm10Est: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_pm10_est",
			Help: "Estimated PM10 (ug/m^3)",
		}, labels),
		up: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "awair_up",
			Help: "Indicates if the Awair sensor is reachable",
		}, labels),
	}
}

func (c *AwairCollector) Describe(ch chan<- *prometheus.Desc) {
	c.score.Describe(ch)
	c.dewPoint.Describe(ch)
	c.temp.Describe(ch)
	c.humid.Describe(ch)
	c.absHumid.Describe(ch)
	c.co2.Describe(ch)
	c.co2Est.Describe(ch)
	c.co2EstBaseline.Describe(ch)
	c.voc.Describe(ch)
	c.vocBaseline.Describe(ch)
	c.vocH2Raw.Describe(ch)
	c.vocEthanolRaw.Describe(ch)
	c.pm25.Describe(ch)
	c.pm10Est.Describe(ch)
	c.up.Describe(ch)
}

func (c *AwairCollector) Collect(ch chan<- prometheus.Metric) {
	var wg sync.WaitGroup

	for _, sensor := range c.sensors {
		wg.Add(1)
		go func(sensor Sensor) {
			defer wg.Done()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			data, err := c.probeSensor(ctx, sensor.Address)
			if err != nil {
				slog.Warn("sensor probe failed", "sensor", sensor.Name, "address", sensor.Address, "error", err)
				// Only emit up=0; omit all other metrics so scrapers stop seeing stale values.
				collectGauge(ch, c.up, sensor.Name, 0)
				return
			}

			slog.Info("sensor probe successful", "sensor", sensor.Name, "address", sensor.Address)

			collectGauge(ch, c.up, sensor.Name, 1)
			collectGauge(ch, c.score, sensor.Name, float64(data.Score))
			collectGauge(ch, c.dewPoint, sensor.Name, data.DewPoint)
			collectGauge(ch, c.temp, sensor.Name, data.Temp)
			collectGauge(ch, c.humid, sensor.Name, data.Humid)
			collectGauge(ch, c.absHumid, sensor.Name, data.AbsHumid)
			collectGauge(ch, c.co2, sensor.Name, float64(data.Co2))
			collectGauge(ch, c.co2Est, sensor.Name, float64(data.Co2Est))
			collectGauge(ch, c.co2EstBaseline, sensor.Name, float64(data.Co2EstBaseline))
			collectGauge(ch, c.voc, sensor.Name, float64(data.Voc))
			collectGauge(ch, c.vocBaseline, sensor.Name, float64(data.VocBaseline))
			collectGauge(ch, c.vocH2Raw, sensor.Name, float64(data.VocH2Raw))
			collectGauge(ch, c.vocEthanolRaw, sensor.Name, float64(data.VocEthanolRaw))
			collectGauge(ch, c.pm25, sensor.Name, float64(data.Pm25))
			collectGauge(ch, c.pm10Est, sensor.Name, float64(data.Pm10Est))
		}(sensor)
	}

	wg.Wait()
}

func collectGauge(ch chan<- prometheus.Metric, g *prometheus.GaugeVec, sensor string, value float64) {
	m := g.WithLabelValues(sensor)
	m.Set(value)
	m.Collect(ch)
}

func (c *AwairCollector) probeSensor(ctx context.Context, address string) (*SensorData, error) {
	url := fmt.Sprintf("http://%s/air-data/latest", address)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request for %s: %w", address, err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query awair sensor %s: %w", address, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response from %s: %w", address, err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("awair sensor %s returned status %d", address, resp.StatusCode)
	}

	slog.Debug("awair sensor response", "address", address, "response", string(body))

	var data SensorData
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fmt.Errorf("parse JSON from %s: %w", address, err)
	}

	return &data, nil
}

func main() {
	var (
		listenAddr = flag.String("listen-addr", ":8093", "address to listen on")
		sensors    = flag.String("sensors", "", "comma-separated list of sensor configurations in format 'name:address' (e.g., 'living-room:192.168.1.100,bedroom:192.168.1.101')")
		logLevel   = flag.String("log-level", "info", "log level (debug, info, warn, error)")
	)
	flag.Parse()

	level := slog.LevelInfo
	switch *logLevel {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		slog.Error("invalid log level", "level", *logLevel, "valid_levels", []string{"debug", "info", "warn", "error"})
		os.Exit(1)
	}

	var handler slog.Handler
	if term.IsTerminal(int(os.Stdout.Fd())) {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	}
	slog.SetDefault(slog.New(handler))

	if *sensors == "" {
		slog.Error("--sensors flag is required")
		os.Exit(1)
	}

	sensorList := parseSensors(*sensors)
	if len(sensorList) == 0 {
		slog.Error("no valid sensor configurations found")
		os.Exit(1)
	}

	slog.Info("configured sensors", "sensors", sensorList)

	prometheus.MustRegister(NewAwairCollector(sensorList))
	http.Handle("/metrics", promhttp.Handler())

	slog.Info("starting awair exporter", "listen_addr", *listenAddr)
	err := http.ListenAndServe(*listenAddr, nil)
	if errors.Is(err, http.ErrServerClosed) {
		slog.Info("server closed")
	} else if err != nil {
		slog.Error("error starting server", "error", err)
		os.Exit(1)
	}
}

func parseSensors(sensorsStr string) []Sensor {
	var sensors []Sensor

	for _, sensorStr := range strings.Split(sensorsStr, ",") {
		sensorStr = strings.TrimSpace(sensorStr)
		if sensorStr == "" {
			continue
		}

		parts := strings.SplitN(sensorStr, ":", 2)
		if len(parts) != 2 {
			slog.Warn("invalid sensor configuration", "config", sensorStr, "expected_format", "name:address")
			continue
		}

		name := strings.TrimSpace(parts[0])
		address := strings.TrimSpace(parts[1])

		if name == "" || address == "" {
			slog.Warn("invalid sensor configuration", "config", sensorStr, "reason", "name and address cannot be empty")
			continue
		}

		sensors = append(sensors, Sensor{Name: name, Address: address})
	}

	return sensors
}

// SensorData is the JSON response from an Awair device's local API.
type SensorData struct {
	Timestamp      time.Time `json:"timestamp"`
	Score          int       `json:"score"`
	DewPoint       float64   `json:"dew_point"`
	Temp           float64   `json:"temp"`
	Humid          float64   `json:"humid"`
	AbsHumid       float64   `json:"abs_humid"`
	Co2            int       `json:"co2"`
	Co2Est         int       `json:"co2_est"`
	Co2EstBaseline int       `json:"co2_est_baseline"`
	Voc            int       `json:"voc"`
	VocBaseline    int       `json:"voc_baseline"`
	VocH2Raw       int       `json:"voc_h2_raw"`
	VocEthanolRaw  int       `json:"voc_ethanol_raw"`
	Pm25           int       `json:"pm25"`
	Pm10Est        int       `json:"pm10_est"`
}
