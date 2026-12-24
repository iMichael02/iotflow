package api

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	devicev1 "github.com/iMichael02/iotflow/packages/proto/gen/go/iotflow/device/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	"github.com/iMichael02/iotflow/apps/device-service/internal/command"
	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

var recordedAt = time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC)

type fakeTwins map[string]twin.Reading

func (f fakeTwins) Get(_ context.Context, id string) (twin.Reading, error) {
	if r, ok := f[id]; ok {
		return r, nil
	}
	return twin.Reading{}, twin.ErrNotFound
}

func (f fakeTwins) List(_ context.Context, after string, limit int) ([]twin.Reading, error) {
	var out []twin.Reading
	for _, id := range []string{"a", "b", "c", "door-1", "meter-1", "motion-1", "th-1"} {
		if r, ok := f[id]; ok && id > after && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

type fakeCommands struct {
	result command.Result
	err    error
	sent   []string
}

func (f *fakeCommands) Send(_ context.Context, deviceID, deviceType string, cmd command.SetPower) (command.Result, error) {
	f.sent = append(f.sent, deviceID+"/"+deviceType)
	return f.result, f.err
}

func device(id string, deviceType twin.DeviceType, state string) twin.Reading {
	return twin.Reading{DeviceID: id, DeviceType: deviceType, RecordedAt: recordedAt,
		ReceivedAt: recordedAt.Add(time.Second), State: json.RawMessage(state)}
}

func client(t *testing.T, twins fakeTwins, commands *fakeCommands) devicev1.DeviceServiceClient {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	devicev1.RegisterDeviceServiceServer(server, New(twins, commands))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return devicev1.NewDeviceServiceClient(conn)
}

func TestGetDeviceReturnsTheStateOfEveryDeviceType(t *testing.T) {
	twins := fakeTwins{
		"th-1":     device("th-1", twin.TemperatureHumidity, `{"temperature":21.5,"humidity":40}`),
		"motion-1": device("motion-1", twin.Motion, `{"detected":true}`),
		"door-1":   device("door-1", twin.Door, `{"state":"closed"}`),
		"meter-1":  device("meter-1", twin.PowerMeter, `{"voltage":230,"current":0.5,"watts":115}`),
	}
	cases := map[string]*devicev1.Device{
		"th-1": {DeviceType: devicev1.DeviceType_DEVICE_TYPE_TEMPERATURE_HUMIDITY,
			State: &devicev1.Device_TemperatureHumidity{TemperatureHumidity: &devicev1.TemperatureHumidityState{Temperature: 21.5, Humidity: 40}}},
		"motion-1": {DeviceType: devicev1.DeviceType_DEVICE_TYPE_MOTION,
			State: &devicev1.Device_Motion{Motion: &devicev1.MotionState{Detected: true}}},
		"door-1": {DeviceType: devicev1.DeviceType_DEVICE_TYPE_DOOR,
			State: &devicev1.Device_Door{Door: &devicev1.DoorState{Position: devicev1.DoorPosition_DOOR_POSITION_CLOSED}}},
		"meter-1": {DeviceType: devicev1.DeviceType_DEVICE_TYPE_POWER_METER,
			State: &devicev1.Device_PowerMeter{PowerMeter: &devicev1.PowerMeterState{Voltage: 230, Current: 0.5, Watts: 115}}},
	}
	api := client(t, twins, &fakeCommands{})

	for id, want := range cases {
		t.Run(id, func(t *testing.T) {
			got, err := api.GetDevice(context.Background(), &devicev1.GetDeviceRequest{DeviceId: id})
			if err != nil {
				t.Fatal(err)
			}
			device := got.GetDevice()
			if device.GetDeviceId() != id || !device.GetRecordedAt().AsTime().Equal(recordedAt) ||
				!device.GetReceivedAt().AsTime().Equal(recordedAt.Add(time.Second)) {
				t.Errorf("device = %v", device)
			}
			device.DeviceId, device.RecordedAt, device.ReceivedAt = "", nil, nil
			if !proto.Equal(device, want) {
				t.Errorf("got %v, want %v", device, want)
			}
		})
	}
}

func TestGetDeviceReturnsNotFoundForAnUnknownDevice(t *testing.T) {
	_, err := client(t, fakeTwins{}, &fakeCommands{}).GetDevice(context.Background(), &devicev1.GetDeviceRequest{DeviceId: "x"})

	if status.Code(err) != codes.NotFound {
		t.Errorf("err = %v, want NotFound", err)
	}
}

func TestListDevicesPagesThroughAllDevices(t *testing.T) {
	twins := fakeTwins{}
	for _, id := range []string{"a", "b", "c"} {
		twins[id] = device(id, twin.Motion, `{"detected":false}`)
	}
	api := client(t, twins, &fakeCommands{})

	first, err := api.ListDevices(context.Background(), &devicev1.ListDevicesRequest{PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	second, err := api.ListDevices(context.Background(), &devicev1.ListDevicesRequest{PageSize: 2, PageToken: first.GetNextPageToken()})
	if err != nil {
		t.Fatal(err)
	}

	if len(first.GetDevices()) != 2 || first.GetNextPageToken() == "" {
		t.Errorf("first page = %v", first)
	}
	if len(second.GetDevices()) != 1 || second.GetDevices()[0].GetDeviceId() != "c" || second.GetNextPageToken() != "" {
		t.Errorf("second page = %v", second)
	}
}

func TestListDevicesRejectsANegativePageSize(t *testing.T) {
	_, err := client(t, fakeTwins{}, &fakeCommands{}).ListDevices(context.Background(), &devicev1.ListDevicesRequest{PageSize: -1})

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

func TestSendCommandReturnsTheDevicesAnswer(t *testing.T) {
	commands := &fakeCommands{result: command.Result{CommandID: "c-1", Status: command.Failed, Message: "relay stuck",
		RespondedAt: recordedAt}}
	api := client(t, fakeTwins{"door-1": device("door-1", twin.Door, `{"state":"open"}`)}, commands)

	got, err := api.SendCommand(context.Background(), &devicev1.SendCommandRequest{DeviceId: "door-1",
		Command: &devicev1.SendCommandRequest_SetPower{SetPower: &devicev1.SetPower{On: false}}})

	if err != nil || got.GetCommandId() != "c-1" || got.GetStatus() != devicev1.CommandStatus_COMMAND_STATUS_FAILED ||
		got.GetMessage() != "relay stuck" || !got.GetRespondedAt().AsTime().Equal(recordedAt) {
		t.Errorf("got %v, err %v", got, err)
	}
	if commands.sent[0] != "door-1/door" {
		t.Errorf("sent %v", commands.sent)
	}
}

func TestSendCommandErrors(t *testing.T) {
	setPower := &devicev1.SendCommandRequest_SetPower{SetPower: &devicev1.SetPower{}}
	twins := fakeTwins{"door-1": device("door-1", twin.Door, `{"state":"open"}`)}
	cases := []struct {
		name    string
		request *devicev1.SendCommandRequest
		err     error
		want    codes.Code
	}{
		{"unknown device", &devicev1.SendCommandRequest{DeviceId: "x", Command: setPower}, nil, codes.NotFound},
		{"no command", &devicev1.SendCommandRequest{DeviceId: "door-1"}, nil, codes.InvalidArgument},
		{"device does not answer", &devicev1.SendCommandRequest{DeviceId: "door-1", Command: setPower}, command.ErrTimeout, codes.DeadlineExceeded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := client(t, twins, &fakeCommands{err: c.err}).SendCommand(context.Background(), c.request)
			if status.Code(err) != c.want {
				t.Errorf("err = %v, want %s", err, c.want)
			}
		})
	}
}
