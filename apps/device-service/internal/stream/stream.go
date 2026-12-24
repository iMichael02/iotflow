// Package stream connects the Device service to Kafka: telemetry in, commands out, command responses in.
package stream

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

// EnsureTopics creates the given topics if they do not exist yet.
func EnsureTopics(ctx context.Context, client *kgo.Client, topics ...string) error {
	responses, err := kadm.NewClient(client).CreateTopics(ctx, 1, -1, nil, topics...)
	if err != nil {
		return err
	}
	for _, response := range responses {
		if response.Err != nil && !errors.Is(response.Err, kerr.TopicAlreadyExists) {
			return response.Err
		}
	}
	return nil
}

// TelemetryConsumerOptions configure a client for ConsumeTelemetry: a consumer group that starts at the oldest
// retained event, commits only when told to, and holds rebalances until the fetched readings are stored.
func TelemetryConsumerOptions(topic, groupID string) []kgo.Opt {
	return []kgo.Opt{kgo.ConsumerGroup(groupID), kgo.ConsumeTopics(topic), kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart())}
}

// Saver stores twin readings.
type Saver interface {
	Save(ctx context.Context, reading twin.Reading) error
}

// ConsumeTelemetry keeps the twins up to date until ctx ends.
//
// Offsets are committed only after every reading fetched before them is stored, so a reading is never lost: after
// a crash it is delivered again, which is harmless because Save ignores readings that are not newer. A failed
// store is retried until it succeeds, so an outage pauses consumption instead of skipping readings.
// The client must be created with TelemetryConsumerOptions.
func ConsumeTelemetry(ctx context.Context, client *kgo.Client, store Saver) {
	// Leaving the group on Close waits for a rebalance, which a blocked poll would hold up forever.
	defer client.AllowRebalance()
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Error("fetch failed", "topic", topic, "partition", partition, "error", err)
		})

		stored := true
		fetches.EachRecord(func(record *kgo.Record) {
			if stored {
				stored = save(ctx, store, record)
			}
		})
		if stored {
			if err := client.CommitUncommittedOffsets(ctx); err != nil {
				slog.Error("commit failed; the readings will be delivered again", "error", err)
			}
		}
		client.AllowRebalance()
	}
}

// save stores one record's reading, retrying until it succeeds. It returns false only if ctx ends first.
func save(ctx context.Context, store Saver, record *kgo.Record) bool {
	reading, err := twin.ParseEvent(record.Value)
	if err != nil {
		slog.Warn("skipping invalid event", "partition", record.Partition, "offset", record.Offset, "error", err)
		return true
	}
	for {
		err := store.Save(ctx, reading)
		if err == nil {
			return true
		}
		slog.Error("failed to store reading; retrying", "device", reading.DeviceID, "error", err)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
}

// ProducerOptions configure the client a Publisher uses. Commands are not compressed: the gateway reads them with
// KafkaJS, which cannot decode franz-go's default codec (Snappy).
func ProducerOptions() []kgo.Opt {
	return []kgo.Opt{kgo.ProducerBatchCompression(kgo.NoCompression())}
}

// Publisher produces commands to the command topic, keyed by device so each device's commands stay in order.
type Publisher struct {
	Client *kgo.Client
	Topic  string
}

func (p Publisher) Publish(ctx context.Context, deviceID string, message []byte) error {
	return p.Client.ProduceSync(ctx, &kgo.Record{Topic: p.Topic, Key: []byte(deviceID), Value: message}).FirstErr()
}

// ConsumeResponses hands every command response to handle until ctx ends. The client should read without a
// consumer group, so every instance of the service sees every response and picks out its own commands.
func ConsumeResponses(ctx context.Context, client *kgo.Client, handle func([]byte)) {
	for {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		fetches.EachError(func(topic string, partition int32, err error) {
			slog.Error("fetch failed", "topic", topic, "partition", partition, "error", err)
		})
		fetches.EachRecord(func(record *kgo.Record) { handle(record.Value) })
	}
}
