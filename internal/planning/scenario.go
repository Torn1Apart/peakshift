package planning

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	SlotDuration  = 15 * time.Minute
	BlockEnergyWh = 250
	MaxSlots      = 96
	MaxVehicles   = 128
)

type Scenario struct {
	SiteLimitKW int       `json:"site_limit_kw"`
	Slots       []Slot    `json:"slots"`
	Vehicles    []Vehicle `json:"vehicles"`
}

type Slot struct {
	Start             string  `json:"start"`
	BaseLoadKW        float64 `json:"base_load_kw"`
	TariffCentsPerKWh int     `json:"tariff_cents_per_kwh"`
}

type Vehicle struct {
	ID            string `json:"id"`
	ArrivalSlot   int    `json:"arrival_slot"`
	DepartureSlot int    `json:"departure_slot"`
	EnergyWh      int    `json:"energy_wh"`
	MaxKW         int    `json:"max_kw"`
}

func (scenario Scenario) Validate() error {
	if scenario.SiteLimitKW < 1 || scenario.SiteLimitKW > 10_000 {
		return fmt.Errorf("site_limit_kw must be between 1 and 10000")
	}
	if len(scenario.Slots) < 1 || len(scenario.Slots) > MaxSlots {
		return fmt.Errorf("slots must contain 1 to %d entries", MaxSlots)
	}
	if len(scenario.Vehicles) > MaxVehicles {
		return fmt.Errorf("vehicles must contain no more than %d entries", MaxVehicles)
	}
	var previous time.Time
	for index, slot := range scenario.Slots {
		start, err := time.Parse(time.RFC3339, slot.Start)
		if err != nil {
			return fmt.Errorf("slots[%d].start must be an RFC3339 timestamp", index)
		}
		if index > 0 && start.Sub(previous) != SlotDuration {
			return fmt.Errorf("slots[%d].start must be 15 minutes after the previous slot", index)
		}
		previous = start
		if math.IsNaN(slot.BaseLoadKW) || slot.BaseLoadKW < 0 || slot.BaseLoadKW > 100_000 {
			return fmt.Errorf("slots[%d].base_load_kw must be between 0 and 100000", index)
		}
		if slot.TariffCentsPerKWh < 0 || slot.TariffCentsPerKWh > 100_000 {
			return fmt.Errorf("slots[%d].tariff_cents_per_kwh must be between 0 and 100000", index)
		}
	}
	ids := make(map[string]struct{}, len(scenario.Vehicles))
	for index, vehicle := range scenario.Vehicles {
		if strings.TrimSpace(vehicle.ID) == "" || len(vehicle.ID) > 64 {
			return fmt.Errorf("vehicles[%d].id must be nonblank and at most 64 bytes", index)
		}
		if _, exists := ids[vehicle.ID]; exists {
			return fmt.Errorf("vehicles[%d].id duplicates %q", index, vehicle.ID)
		}
		ids[vehicle.ID] = struct{}{}
		if vehicle.ArrivalSlot < 0 || vehicle.ArrivalSlot >= vehicle.DepartureSlot || vehicle.DepartureSlot > len(scenario.Slots) {
			return fmt.Errorf("vehicles[%d] requires 0 <= arrival_slot < departure_slot <= %d", index, len(scenario.Slots))
		}
		if vehicle.EnergyWh < BlockEnergyWh || vehicle.EnergyWh > 1_000_000 || vehicle.EnergyWh%BlockEnergyWh != 0 {
			return fmt.Errorf("vehicles[%d].energy_wh must be a multiple of %d between %d and 1000000", index, BlockEnergyWh, BlockEnergyWh)
		}
		if vehicle.MaxKW < 1 || vehicle.MaxKW > 1_000 {
			return fmt.Errorf("vehicles[%d].max_kw must be between 1 and 1000", index)
		}
	}
	return nil
}

func (scenario Scenario) availablePower(slot Slot) int {
	return max(0, int(math.Floor(float64(scenario.SiteLimitKW)-slot.BaseLoadKW)))
}
