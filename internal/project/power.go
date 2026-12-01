package project

import (
	"fmt"
	"math"
	"strconv"
	"z-mapflow/internal/models"
)

const (
	MinSleepTimeoutMs           = 1000
	MaxSleepTimeoutMs           = 86400000
	DefaultDongleSleepTimeoutMs = 3600000
)

// A USB receiver must not inherit deep sleep from battery-powered halves.
// Explicit target settings are persisted in the existing project/build format.
func DonglePowerConfig(p models.Project, target models.Target) map[string]string {
	if target.Kind != "dongle" {
		return nil
	}
	config := map[string]string{"CONFIG_ZMK_SLEEP": "n"}
	for _, arg := range TargetSettings(p, target.ID).CMakeArgs {
		parts := cmakeArg.FindStringSubmatch(arg)
		if len(parts) > 0 && parts[1] == "CONFIG_ZMK_SLEEP" {
			config[parts[1]] = parts[2]
		}
	}
	if config["CONFIG_ZMK_SLEEP"] == "y" {
		config["CONFIG_ZMK_IDLE_SLEEP_TIMEOUT"] = strconv.Itoa(DefaultDongleSleepTimeoutMs)
		for _, arg := range TargetSettings(p, target.ID).CMakeArgs {
			parts := cmakeArg.FindStringSubmatch(arg)
			if len(parts) > 0 && parts[1] == "CONFIG_ZMK_IDLE_SLEEP_TIMEOUT" {
				config[parts[1]] = parts[2]
			}
		}
	}
	return config
}

// SleepTimeoutMilliseconds keeps the UI unit independent from the existing
// project format and CONFIG_ZMK_IDLE_SLEEP_TIMEOUT, both of which use ms.
func SleepTimeoutMilliseconds(minutes float64) (int, error) {
	milliseconds := math.Round(minutes * 60000)
	if math.IsNaN(milliseconds) || math.IsInf(milliseconds, 0) || milliseconds < MinSleepTimeoutMs || milliseconds > MaxSleepTimeoutMs {
		return 0, fmt.Errorf("Use a sleep timeout between 1 second and 24 hours.")
	}
	return int(milliseconds), nil
}
