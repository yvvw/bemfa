package action

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type DeviceType string

const Curtain DeviceType = "CURTAIN"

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
	if r.Type != Curtain {
		return "", fmt.Errorf("unsupported device type %q", r.Type)
	}
	topic := r.Device + "009"
	if strings.TrimSpace(r.Device) == "" || len(topic) > 65535 || strings.ContainsAny(topic, "+#\x00") {
		return "", fmt.Errorf("invalid device %q", r.Device)
	}
	return topic, nil
}

// Only explicit opening percentages can trigger actions.
func opening(payload []byte) int {
	if len(payload) < 4 || len(payload) > 6 {
		return 0
	}
	value, ok := strings.CutPrefix(string(payload), "on#")
	if !ok || value[0] == '0' {
		return 0
	}
	n, err := strconv.ParseUint(value, 10, 8)
	if err != nil || n > 100 {
		return 0
	}
	return int(n)
}
