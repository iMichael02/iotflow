// Package command sends commands to devices and matches their answers to them.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

// ErrTimeout means the device did not answer before the command timeout.
var ErrTimeout = errors.New("device did not answer in time")

// SetPower switches a device on or off: the set_power command of the shared contract.
type SetPower struct {
	On bool `json:"on"`
}

// Status is how a device answered a command.
type Status string

const (
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
)

// Result is a device's answer to a command.
type Result struct {
	CommandID   string
	Status      Status
	Message     string
	RespondedAt time.Time
}

// Publisher delivers a command message towards the device (through Kafka and the gateway).
type Publisher interface {
	Publish(ctx context.Context, deviceID string, message []byte) error
}

// Commander sends commands and waits for their answers. Answers arrive through HandleResponse.
type Commander struct {
	publisher Publisher
	timeout   time.Duration
	now       func() time.Time

	mu      sync.Mutex
	pending map[string]pendingCommand
}

type pendingCommand struct {
	deviceID string
	answer   chan Result
}

func New(publisher Publisher, timeout time.Duration) *Commander {
	return &Commander{publisher: publisher, timeout: timeout, now: time.Now, pending: map[string]pendingCommand{}}
}

type message struct {
	CommandID  string   `json:"commandId"`
	DeviceID   string   `json:"deviceId"`
	DeviceType string   `json:"deviceType"`
	Command    string   `json:"command"`
	Params     SetPower `json:"params"`
	IssuedAt   string   `json:"issuedAt"`
	ExpiresAt  string   `json:"expiresAt"`
}

const timestampLayout = "2006-01-02T15:04:05.000Z"

// Send publishes the command and waits for the device's answer, until the command timeout or ctx ends.
//
// The command expires when Send stops waiting, so the gateway and the device drop it if it arrives later.
func (c *Commander) Send(ctx context.Context, deviceID, deviceType string, cmd SetPower) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	issuedAt := c.now().UTC()
	expiresAt := issuedAt.Add(c.timeout)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(expiresAt) {
		expiresAt = deadline
	}
	id := uuid.NewString()
	body, err := json.Marshal(message{
		CommandID: id, DeviceID: deviceID, DeviceType: deviceType, Command: "set_power", Params: cmd,
		IssuedAt: issuedAt.Format(timestampLayout), ExpiresAt: expiresAt.UTC().Format(timestampLayout),
	})
	if err != nil {
		return Result{}, err
	}

	answer := make(chan Result, 1)
	c.mu.Lock()
	c.pending[id] = pendingCommand{deviceID: deviceID, answer: answer}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	if err := c.publisher.Publish(ctx, deviceID, body); err != nil {
		return Result{}, err
	}

	select {
	case result := <-answer:
		return result, nil
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Result{}, ErrTimeout
		}
		return Result{}, ctx.Err()
	}
}

type response struct {
	CommandID string `json:"commandId"`
	DeviceID  string `json:"deviceId"`
	Result    struct {
		Status  Status `json:"status"`
		Message string `json:"message"`
	} `json:"result"`
	RespondedAt string `json:"respondedAt"`
}

// HandleResponse delivers a command response from the response topic to the Send waiting for it.
// Responses to commands this instance did not send, or from another device, are ignored.
func (c *Commander) HandleResponse(raw []byte) {
	var r response
	if err := json.Unmarshal(raw, &r); err != nil {
		slog.Warn("skipping invalid command response", "error", err)
		return
	}
	respondedAt, err := twin.ParseTimestamp(r.RespondedAt)
	if err != nil {
		slog.Warn("skipping invalid command response", "commandId", r.CommandID, "error", err)
		return
	}
	c.mu.Lock()
	waiting, ok := c.pending[r.CommandID]
	c.mu.Unlock()
	if !ok || waiting.deviceID != r.DeviceID {
		return
	}
	select {
	case waiting.answer <- Result{CommandID: r.CommandID, Status: r.Result.Status, Message: r.Result.Message,
		RespondedAt: respondedAt}:
	default: // already answered
	}
}
