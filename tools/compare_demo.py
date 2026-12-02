import argparse
import json
import math
from urllib.error import URLError
from urllib.request import Request, urlopen


BLOCK_WH = 250


def immediate_charging(scenario):
    vehicles = sorted(
        scenario["vehicles"], key=lambda vehicle: (vehicle["departure_slot"], vehicle["id"])
    )
    remaining_wh = {vehicle["id"]: vehicle["energy_wh"] for vehicle in vehicles}
    cost_millicents = 0
    for index, slot in enumerate(scenario["slots"]):
        headroom_kw = max(0, math.floor(scenario["site_limit_kw"] - slot["base_load_kw"]))
        for vehicle in vehicles:
            if headroom_kw == 0:
                break
            if vehicle["arrival_slot"] <= index < vehicle["departure_slot"]:
                vehicle_id = vehicle["id"]
                charge_kw = min(headroom_kw, vehicle["max_kw"], remaining_wh[vehicle_id] // BLOCK_WH)
                energy_wh = charge_kw * BLOCK_WH
                remaining_wh[vehicle_id] -= energy_wh
                headroom_kw -= charge_kw
                cost_millicents += energy_wh * slot["tariff_cents_per_kwh"]
    return sum(remaining_wh.values()), cost_millicents


def request_json(url, payload=None):
    if payload is None:
        request = Request(url)
    else:
        body = json.dumps(payload).encode("utf-8")
        request = Request(url, data=body, headers={"Content-Type": "application/json"})
    with urlopen(request, timeout=10) as response:
        return json.load(response)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default="http://127.0.0.1:8090", help="PeakShift server URL")
    args = parser.parse_args()
    origin = args.url.rstrip("/")
    try:
        scenario = request_json(origin + "/api/demo")["scenario"]
        optimized = request_json(origin + "/api/plan", scenario)
    except (URLError, TimeoutError, ValueError) as error:
        parser.exit(1, f"PeakShift request failed: {error}\n")
    baseline_unmet_wh, baseline_cost = immediate_charging(scenario)
    optimized_unmet_wh = optimized["unmet_wh"]
    optimized_cost = optimized["total_cost_millicents"]
    print(f"Immediate: {baseline_unmet_wh / 1000:.2f} kWh unmet, {baseline_cost / 1000:.2f} cents")
    print(f"PeakShift: {optimized_unmet_wh / 1000:.2f} kWh unmet, {optimized_cost / 1000:.2f} cents")
    if baseline_unmet_wh == optimized_unmet_wh and baseline_cost:
        saving_percent = (baseline_cost - optimized_cost) / baseline_cost * 100
        print(f"Cost reduction at equal delivered energy: {saving_percent:.2f}%")


if __name__ == "__main__":
    main()
