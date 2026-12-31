package nvml

import (
	"slices"
	"testing"
)

func TestLimitNames(t *testing.T) {
	if got := LimitNames(ReasonIdle); got != nil {
		t.Errorf("idle is no limit: %v", got)
	}
	if got := LimitNames(ReasonPowerCap | ReasonHWThermal | ReasonIdle | 0x100); !slices.Equal(got, []string{"sw_power_cap", "hw_thermal_slowdown"}) {
		t.Errorf("got %v", got)
	}
}
