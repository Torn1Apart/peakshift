package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"strings"

	"peakshift/internal/planning"
)

const maxJSONBytes = 1 << 20

type demo struct {
	Scenario planning.Scenario `json:"scenario"`
	Forecast forecastMetrics   `json:"forecast"`
}

type forecastMetrics struct {
	Model           string  `json:"model"`
	MAEKW           float64 `json:"mae_kw"`
	BaselineMAEKW   float64 `json:"baseline_mae_kw"`
	P90Coverage     float64 `json:"p90_coverage"`
	TrainingDays    int     `json:"training_days"`
	CalibrationDays int     `json:"calibration_days"`
	TestDays        int     `json:"test_days"`
}

func NewHandler(demoReader io.Reader, webFiles fs.FS) (http.Handler, error) {
	demoData, err := io.ReadAll(io.LimitReader(demoReader, maxJSONBytes+1))
	if err != nil {
		return nil, err
	}
	if len(demoData) > maxJSONBytes {
		return nil, fmt.Errorf("demo exceeds %d bytes", maxJSONBytes)
	}
	var seed struct {
		Scenario scenarioPayload `json:"scenario"`
		Forecast forecastMetrics `json:"forecast"`
	}
	if err := decodeJSON(bytes.NewReader(demoData), &seed); err != nil {
		return nil, fmt.Errorf("invalid demo JSON: %w", err)
	}
	scenario, err := seed.Scenario.scenario()
	if err != nil {
		return nil, fmt.Errorf("invalid demo scenario: %w", err)
	}
	if err := scenario.Validate(); err != nil {
		return nil, fmt.Errorf("invalid demo scenario: %w", err)
	}
	if err := seed.Forecast.validate(); err != nil {
		return nil, fmt.Errorf("invalid demo forecast: %w", err)
	}
	example := demo{Scenario: scenario, Forecast: seed.Forecast}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", method(http.MethodGet, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))
	mux.HandleFunc("/api/demo", method(http.MethodGet, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, example)
	}))
	mux.HandleFunc("/api/plan", method(http.MethodPost, plan))
	missingEndpoint := func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "API endpoint not found")
	}
	mux.HandleFunc("/api/", missingEndpoint)
	mux.HandleFunc("/api", missingEndpoint)
	mux.Handle("/", http.FileServerFS(webFiles))
	return mux, nil
}

func (metrics forecastMetrics) validate() error {
	if strings.TrimSpace(metrics.Model) == "" {
		return errors.New("model is required")
	}
	if !validMAE(metrics.MAEKW) || !validMAE(metrics.BaselineMAEKW) {
		return errors.New("MAE must be finite and nonnegative")
	}
	if math.IsNaN(metrics.P90Coverage) || metrics.P90Coverage < 0 || metrics.P90Coverage > 1 {
		return errors.New("p90_coverage must be between 0 and 1")
	}
	if metrics.TrainingDays < 1 || metrics.CalibrationDays < 1 || metrics.TestDays < 1 {
		return errors.New("training_days, calibration_days and test_days must be positive")
	}
	return nil
}

func validMAE(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0
}

func plan(w http.ResponseWriter, r *http.Request) {
	var body scenarioPayload
	if err := decodeJSON(http.MaxBytesReader(w, r.Body, maxJSONBytes), &body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body exceeds 1 MiB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	scenario, err := body.scenario()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid scenario: "+err.Error())
		return
	}
	result, err := planning.Solve(r.Context(), scenario)
	if errors.Is(err, planning.ErrInvalidScenario) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not calculate the schedule")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func decodeJSON(reader io.Reader, destination any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra json.RawMessage
	err := decoder.Decode(&extra)
	if err == nil {
		return errors.New("expected a single JSON value")
	}
	if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func method(expected string, handle http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != expected {
			w.Header().Set("Allow", expected)
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		handle(w, r)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
