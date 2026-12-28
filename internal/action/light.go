package action

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type DeviceType string

const Light DeviceType = "LIGHT"

type Duration time.Duration

func (d *Duration) UnmarshalText(text []byte) error {
	value, err := time.ParseDuration(string(text))
	if err != nil || value <= 0 {
		return fmt.Errorf("invalid positive duration %q", text)
	}
	*d = Duration(value)
	return nil
}

func (d Duration) or(fallback time.Duration) time.Duration {
	if d == 0 {
		return fallback
	}
	return time.Duration(d)
}

type Rule struct {
	Type     DeviceType `json:"type"`
	Device   string     `json:"device"`
	Payload  int        `json:"payload"`
	Cooldown Duration   `json:"cooldown"`
	Actions  []Action   `json:"actions"`
}

func (r Rule) topic() (string, error) {
	if r.Type != Light {
		return "", fmt.Errorf("unsupported device type %q", r.Type)
	}
	topic := r.Device + "002"
	if strings.TrimSpace(r.Device) == "" || len(topic) > 65535 || strings.ContainsAny(topic, "+#\x00") {
		return "", fmt.Errorf("invalid device %q", r.Device)
	}
	return topic, nil
}

// Brightness is the only routing field. Validate optional RGB and Kelvin
// fields before accepting a command that may trigger a power operation.
func brightness(payload []byte) int {
	if len(payload) > 24 {
		return 0
	}
	fields := strings.Split(string(payload), "#")
	if len(fields) < 2 || len(fields) > 4 || fields[0] != "on" {
		return 0
	}
	limits := [...]int{100, 16777215, 9000}
	level := 0
	for i, field := range fields[1:] {
		n, err := strconv.ParseUint(field, 10, 32)
		if err != nil || n > uint64(limits[i]) {
			return 0
		}
		if i == 0 {
			level = int(n)
		}
		if i == 2 && n < 2000 {
			return 0
		}
	}
	return level
}
