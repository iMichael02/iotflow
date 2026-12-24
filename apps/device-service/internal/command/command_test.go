package command

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// fakeDevice answers each published command by handing a response back to the commander, or stays silent.
type fakeDevice struct {
	commander *Commander
	answer    func(cmd map[string]any) string
	published []map[string]any
}

func (d *fakeDevice) Publish(_ context.Context, deviceID string, message []byte) error {
	var cmd map[string]any
	if err := json.Unmarshal(message, &cmd); err != nil {
		return err
	}
	d.published = append(d.published, cmd)
	if d.answer != nil {
		go d.commander.HandleResponse([]byte(d.answer(cmd)))
	}
	return nil
}

func newCommander(timeout time.Duration, answer func(map[string]any) string) (*Commander, *fakeDevice) {
	device := &fakeDevice{answer: answer}
	device.commander = New(device, timeout)
	device.commander.now = func() time.Time { return time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC) }
	return device.commander, device
}

func respond(status string) func(map[string]any) string {
	return func(cmd map[string]any) string {
		return `{"commandId":"` + cmd["commandId"].(string) + `","deviceId":"` + cmd["deviceId"].(string) +
			`","result":{"status":"` + status + `","message":"done"},"respondedAt":"2026-11-03T08:00:01.000Z"}`
	}
}

func TestSendPublishesTheCommandContract(t *testing.T) {
	commander, device := newCommander(5*time.Second, respond("succeeded"))

	if _, err := commander.Send(context.Background(), "d1", "door", SetPower{On: false}); err != nil {
		t.Fatal(err)
	}

	cmd := device.published[0]
	if cmd["deviceId"] != "d1" || cmd["deviceType"] != "door" || cmd["command"] != "set_power" {
		t.Errorf("command = %v", cmd)
	}
	if params := cmd["params"].(map[string]any); params["on"] != false {
		t.Errorf("params = %v", params)
	}
	if cmd["issuedAt"] != "2026-11-03T08:00:00.000Z" || cmd["expiresAt"] != "2026-11-03T08:00:05.000Z" {
		t.Errorf("issuedAt/expiresAt = %v/%v", cmd["issuedAt"], cmd["expiresAt"])
	}
}

func TestSendReturnsTheDevicesAnswer(t *testing.T) {
	commander, _ := newCommander(5*time.Second, respond("failed"))

	result, err := commander.Send(context.Background(), "d1", "door", SetPower{On: true})

	if err != nil || result.Status != Failed || result.Message != "done" || result.CommandID == "" {
		t.Errorf("result = %+v, err = %v", result, err)
	}
	if want := time.Date(2026, 11, 3, 8, 0, 1, 0, time.UTC); !result.RespondedAt.Equal(want) {
		t.Errorf("respondedAt = %s", result.RespondedAt)
	}
}

func TestSendTimesOutWhenTheDeviceDoesNotAnswer(t *testing.T) {
	commander, _ := newCommander(50*time.Millisecond, nil)

	_, err := commander.Send(context.Background(), "d1", "door", SetPower{On: false})

	if !errors.Is(err, ErrTimeout) {
		t.Errorf("err = %v, want ErrTimeout", err)
	}
	if len(commander.pending) != 0 {
		t.Errorf("%d pending command(s) left behind", len(commander.pending))
	}
}

func TestSendIgnoresAnswersForOtherCommandsOrDevices(t *testing.T) {
	commander, _ := newCommander(100*time.Millisecond, func(cmd map[string]any) string {
		other := map[string]any{"commandId": cmd["commandId"], "deviceId": "someone-else"}
		return respond("succeeded")(other)
	})

	if _, err := commander.Send(context.Background(), "d1", "door", SetPower{On: false}); !errors.Is(err, ErrTimeout) {
		t.Errorf("err = %v, want ErrTimeout", err)
	}
	commander.HandleResponse([]byte(`not json`))
	commander.HandleResponse([]byte(respond("succeeded")(map[string]any{"commandId": "unknown", "deviceId": "d1"})))
}

func TestSendStopsWhenTheCallerGivesUp(t *testing.T) {
	commander, _ := newCommander(5*time.Second, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := commander.Send(ctx, "d1", "door", SetPower{On: false}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
