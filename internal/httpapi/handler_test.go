package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"peakshift/internal/planning"
)

const testScenario = `{"site_limit_kw":3,"slots":[{"start":"2026-12-01T00:00:00Z","base_load_kw":1.2,"tariff_cents_per_kwh":10}],"vehicles":[{"id":"EV-01","arrival_slot":0,"departure_slot":1,"energy_wh":500,"max_kw":3}]}`

const testForecast = `{"model":"test","mae_kw":1,"baseline_mae_kw":2,"p90_coverage":0.9,"training_days":20,"calibration_days":5,"test_days":5}`

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	seed := `{"scenario":` + testScenario + `,"forecast":` + testForecast + `}`
	web := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("PeakShift")}}
	handler, err := NewHandler(strings.NewReader(seed), web)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestDemoPlansThroughHTTP(t *testing.T) {
	handler := newTestHandler(t)
	demoReply := httptest.NewRecorder()
	handler.ServeHTTP(demoReply, httptest.NewRequest(http.MethodGet, "/api/demo", nil))
	if demoReply.Code != http.StatusOK {
		t.Fatalf("GET /api/demo returned %d: %s", demoReply.Code, demoReply.Body.String())
	}
	var example demo
	if err := json.Unmarshal(demoReply.Body.Bytes(), &example); err != nil {
		t.Fatal(err)
	}
	if example.Forecast.Model != "test" || example.Scenario.Slots[0].BaseLoadKW != 1.2 {
		t.Fatalf("demo returned unexpected values: %+v", example)
	}
	scenario, err := json.Marshal(example.Scenario)
	if err != nil {
		t.Fatal(err)
	}
	planReply := httptest.NewRecorder()
	handler.ServeHTTP(planReply, httptest.NewRequest(http.MethodPost, "/api/plan", strings.NewReader(string(scenario))))
	if planReply.Code != http.StatusOK {
		t.Fatalf("POST /api/plan returned %d: %s", planReply.Code, planReply.Body.String())
	}
	var result planning.Plan
	if err := json.Unmarshal(planReply.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.TotalCostMillicents != 2500 || result.DeliveredWh != 250 || result.UnmetWh != 250 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestPlanRejectsInvalidRequests(t *testing.T) {
	handler := newTestHandler(t)
	tests := []struct {
		name   string
		body   string
		status int
	}{
		{"unknown field", strings.Replace(testScenario, `"site_limit_kw":3`, `"site_limit_kw":3,"limit":3`, 1), http.StatusBadRequest},
		{"second value", testScenario + ` null`, http.StatusBadRequest},
		{"null building load", strings.Replace(testScenario, `"base_load_kw":1.2`, `"base_load_kw":null`, 1), http.StatusBadRequest},
		{"missing arrival", strings.Replace(testScenario, `"arrival_slot":0,`, "", 1), http.StatusBadRequest},
		{"energy fails quantum", strings.Replace(testScenario, `"energy_wh":500`, `"energy_wh":501`, 1), http.StatusBadRequest},
		{"body too large", testScenario + strings.Repeat(" ", maxJSONBytes), http.StatusRequestEntityTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/plan", strings.NewReader(test.body)))
			if response.Code != test.status {
				t.Fatalf("got %d: %s, want %d", response.Code, response.Body.String(), test.status)
			}
			var problem map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || problem["error"] == "" {
				t.Fatalf("expected JSON with error, got %s", response.Body.String())
			}
		})
	}
}
