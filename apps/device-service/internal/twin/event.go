// Package twin keeps the digital twin of each device: its newest reading, built from the telemetry stream.
package twin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
)

// DeviceType is a device type of the shared contract (packages/shared/src/registry.ts).
type DeviceType string

const (
	TemperatureHumidity DeviceType = "temperature_humidity"
	Motion              DeviceType = "motion"
	Door                DeviceType = "door"
	PowerMeter          DeviceType = "power_meter"
)

// DeviceTypes lists the measurements each device type reports (DeviceSchemas in packages/shared).
var DeviceTypes = map[DeviceType][]string{
	TemperatureHumidity: {"temperature", "humidity"},
	Motion:              {"detected"},
	Door:                {"state"},
	PowerMeter:          {"voltage", "current", "watts"},
}

// Reading is one telemetry event as the twin stores it. State holds the device type's measurements as JSON.
type Reading struct {
	DeviceID   string
	DeviceType DeviceType
	RecordedAt time.Time
	ReceivedAt time.Time
	State      json.RawMessage
}

type event struct {
	DeviceID   string                     `json:"deviceId"`
	DeviceType DeviceType                 `json:"deviceType"`
	RecordedAt string                     `json:"recordedAt"`
	ReceivedAt string                     `json:"receivedAt"`
	Data       map[string]json.RawMessage `json:"data"`
}

// ParseEvent reads a gateway event from the telemetry topic.
//
// The gateway has already verified the event's manifest and checksum. This checks what the twin relies on: the
// device, both timestamps, and every measurement of the device type, by the same rules as the shared contract.
func ParseEvent(message []byte) (Reading, error) {
	var e event
	if err := json.Unmarshal(message, &e); err != nil {
		return Reading{}, fmt.Errorf("event is not a valid JSON object: %w", err)
	}
	if e.DeviceID == "" {
		return Reading{}, errors.New("missing deviceId")
	}
	fields, ok := DeviceTypes[e.DeviceType]
	if !ok {
		return Reading{}, fmt.Errorf("unsupported device type: %q", e.DeviceType)
	}
	recordedAt, err := ParseTimestamp(e.RecordedAt)
	if err != nil {
		return Reading{}, fmt.Errorf("recordedAt: %w", err)
	}
	receivedAt, err := ParseTimestamp(e.ReceivedAt)
	if err != nil {
		return Reading{}, fmt.Errorf("receivedAt: %w", err)
	}

	state := make(map[string]any, len(fields))
	for _, field := range fields {
		value, err := measurement(e.DeviceType, field, e.Data[field])
		if err != nil {
			return Reading{}, err
		}
		state[field] = value
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return Reading{}, err
	}
	return Reading{DeviceID: e.DeviceID, DeviceType: e.DeviceType, RecordedAt: recordedAt, ReceivedAt: receivedAt,
		State: encoded}, nil
}

func measurement(deviceType DeviceType, field string, raw json.RawMessage) (any, error) {
	invalid := fmt.Errorf("invalid or missing measurement for %s: %s", deviceType, field)
	if raw == nil || bytes.Equal(raw, []byte("null")) {
		return nil, invalid
	}
	switch field {
	case "detected":
		var value bool
		if json.Unmarshal(raw, &value) != nil {
			return nil, invalid
		}
		return value, nil
	case "state":
		var value string
		if json.Unmarshal(raw, &value) != nil || (value != "open" && value != "closed") {
			return nil, invalid
		}
		return value, nil
	default:
		var value float64
		if json.Unmarshal(raw, &value) != nil || math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, invalid
		}
		if (field == "humidity" && (value < 0 || value > 100)) ||
			(deviceType == PowerMeter && value < 0) {
			return nil, invalid
		}
		return value, nil
	}
}

// ParseTimestamp accepts the contract's datetimes: UTC ("Z"), seconds and fractions optional.
func ParseTimestamp(value string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02T15:04:05.999999999Z", "2006-01-02T15:04Z"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("not an ISO 8601 UTC datetime: %q", value)
}
