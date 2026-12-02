# PeakShift

PeakShift plans a day of electric vehicle charging for a site with limited power and time-varying prices. A Python model forecasts building load and estimates headroom. A Go optimizer then schedules charging against arrival times, departure deadlines and energy requests.

## Technology stack

- **Go 1.23+** with the standard HTTP library and an in-repository minimum-cost flow solver
- **Python 3.9+** with standard-library ridge regression, evaluation and fixture generation
- **HTML**, **CSS** and browser **JavaScript** for an interactive dashboard

## Architecture

```mermaid
flowchart LR
    Python[Forecast and held-out evaluation] --> Demo[data/demo.json]
    Demo --> API[Go HTTP server]
    Browser[Scheduling dashboard] -->|Vehicle and site settings| API
    API --> Planner[Minimum-cost flow solver]
    Planner -->|Schedule and unmet energy| API
    API --> Browser
```

```text
cmd/peakshift/       server entry point and command-line flags
internal/httpapi/   API handlers and request validation
internal/planning/  planning model, solver, and tests
ml/                 forecast, evaluation, and deterministic fixture tests
data/               example scenario with a 96-slot forecast
web/                browser dashboard
tools/              baseline comparison against the running API
```

The optimizer allocates power in fifteen-minute slots. Each unit of flow represents 250 Wh. An edge exists only within the vehicle's availability window and charging limit, and each slot has a capacity based on forecast-based building headroom. The objective maximizes delivered energy, then minimizes tariff cost at that delivered quantity. The response includes per-vehicle shortfall for requests that cannot be fully served.

## Requirements and installation

Install Git and Go 1.23 or newer. Install Python 3.9 or newer to reproduce the forecast and baseline comparison. The bundled `data/demo.json` lets the web demo run with Go alone. The project uses the respective language standard libraries.

```powershell
git clone "REPOSITORY_URL" peakshift
cd peakshift
go build ./...
go run ./cmd/peakshift
```

Replace `REPOSITORY_URL` with the URL of the published repository. On Windows, [Start.cmd](Start.cmd) starts the same server from the project directory. Stop it with Ctrl+C.

## Configuration

Configuration is supplied by flags. No environment file or application credentials are required.

| Flag | Default | Purpose |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8090` | HTTP listen address. |
| `-demo` | `data/demo.json` | Scenario and forecast JSON file. |
| `-web` | `web` | Directory containing the static dashboard. |

## Usage

Open [the local dashboard](http://127.0.0.1:8090). Change the site power limit or a vehicle's departure time and recalculate to see the new schedule and any unmet energy. The API exposes the same operation.

```powershell
$origin = 'http://127.0.0.1:8090'
$demo = Invoke-RestMethod "$origin/api/demo"
$body = $demo.scenario | ConvertTo-Json -Depth 8
Invoke-RestMethod "$origin/api/plan" -Method Post -ContentType 'application/json' -Body $body |
    Select-Object delivered_wh, unmet_wh, total_cost_millicents
```

The bundled scenario reports `delivered_wh = 290000`, `unmet_wh = 0` and `total_cost_millicents = 5430500`. Run the live baseline comparison with `python tools/compare_demo.py` while the server is running.

## Results

The forecast is trained on **112 days** of seeded synthetic data with daily weather and quarter-hour building load, calibrated on the next **21 days**, and evaluated on the last **28 days**. The comparison baseline uses the same slot from the prior week. [Forecast implementation](ml/forecast.py)

| Recorded metric | Value |
| --- | ---: |
| Ridge regression mean absolute error | 1.61 kW |
| Prior-week baseline mean absolute error | 3.79 kW |
| Test intervals at or below the forecast upper estimate | 93.53% |
| Optimized example cost | 5,430.50 cents |
| Charge-on-arrival baseline cost | 6,267.00 cents |
| Lower cost at equal delivered energy in the 90 kW demo | 13.35% |

The experiment uses a synthetic fleet, building load and tariffs. The planning model assumes a connector for each vehicle and that charging power can change at fifteen-minute boundaries.

## Tests and reproduction

```powershell
go test ./...
python -m unittest discover -s ml -v
python ml/forecast.py --output data/demo.generated.json
```

The Go tests exercise planning constraints, rerouting to meet deadlines, infeasible demand and the HTTP endpoint. The Python tests check temporal leakage, fixture reproduction and holdout isolation. To use a regenerated fixture, start the server with `go run ./cmd/peakshift -demo data/demo.generated.json`.
