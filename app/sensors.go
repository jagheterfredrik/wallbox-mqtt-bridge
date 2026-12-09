package bridge

import (
	"fmt"
	"math"
	"strconv"

	"github.com/jagheterfredrik/wallbox-mqtt-bridge/app/ratelimit"
	"github.com/jagheterfredrik/wallbox-mqtt-bridge/app/wallbox"
)

const (
	minChargingCurrent      = 6
	defaultAvailableCurrent = 32
)

type Entity struct {
	Component string
	Getter    func() string
	Setter    func(string)
	RateLimit *ratelimit.DeltaRateLimit
	Config    map[string]string
}

func strToInt(val string) int {
	i, _ := strconv.Atoi(val)
	return i
}

// readingPayload formats a measurement for publishing. A missing reading
// returns "", which publishChanged skips, so Home Assistant keeps its last
// value instead of seeing 0 before the first telemetry event. An invalid one
// returns "None", which Home Assistant shows as unknown rather than as 0.
func readingPayload(v float64, state wallbox.ReadingState) string {
	switch state {
	case wallbox.ReadingMissing:
		return ""
	case wallbox.ReadingInvalid:
		return "None"
	}
	return fmt.Sprint(v)
}

// validPayload checks a command payload against the entity's own discovery
// config and returns it in the form the setter expects. Switches and locks
// accept only their on/off (lock/unlock) payloads. Numbers must parse and lie
// within min..max, using Home Assistant's defaults (1..100) when unset; a
// fractional value is rounded to the nearest integer.
func validPayload(e Entity, payload string) (string, bool) {
	switch e.Component {
	case "switch":
		return payload, payload == e.Config["payload_on"] || payload == e.Config["payload_off"]
	case "lock":
		return payload, payload == e.Config["payload_lock"] || payload == e.Config["payload_unlock"]
	case "number":
		lo, hi := 1.0, 100.0
		if v, ok := e.Config["min"]; ok {
			lo = strToFloat(v)
		}
		if v, ok := e.Config["max"]; ok {
			hi = strToFloat(v)
		}
		f, err := strconv.ParseFloat(payload, 64)
		f = math.Round(f)
		// Written as !(in range) so NaN is rejected too.
		if err != nil || !(f >= lo && f <= hi) {
			return payload, false
		}
		return strconv.Itoa(int(f)), true
	}
	return payload, true
}

func strToFloat(val string) float64 {
	f, _ := strconv.ParseFloat(val, 64)
	return f
}

// Some chargers report 0 for available current, which makes Home Assistant
// reject the discovery config because max < min.
func availableCurrentOrDefault(w *wallbox.Wallbox) int {
	v := w.AvailableCurrent()
	if v >= minChargingCurrent {
		return v
	}
	fmt.Println("Warning: reported available current", v, "is below minimum", minChargingCurrent, "- falling back to", defaultAvailableCurrent)
	return defaultAvailableCurrent
}

func getEntities(w *wallbox.Wallbox) map[string]Entity {
	return map[string]Entity{
		"added_energy": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.AddedEnergy()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 50),
			Config: map[string]string{
				"name":                        "Added energy",
				"device_class":                "energy",
				"unit_of_measurement":         "Wh",
				"state_class":                 "total_increasing",
				"suggested_display_precision": "1",
			},
		},
		"added_range": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.Data.SQL.AddedRange) },
			Config: map[string]string{
				"name":                        "Added range",
				"device_class":                "distance",
				"unit_of_measurement":         "km",
				"state_class":                 "total_increasing",
				"suggested_display_precision": "1",
				"icon":                        "mdi:map-marker-distance",
			},
		},
		"auto_lock": {
			Component: "switch",
			Setter:    func(val string) { w.SetAutoLock(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.AutoLock()) },
			Config: map[string]string{
				"name":            "Auto-lock",
				"payload_on":      "1",
				"payload_off":     "0",
				"icon":            "mdi:lock-clock",
				"entity_category": "config",
			},
		},
		"auto_lock_time": {
			Component: "number",
			Setter:    func(val string) { w.SetAutoLockTime(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.AutoLockTime()) },
			Config: map[string]string{
				"name":                "Auto-lock time",
				"min":                 "1",
				"max":                 "3600",
				"mode":                "box",
				"unit_of_measurement": "s",
				"device_class":        "duration",
				"entity_category":     "config",
			},
		},
		"cable_connected": {
			Component: "binary_sensor",
			Getter:    func() string { return fmt.Sprint(w.CableConnected()) },
			Config: map[string]string{
				"name":         "Cable connected",
				"payload_on":   "1",
				"payload_off":  "0",
				"icon":         "mdi:ev-plug-type1",
				"device_class": "plug",
			},
		},
		"charging_enable": {
			Component: "switch",
			Setter:    func(val string) { w.SetChargingEnable(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.ChargingEnable()) },
			Config: map[string]string{
				"name":        "Charging enable",
				"payload_on":  "1",
				"payload_off": "0",
				"icon":        "mdi:ev-station",
			},
		},
		"charging_power": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingPower()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Charging power",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_power_l1": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingPowerL1()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Charging power L1",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_power_l2": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingPowerL2()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Charging power L2",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_power_l3": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingPowerL3()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Charging power L3",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_current_l1": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingCurrentL1()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Charging current L1",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_current_l2": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingCurrentL2()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Charging current L2",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"charging_current_l3": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.ChargingCurrentL3()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Charging current L3",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"cumulative_added_energy": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.CumulativeAddedEnergy()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Cumulative added energy",
				"device_class":                "energy",
				"unit_of_measurement":         "Wh",
				"state_class":                 "total_increasing",
				"suggested_display_precision": "1",
			},
		},
		"halo_brightness": {
			Component: "number",
			Setter:    func(val string) { w.SetHaloBrightness(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.Data.SQL.HaloBrightness) },
			Config: map[string]string{
				"name":                "Halo Brightness",
				"command_topic":       "~/set",
				"min":                 "0",
				"max":                 "100",
				"icon":                "mdi:brightness-percent",
				"unit_of_measurement": "%",
				"entity_category":     "config",
			},
		},
		"lock": {
			Component: "lock",
			Setter:    func(val string) { w.SetLocked(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.Data.SQL.Lock) },
			Config: map[string]string{
				"name":           "Lock",
				"payload_lock":   "1",
				"payload_unlock": "0",
				"state_locked":   "1",
				"state_unlocked": "0",
				"command_topic":  "~/set",
			},
		},
		"max_charging_current": {
			Component: "number",
			Setter:    func(val string) { w.SetMaxChargingCurrent(strToInt(val)) },
			Getter:    func() string { return fmt.Sprint(w.MaxChargingCurrent()) },
			Config: map[string]string{
				"name":                "Max charging current",
				"command_topic":       "~/set",
				"min":                 fmt.Sprint(minChargingCurrent),
				"max":                 fmt.Sprint(availableCurrentOrDefault(w)),
				"unit_of_measurement": "A",
				"device_class":        "current",
				"entity_category":     "config",
			},
		},
		"status": {
			Component: "sensor",
			Getter:    w.EffectiveStatus,
			Config: map[string]string{
				"name": "Status",
				"icon": "mdi:information-outline",
			},
		},
		"temp_l1": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.TemperatureReading(0)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.5),
			Config: map[string]string{
				"name":                        "Temperature Line 1",
				"unit_of_measurement":         "°C",
				"device_class":                "temperature",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"temp_l2": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.TemperatureReading(1)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.5),
			Config: map[string]string{
				"name":                        "Temperature Line 2",
				"unit_of_measurement":         "°C",
				"device_class":                "temperature",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"temp_l3": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.TemperatureReading(2)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.5),
			Config: map[string]string{
				"name":                        "Temperature Line 3",
				"unit_of_measurement":         "°C",
				"device_class":                "temperature",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"voltage_l1": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.VoltageReading(0)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Voltage Line 1",
				"unit_of_measurement":         "V",
				"device_class":                "voltage",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"voltage_l2": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.VoltageReading(1)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Voltage Line 2",
				"unit_of_measurement":         "V",
				"device_class":                "voltage",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"voltage_l3": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.VoltageReading(2)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Voltage Line 3",
				"unit_of_measurement":         "V",
				"device_class":                "voltage",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
	}
}

func getPowerBoostEntities(w *wallbox.Wallbox) map[string]Entity {
	return map[string]Entity{
		"power_boost_power_l1": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostPowerL1()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Power Boost L1",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_power_l2": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostPowerL2()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Power Boost L2",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_power_l3": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostPowerL3()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 100),
			Config: map[string]string{
				"name":                        "Power Boost L3",
				"device_class":                "power",
				"unit_of_measurement":         "W",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_current_l1": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostCurrentL1()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Power Boost current L1",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_current_l2": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostCurrentL2()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Power Boost current L2",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_current_l3": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostCurrentL3()) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 0.2),
			Config: map[string]string{
				"name":                        "Power Boost current L3",
				"device_class":                "current",
				"unit_of_measurement":         "A",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
			},
		},
		"power_boost_voltage_l1": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.PowerBoostVoltageReading(0)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Power Boost voltage L1",
				"device_class":                "voltage",
				"unit_of_measurement":         "V",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"power_boost_voltage_l2": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.PowerBoostVoltageReading(1)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Power Boost voltage L2",
				"device_class":                "voltage",
				"unit_of_measurement":         "V",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"power_boost_voltage_l3": {
			Component: "sensor",
			Getter:    func() string { return readingPayload(w.PowerBoostVoltageReading(2)) },
			RateLimit: ratelimit.NewDeltaRateLimit(10, 2),
			Config: map[string]string{
				"name":                        "Power Boost voltage L3",
				"device_class":                "voltage",
				"unit_of_measurement":         "V",
				"state_class":                 "measurement",
				"suggested_display_precision": "1",
				"entity_category":             "diagnostic",
			},
		},
		"power_boost_meter_status": {
			Component: "sensor",
			Getter:    w.ExternalMeterStatus,
			Config: map[string]string{
				"name":            "Power Boost meter status",
				"icon":            "mdi:meter-electric",
				"entity_category": "diagnostic",
			},
		},
		"power_boost_cumulative_added_energy": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.PowerBoostCumulativeEnergy()) },
			Config: map[string]string{
				"name":                        "Power Boost cumulative energy",
				"device_class":                "energy",
				"unit_of_measurement":         "Wh",
				"state_class":                 "total_increasing",
				"suggested_display_precision": "1",
			},
		},
	}
}

func getDebugEntities(w *wallbox.Wallbox) map[string]Entity {
	return map[string]Entity{
		"control_pilot": {
			Component: "sensor",
			Getter:    w.ControlPilotStatus,
			Config: map[string]string{
				"name":            "Control pilot",
				"icon":            "mdi:car-connected",
				"entity_category": "diagnostic",
			},
		},
		"m2w_status": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.M2WStatus()) },
			Config: map[string]string{
				"name":            "M2W Status",
				"icon":            "mdi:state-machine",
				"entity_category": "diagnostic",
			},
		},
		"state_machine_state": {
			Component: "sensor",
			Getter:    w.StateMachineState,
			Config: map[string]string{
				"name":            "State machine",
				"icon":            "mdi:state-machine",
				"entity_category": "diagnostic",
			},
		},
		"s2_open": {
			Component: "sensor",
			Getter:    func() string { return fmt.Sprint(w.S2Open()) },
			Config: map[string]string{
				"name":            "S2 open",
				"icon":            "mdi:switch",
				"entity_category": "diagnostic",
			},
		},
	}
}
