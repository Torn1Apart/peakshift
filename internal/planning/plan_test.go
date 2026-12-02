package planning

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestSolveReroutesFlexibleVehicleBeforeUrgentDeparture(t *testing.T) {
	scenario := Scenario{
		SiteLimitKW: 1,
		Slots: []Slot{
			{Start: "2026-12-01T00:00:00+05:00", TariffCentsPerKWh: 10},
			{Start: "2026-12-01T00:15:00+05:00", TariffCentsPerKWh: 12},
			{Start: "2026-12-01T00:30:00+05:00", TariffCentsPerKWh: 100},
		},
		Vehicles: []Vehicle{
			{ID: "flexible", DepartureSlot: 3, EnergyWh: 250, MaxKW: 1},
			{ID: "urgent", DepartureSlot: 1, EnergyWh: 250, MaxKW: 1},
		},
	}
	plan, err := Solve(context.Background(), scenario)
	if err != nil {
		t.Fatal(err)
	}
	if plan.DeliveredWh != 500 || plan.UnmetWh != 0 || plan.TotalCostMillicents != 5500 {
		t.Fatalf("got %+v, want 500 Wh delivered, 0 Wh unmet and 5500 millicents", plan)
	}
	want := [][]Assignment{{{VehicleID: "urgent", KW: 1}}, {{VehicleID: "flexible", KW: 1}}, {}}
	for index, slot := range plan.Slots {
		if !reflect.DeepEqual(slot.Assignments, want[index]) {
			t.Errorf("slot %d assignments %+v, want %+v", index, slot.Assignments, want[index])
		}
	}
}

func TestSolveRespectsRoundedHeadroomAndReportsShortfall(t *testing.T) {
	scenario := Scenario{
		SiteLimitKW: 2,
		Slots: []Slot{
			{Start: "2026-12-01T00:00:00+05:00", BaseLoadKW: 1.1, TariffCentsPerKWh: 5},
			{Start: "2026-12-01T00:15:00+05:00", BaseLoadKW: 0.4, TariffCentsPerKWh: 40},
			{Start: "2026-12-01T00:30:00+05:00", BaseLoadKW: 2.5, TariffCentsPerKWh: 1},
		},
		Vehicles: []Vehicle{{ID: "fleet-01", DepartureSlot: 3, EnergyWh: 1000, MaxKW: 11}},
	}
	plan, err := Solve(context.Background(), scenario)
	if err != nil {
		t.Fatal(err)
	}
	if plan.DeliveredWh != 250 || plan.UnmetWh != 750 || plan.TotalCostMillicents != 10000 {
		t.Fatalf("unexpected totals: %+v", plan)
	}
	for index, capacityKW := range []int{0, 1, 0} {
		if slot := plan.Slots[index]; slot.CapacityKW != capacityKW || slot.ChargingKW != capacityKW {
			t.Errorf("slot %d = %+v, want %d kW capacity and charging", index, slot, capacityKW)
		}
	}
	if want := (VehicleDelivery{ID: "fleet-01", DeliveredWh: 250, UnmetWh: 750}); plan.Vehicles[0] != want {
		t.Errorf("vehicle result %+v, want %+v", plan.Vehicles[0], want)
	}
}

func TestSolveHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Solve(ctx, Scenario{SiteLimitKW: 1, Slots: []Slot{{Start: "2026-12-01T00:00:00Z"}}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}
