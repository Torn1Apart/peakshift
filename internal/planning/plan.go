package planning

import (
	"context"
	"errors"
	"fmt"
)

var ErrInvalidScenario = errors.New("invalid scenario")

type Plan struct {
	DeliveredWh         int               `json:"delivered_wh"`
	UnmetWh             int               `json:"unmet_wh"`
	TotalCostMillicents int64             `json:"total_cost_millicents"`
	Slots               []SlotPlan        `json:"slots"`
	Vehicles            []VehicleDelivery `json:"vehicles"`
}

type SlotPlan struct {
	Slot
	CapacityKW  int          `json:"capacity_kw"`
	ChargingKW  int          `json:"charging_kw"`
	Assignments []Assignment `json:"assignments"`
}

type Assignment struct {
	VehicleID string `json:"vehicle_id"`
	KW        int    `json:"kw"`
}

type VehicleDelivery struct {
	ID          string `json:"id"`
	DeliveredWh int    `json:"delivered_wh"`
	UnmetWh     int    `json:"unmet_wh"`
}

func Solve(ctx context.Context, scenario Scenario) (Plan, error) {
	if err := scenario.Validate(); err != nil {
		return Plan{}, fmt.Errorf("%w: %s", ErrInvalidScenario, err)
	}
	const source = 0
	const firstVehicleNode = 1
	firstSlotNode := firstVehicleNode + len(scenario.Vehicles)
	sink := firstSlotNode + len(scenario.Slots)
	graph := make(flowGraph, sink+1)
	plan := Plan{
		Slots:    make([]SlotPlan, len(scenario.Slots)),
		Vehicles: make([]VehicleDelivery, len(scenario.Vehicles)),
	}
	for index, slot := range scenario.Slots {
		capacityKW := scenario.availablePower(slot)
		plan.Slots[index] = SlotPlan{Slot: slot, CapacityKW: capacityKW, Assignments: []Assignment{}}
		graph.addEdge(firstSlotNode+index, sink, capacityKW, slot.TariffCentsPerKWh)
	}

	for index, vehicle := range scenario.Vehicles {
		node := firstVehicleNode + index
		graph.addEdge(source, node, vehicle.EnergyWh/BlockEnergyWh, 0)
		for slotIndex := vehicle.ArrivalSlot; slotIndex < vehicle.DepartureSlot; slotIndex++ {
			graph.addEdge(node, firstSlotNode+slotIndex, vehicle.MaxKW, 0)
		}
	}
	if err := graph.minCostMaxFlow(ctx, source, sink); err != nil {
		return Plan{}, err
	}

	for index, vehicle := range scenario.Vehicles {
		delivery := VehicleDelivery{ID: vehicle.ID, UnmetWh: vehicle.EnergyWh}
		for _, edge := range graph[firstVehicleNode+index] {
			if edge.to < firstSlotNode || edge.to >= sink {
				continue
			}
			assignedKW := graph[edge.to][edge.reverse].remaining
			if assignedKW == 0 {
				continue
			}
			slot := &plan.Slots[edge.to-firstSlotNode]
			slot.ChargingKW += assignedKW
			slot.Assignments = append(slot.Assignments, Assignment{VehicleID: vehicle.ID, KW: assignedKW})
			energyWh := assignedKW * BlockEnergyWh
			plan.TotalCostMillicents += int64(energyWh) * int64(slot.TariffCentsPerKWh)
			delivery.DeliveredWh += energyWh
			delivery.UnmetWh -= energyWh
		}
		plan.Vehicles[index] = delivery
		plan.DeliveredWh += delivery.DeliveredWh
		plan.UnmetWh += delivery.UnmetWh
	}
	return plan, nil
}
