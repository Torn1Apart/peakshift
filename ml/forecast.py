import argparse
import json
import math
import os
import random
import tempfile
from dataclasses import dataclass
from datetime import date, datetime, time, timedelta, timezone
from pathlib import Path
from typing import Sequence


SLOTS_PER_DAY = 96
WARMUP_DAYS = 7
TRAINING_DAYS = 112
CALIBRATION_DAYS = 21
TEST_DAYS = 28
DEMO_DAY = date(2026, 12, 1)
LOCAL_TIME = timezone(timedelta(hours=5))
TARGET_COVERAGE = 0.90
RIDGE_PENALTY = 4.0


@dataclass(frozen=True)
class LoadDay:
    day: date
    forecast_temperature: float
    measured_kw: tuple[float, ...]


@dataclass(frozen=True)
class RidgeModel:
    centers: tuple[float, ...]
    scales: tuple[float, ...]
    average_load: float
    weights: tuple[float, ...]

    def predict(self, row: Sequence[float]) -> float:
        correction = sum(
            weight * (value - center) / scale
            for weight, value, center, scale in zip(
                self.weights, row, self.centers, self.scales
            )
        )
        return max(0.0, self.average_load + correction)


def weather_forecast(day: date) -> float:
    seasonal = math.cos(math.tau * (day.timetuple().tm_yday - 194) / 365.25)
    rng = random.Random(423_583 + day.toordinal())
    return 12 + 16 * seasonal + rng.gauss(0, 3.5)


def work_profile(hour: float) -> float:
    morning = 1 / (1 + math.exp(-1.4 * (hour - 7.0)))
    evening = 1 / (1 + math.exp(1.3 * (hour - 18.0)))
    return morning * evening


def generate_history(end: date) -> list[LoadDay]:
    count = WARMUP_DAYS + TRAINING_DAYS + CALIBRATION_DAYS + TEST_DAYS
    first = end - timedelta(days=count)
    rng = random.Random(273_461)
    days = []
    for offset in range(count):
        day = first + timedelta(days=offset)
        forecast_temp = weather_forecast(day)
        measured_temp = forecast_temp + rng.gauss(0, 1.6)
        heating = max(0, 13 - measured_temp)
        cooling = max(0, measured_temp - 20)
        weekday = day.weekday()
        operations = 0.36 if weekday >= 5 else 0.89 if weekday == 4 else 1.0
        daily_variation = rng.gauss(0, 1.2)
        drift = 0.0
        loads = []
        for slot in range(SLOTS_PER_DAY):
            hour = slot / 4
            working = work_profile(hour)
            drift = 0.65 * drift + rng.gauss(0, 0.8)
            load = (
                22.0
                + 3 * math.cos(math.tau * (hour - 12) / 24)
                + 39 * operations * working
                + heating * (0.5 + 0.48 * working)
                + cooling * (0.28 + 0.7 * working)
                + daily_variation
                + drift
            )
            loads.append(round(max(0.0, load), 3))
        days.append(LoadDay(day, forecast_temp, tuple(loads)))
    return days


def features(
    day: date, temperature: float, recent: Sequence[LoadDay], slot: int
) -> tuple[float, ...]:
    hour = slot / 4
    angle = math.tau * hour / 24
    work = work_profile(hour)
    weekend = float(day.weekday() >= 5)
    friday = float(day.weekday() == 4)
    heating = max(0.0, 13 - temperature)
    cooling = max(0.0, temperature - 20)
    return (
        math.sin(angle), math.cos(angle), work,
        weekend * work, friday * work, heating, cooling,
        heating * work, cooling * work,
        recent[-1].measured_kw[slot], recent[-7].measured_kw[slot],
    )


def fit_model(rows: Sequence[Sequence[float]], targets: Sequence[float]) -> RidgeModel:
    columns = list(zip(*rows))
    count = len(rows)
    centers = tuple(sum(column) / count for column in columns)
    scales = tuple(
        math.sqrt(sum((value - center) ** 2 for value in column) / count) or 1.0
        for column, center in zip(columns, centers)
    )
    standardized = [
        [(value - center) / scale for value in column]
        for column, center, scale in zip(columns, centers, scales)
    ]
    average_load = sum(targets) / count
    centered_targets = [target - average_load for target in targets]
    size = len(columns)
    # Cholesky factorization of (XᵀX + λI), which is positive definite for λ > 0.
    lower = [[0.0] * size for _ in range(size)]
    for i in range(size):
        for j in range(i + 1):
            dot = sum(a * b for a, b in zip(standardized[i], standardized[j]))
            previous = sum(lower[i][k] * lower[j][k] for k in range(j))
            if i == j:
                lower[i][j] = math.sqrt(dot + RIDGE_PENALTY - previous)
            else:
                lower[i][j] = (dot - previous) / lower[j][j]
    projected = [
        sum(value * target for value, target in zip(column, centered_targets))
        for column in standardized
    ]
    transformed = [0.0] * size
    for i in range(size):
        previous = sum(lower[i][j] * transformed[j] for j in range(i))
        transformed[i] = (projected[i] - previous) / lower[i][i]
    weights = [0.0] * size
    for i in reversed(range(size)):
        following = sum(lower[j][i] * weights[j] for j in range(i + 1, size))
        weights[i] = (transformed[i] - following) / lower[i][i]
    return RidgeModel(centers, scales, average_load, tuple(weights))


def rows_for_day(timeline: Sequence[LoadDay], index: int) -> list[tuple[float, ...]]:
    day = timeline[index]
    past = timeline[index - WARMUP_DAYS:index]
    return [
        features(day.day, day.forecast_temperature, past, slot)
        for slot in range(SLOTS_PER_DAY)
    ]


def upper_margin(residuals: Sequence[float]) -> float:
    ordered = sorted(residuals)
    position = min(len(ordered), math.ceil((len(ordered) + 1) * TARGET_COVERAGE))
    return ordered[position - 1]


def train_and_measure(timeline: Sequence[LoadDay]) -> tuple[RidgeModel, float, dict]:
    train_end = WARMUP_DAYS + TRAINING_DAYS
    calibration_end = train_end + CALIBRATION_DAYS
    training_rows = []
    training_targets = []
    for index in range(WARMUP_DAYS, train_end):
        training_rows.extend(rows_for_day(timeline, index))
        training_targets.extend(timeline[index].measured_kw)
    model = fit_model(training_rows, training_targets)

    calibration_errors = []
    for index in range(train_end, calibration_end):
        calibration_errors.extend(
            observed - model.predict(row)
            for observed, row in zip(timeline[index].measured_kw, rows_for_day(timeline, index))
        )
    margin = upper_margin(calibration_errors)

    point_error = 0.0
    baseline_error = 0.0
    covered = 0
    count = 0
    for index in range(calibration_end, len(timeline)):
        same_slot_last_week = timeline[index - 7].measured_kw
        for observed, baseline, row in zip(
            timeline[index].measured_kw, same_slot_last_week, rows_for_day(timeline, index)
        ):
            prediction = model.predict(row)
            point_error += abs(observed - prediction)
            baseline_error += abs(observed - baseline)
            covered += int(observed <= prediction + margin)
            count += 1
    metrics = {
        "model": "Ridge regression",
        "mae_kw": round(point_error / count, 4),
        "baseline_mae_kw": round(baseline_error / count, 4),
        "p90_coverage": round(covered / count, 4),
        "training_days": TRAINING_DAYS,
        "calibration_days": CALIBRATION_DAYS,
        "test_days": TEST_DAYS,
    }
    return model, margin, metrics


def tariff_for_slot(slot: int) -> int:
    hour = slot / 4
    if hour < 6 or hour >= 22:
        return 11
    if 10.5 <= hour < 15:
        return 15
    if 17 <= hour < 21:
        return 37
    return 24


def demo_fleet() -> list[dict]:
    sessions = (
        (0, 28, 22000, 11), (0, 28, 25000, 11), (14, 38, 29000, 11),
        (26, 52, 27000, 11), (29, 52, 32000, 11), (30, 58, 36000, 11),
        (39, 63, 23500, 11), (55, 77, 26000, 11), (64, 88, 31500, 11),
        (72, 96, 38000, 11),
    )
    return [
        {
            "id": f"EV-{index:02}",
            "arrival_slot": arrival,
            "departure_slot": departure,
            "energy_wh": energy,
            "max_kw": power,
        }
        for index, (arrival, departure, energy, power) in enumerate(sessions, start=1)
    ]


def build_demo(day: date = DEMO_DAY) -> dict:
    timeline = generate_history(day)
    model, margin, metrics = train_and_measure(timeline)
    midnight = datetime.combine(day, time.min, LOCAL_TIME)
    temperature = weather_forecast(day)
    past = timeline[-WARMUP_DAYS:]
    slots = []
    for slot in range(SLOTS_PER_DAY):
        start = midnight + timedelta(minutes=15 * slot)
        prediction = model.predict(features(day, temperature, past, slot))
        conservative = math.ceil(max(0.0, prediction + margin) * 100) / 100
        slots.append({
            "start": start.isoformat(),
            "base_load_kw": conservative,
            "tariff_cents_per_kwh": tariff_for_slot(slot),
        })
    return {
        "scenario": {"site_limit_kw": 90, "slots": slots, "vehicles": demo_fleet()},
        "forecast": metrics,
    }


def write_demo(path: Path, demo: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temp_path = None
    try:
        with tempfile.NamedTemporaryFile(
            mode="w", encoding="utf-8", newline="\n", dir=path.parent, delete=False
        ) as output:
            temp_path = Path(output.name)
            json.dump(demo, output, indent=2, allow_nan=False)
            output.write("\n")
        os.replace(temp_path, path)
    finally:
        if temp_path is not None:
            temp_path.unlink(missing_ok=True)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=Path("data/demo.json"))
    args = parser.parse_args()
    demo = build_demo()
    try:
        write_demo(args.output, demo)
    except OSError as exc:
        parser.exit(1, f"Cannot write {args.output}: {exc}\n")
    metrics = demo["forecast"]
    print(
        f"Saved {args.output} | synthetic test MAE {metrics['mae_kw']:.2f} kW "
        f"vs {metrics['baseline_mae_kw']:.2f} kW seasonal naive | "
        f"upper-bound coverage {metrics['p90_coverage']:.1%}"
    )


if __name__ == "__main__":
    main()
