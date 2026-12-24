package twin

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type contractEvent struct {
	Name    string          `json:"name"`
	Message string          `json:"message"`
	Record  *map[string]any `json:"record"`
}

// The gateway verifies manifests and checksums before publishing, so the twin does not repeat those checks.
var gatewayOnlyChecks = []string{"manifest", "checksum", "integrity", "missing topic"}

func loadContract(t *testing.T) []contractEvent {
	t.Helper()
	raw, err := os.ReadFile("../../../../packages/shared/fixtures/silver-contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Events []contractEvent `json:"events"`
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	return contract.Events
}

func TestParseEventAcceptsEveryValidContractEvent(t *testing.T) {
	for _, event := range loadContract(t) {
		if event.Record == nil {
			continue
		}
		t.Run(event.Name, func(t *testing.T) {
			record := *event.Record
			reading, err := ParseEvent([]byte(event.Message))
			if err != nil {
				t.Fatalf("rejected: %v", err)
			}
			if reading.DeviceID != record["deviceId"] || string(reading.DeviceType) != record["deviceType"] {
				t.Errorf("got %s/%s", reading.DeviceID, reading.DeviceType)
			}
			assertSameInstant(t, reading.RecordedAt, record["timestamp"].(string))
			assertSameInstant(t, reading.ReceivedAt, record["receivedAt"].(string))

			var state map[string]any
			if err := json.Unmarshal(reading.State, &state); err != nil {
				t.Fatal(err)
			}
			for field, value := range state {
				if record[field] != value {
					t.Errorf("%s = %v, want %v", field, value, record[field])
				}
			}
			for _, field := range DeviceTypes[reading.DeviceType] {
				if _, ok := state[field]; !ok {
					t.Errorf("state is missing %s", field)
				}
			}
		})
	}
}

func TestParseEventRejectsInvalidContractEvents(t *testing.T) {
	for _, event := range loadContract(t) {
		if event.Record != nil || gatewayOnly(event.Name) {
			continue
		}
		t.Run(event.Name, func(t *testing.T) {
			if reading, err := ParseEvent([]byte(event.Message)); err == nil {
				t.Fatalf("accepted: %+v", reading)
			}
		})
	}
}

func TestParseEventKeepsOnlyTheDeviceTypesMeasurements(t *testing.T) {
	reading, err := ParseEvent([]byte(`{"deviceId":"d","deviceType":"door","recordedAt":"2026-11-03T08:00:00.000Z",
		"receivedAt":"2026-11-03T08:00:00.100Z","topic":"t","data":{"state":"open","extra":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(reading.State) != `{"state":"open"}` {
		t.Errorf("state = %s", reading.State)
	}
}

func gatewayOnly(name string) bool {
	for _, check := range gatewayOnlyChecks {
		if strings.Contains(name, check) {
			return true
		}
	}
	return false
}

func assertSameInstant(t *testing.T, got time.Time, want string) {
	t.Helper()
	expected, err := ParseTimestamp(want)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(expected) {
		t.Errorf("time = %s, want %s", got, want)
	}
}
