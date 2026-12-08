package view

import (
	"os"
	"time"
)

// MachineZone is the time zone that the machine is set to, whatever the TZ of
// the caller says, so that two callers write the same views. It is UTC when the
// machine does not say, as for Go when TZ is unset.
func MachineZone() *time.Location {
	content, err := os.ReadFile("/etc/localtime")
	if err == nil {
		if zone, err := time.LoadLocationFromTZData("Local", content); err == nil {
			return zone
		}
	}
	return time.UTC
}
