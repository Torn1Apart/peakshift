import json
import unittest
from dataclasses import replace
from datetime import datetime, timedelta
from pathlib import Path

from forecast import (
    CALIBRATION_DAYS,
    DEMO_DAY,
    SLOTS_PER_DAY,
    TRAINING_DAYS,
    WARMUP_DAYS,
    build_demo,
    generate_history,
    rows_for_day,
    train_and_measure,
)


class ForecastTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.history = generate_history(DEMO_DAY)

    def test_day_ahead_features_use_only_previous_observations(self):
        index = WARMUP_DAYS + 1
        modified = self.history[:index] + [
            replace(day, measured_kw=(999.0,) * SLOTS_PER_DAY)
            for day in self.history[index:]
        ]
        self.assertEqual(rows_for_day(self.history, index), rows_for_day(modified, index))
        actual = self.history[index - 1].measured_kw[0]
        self.assertEqual(rows_for_day(self.history, index)[0][-2], actual)

    def test_holdout_observations_cannot_change_model_or_margin(self):
        test_start = WARMUP_DAYS + TRAINING_DAYS + CALIBRATION_DAYS
        modified = self.history[:test_start] + [
            replace(day, measured_kw=(999.0,) * SLOTS_PER_DAY)
            for day in self.history[test_start:]
        ]
        model, margin, metrics = train_and_measure(self.history)
        changed_model, changed_margin, changed_metrics = train_and_measure(modified)
        self.assertEqual(model, changed_model)
        self.assertEqual(margin, changed_margin)
        self.assertNotEqual(metrics["mae_kw"], changed_metrics["mae_kw"])

    def test_checked_in_demo_matches_the_generator(self):
        fixture = Path(__file__).resolve().parents[1] / "data" / "demo.json"
        actual = build_demo()
        self.assertEqual(json.loads(fixture.read_text(encoding="utf-8")), actual)
        starts = [datetime.fromisoformat(slot["start"]) for slot in actual["scenario"]["slots"]]
        self.assertEqual(len(starts), SLOTS_PER_DAY)
        self.assertTrue(all(b - a == timedelta(minutes=15) for a, b in zip(starts, starts[1:])))


if __name__ == "__main__":
    unittest.main()
