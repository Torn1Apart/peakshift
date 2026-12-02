package httpapi

import (
	"errors"
	"fmt"

	"peakshift/internal/planning"
)

type scenarioPayload struct {
	SiteLimitKW int              `json:"site_limit_kw"`
	Slots       []slotPayload    `json:"slots"`
	Vehicles    []vehiclePayload `json:"vehicles"`
}

type slotPayload struct {
	planning.Slot
	BaseLoadKW        *float64 `json:"base_load_kw"`
	TariffCentsPerKWh *int     `json:"tariff_cents_per_kwh"`
}

type vehiclePayload struct {
	planning.Vehicle
	ArrivalSlot *int `json:"arrival_slot"`
}

func (body scenarioPayload) scenario() (planning.Scenario, error) {
	if body.Vehicles == nil {
		return planning.Scenario{}, errors.New("vehicles must be an array")
	}
	result := planning.Scenario{
		SiteLimitKW: body.SiteLimitKW,
		Slots:       make([]planning.Slot, len(body.Slots)),
		Vehicles:    make([]planning.Vehicle, len(body.Vehicles)),
	}
	for index, slot := range body.Slots {
		if slot.BaseLoadKW == nil || slot.TariffCentsPerKWh == nil {
			return planning.Scenario{}, fmt.Errorf("slots[%d] requires base_load_kw and tariff_cents_per_kwh", index)
		}
		result.Slots[index] = planning.Slot{
			Start:             slot.Start,
			BaseLoadKW:        *slot.BaseLoadKW,
			TariffCentsPerKWh: *slot.TariffCentsPerKWh,
		}
	}
	for index, vehicle := range body.Vehicles {
		if vehicle.ArrivalSlot == nil {
			return planning.Scenario{}, fmt.Errorf("vehicles[%d].arrival_slot is required", index)
		}
		result.Vehicles[index] = vehicle.Vehicle
		result.Vehicles[index].ArrivalSlot = *vehicle.ArrivalSlot
	}
	return result, nil
}
