// Package api serves the Device service's gRPC API (packages/proto/iotflow/device/v1/device.proto).
package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	devicev1 "github.com/iMichael02/iotflow/packages/proto/gen/go/iotflow/device/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/iMichael02/iotflow/apps/device-service/internal/command"
	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

const (
	defaultPageSize = 50
	maxPageSize     = 500
)

// Twins reads digital twins.
type Twins interface {
	Get(ctx context.Context, deviceID string) (twin.Reading, error)
	List(ctx context.Context, after string, limit int) ([]twin.Reading, error)
}

// Commands sends commands to devices.
type Commands interface {
	Send(ctx context.Context, deviceID, deviceType string, cmd command.SetPower) (command.Result, error)
}

type Server struct {
	devicev1.UnimplementedDeviceServiceServer
	twins    Twins
	commands Commands
}

func New(twins Twins, commands Commands) *Server {
	return &Server{twins: twins, commands: commands}
}

func (s *Server) ListDevices(ctx context.Context, req *devicev1.ListDevicesRequest) (*devicev1.ListDevicesResponse, error) {
	size := int(req.GetPageSize())
	switch {
	case size < 0:
		return nil, status.Error(codes.InvalidArgument, "page_size must not be negative")
	case size == 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}
	after, err := base64.RawURLEncoding.DecodeString(req.GetPageToken())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid page_token")
	}

	// One extra row tells whether another page follows.
	readings, err := s.twins.List(ctx, string(after), size+1)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list devices: %v", err)
	}
	response := &devicev1.ListDevicesResponse{}
	if len(readings) > size {
		readings = readings[:size]
		response.NextPageToken = base64.RawURLEncoding.EncodeToString([]byte(readings[size-1].DeviceID))
	}
	for _, reading := range readings {
		device, err := toDevice(reading)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "device %s: %v", reading.DeviceID, err)
		}
		response.Devices = append(response.Devices, device)
	}
	return response, nil
}

func (s *Server) GetDevice(ctx context.Context, req *devicev1.GetDeviceRequest) (*devicev1.GetDeviceResponse, error) {
	reading, err := s.get(ctx, req.GetDeviceId())
	if err != nil {
		return nil, err
	}
	device, err := toDevice(reading)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "device %s: %v", reading.DeviceID, err)
	}
	return &devicev1.GetDeviceResponse{Device: device}, nil
}

func (s *Server) SendCommand(ctx context.Context, req *devicev1.SendCommandRequest) (*devicev1.SendCommandResponse, error) {
	setPower := req.GetSetPower()
	if setPower == nil {
		return nil, status.Error(codes.InvalidArgument, "a command must be set")
	}
	reading, err := s.get(ctx, req.GetDeviceId())
	if err != nil {
		return nil, err
	}

	result, err := s.commands.Send(ctx, reading.DeviceID, string(reading.DeviceType), command.SetPower{On: setPower.GetOn()})
	switch {
	case errors.Is(err, command.ErrTimeout):
		return nil, status.Errorf(codes.DeadlineExceeded, "device %s did not answer in time", reading.DeviceID)
	case errors.Is(err, context.Canceled):
		return nil, status.Error(codes.Canceled, "request canceled")
	case err != nil:
		return nil, status.Errorf(codes.Unavailable, "send command: %v", err)
	}

	response := &devicev1.SendCommandResponse{CommandId: result.CommandID, Message: result.Message,
		RespondedAt: timestamppb.New(result.RespondedAt), Status: devicev1.CommandStatus_COMMAND_STATUS_FAILED}
	if result.Status == command.Succeeded {
		response.Status = devicev1.CommandStatus_COMMAND_STATUS_SUCCEEDED
	}
	return response, nil
}

func (s *Server) get(ctx context.Context, deviceID string) (twin.Reading, error) {
	reading, err := s.twins.Get(ctx, deviceID)
	switch {
	case errors.Is(err, twin.ErrNotFound):
		return twin.Reading{}, status.Errorf(codes.NotFound, "no telemetry received from device %q", deviceID)
	case err != nil:
		return twin.Reading{}, status.Errorf(codes.Internal, "get device: %v", err)
	}
	return reading, nil
}

func toDevice(r twin.Reading) (*devicev1.Device, error) {
	device := &devicev1.Device{DeviceId: r.DeviceID, RecordedAt: timestamppb.New(r.RecordedAt),
		ReceivedAt: timestamppb.New(r.ReceivedAt)}

	switch r.DeviceType {
	case twin.TemperatureHumidity:
		state := &devicev1.TemperatureHumidityState{}
		device.DeviceType, device.State = devicev1.DeviceType_DEVICE_TYPE_TEMPERATURE_HUMIDITY,
			&devicev1.Device_TemperatureHumidity{TemperatureHumidity: state}
		return device, json.Unmarshal(r.State, state)
	case twin.Motion:
		state := &devicev1.MotionState{}
		device.DeviceType, device.State = devicev1.DeviceType_DEVICE_TYPE_MOTION, &devicev1.Device_Motion{Motion: state}
		return device, json.Unmarshal(r.State, state)
	case twin.PowerMeter:
		state := &devicev1.PowerMeterState{}
		device.DeviceType, device.State = devicev1.DeviceType_DEVICE_TYPE_POWER_METER,
			&devicev1.Device_PowerMeter{PowerMeter: state}
		return device, json.Unmarshal(r.State, state)
	case twin.Door:
		var door struct{ State string }
		if err := json.Unmarshal(r.State, &door); err != nil {
			return nil, err
		}
		position := devicev1.DoorPosition_DOOR_POSITION_CLOSED
		if door.State == "open" {
			position = devicev1.DoorPosition_DOOR_POSITION_OPEN
		}
		device.DeviceType, device.State = devicev1.DeviceType_DEVICE_TYPE_DOOR,
			&devicev1.Device_Door{Door: &devicev1.DoorState{Position: position}}
		return device, nil
	}
	return nil, fmt.Errorf("unsupported device type %q", r.DeviceType)
}
