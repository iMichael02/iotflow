package stream

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

const topic = "iotflow.telemetry"

// fakeStore records saved readings and fails the first failures calls.
type fakeStore struct {
	mu       sync.Mutex
	failures int
	saved    []string
}

func (s *fakeStore) Save(_ context.Context, r twin.Reading) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failures > 0 {
		s.failures--
		return errors.New("database down")
	}
	s.saved = append(s.saved, r.DeviceID)
	return nil
}

func (s *fakeStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.saved)
}

func event(deviceID string) []byte {
	return fmt.Appendf(nil, `{"deviceId":%q,"deviceType":"motion","recordedAt":"2026-11-03T08:00:00.000Z",
		"receivedAt":"2026-11-03T08:00:00.100Z","topic":"t","data":{"detected":true}}`, deviceID)
}

func cluster(t *testing.T, messages ...[]byte) []string {
	t.Helper()
	c, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(1, topic))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	producer, err := kgo.NewClient(kgo.SeedBrokers(c.ListenAddrs()...))
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()
	for _, m := range messages {
		if err := producer.ProduceSync(context.Background(), &kgo.Record{Topic: topic, Value: m}).FirstErr(); err != nil {
			t.Fatal(err)
		}
	}
	return c.ListenAddrs()
}

func consumer(t *testing.T, brokers []string) *kgo.Client {
	t.Helper()
	client, err := kgo.NewClient(append(TelemetryConsumerOptions(topic, "twin"), kgo.SeedBrokers(brokers...))...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func committed(t *testing.T, brokers []string) int64 {
	t.Helper()
	admin, err := kgo.NewClient(kgo.SeedBrokers(brokers...))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	offsets, err := kadm.NewClient(admin).FetchOffsets(context.Background(), "twin")
	if err != nil {
		t.Fatal(err)
	}
	offset, _ := offsets.Lookup(topic, 0)
	return offset.At
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestConsumeTelemetryStoresReadingsAndCommitsAfterThem(t *testing.T) {
	brokers := cluster(t, event("a"), []byte("not json"), event("b"))
	store := &fakeStore{}
	client := consumer(t, brokers)
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ConsumeTelemetry(ctx, client, store)

	eventually(t, "both readings", func() bool { return store.count() == 2 })
	eventually(t, "the commit", func() bool { return committed(t, brokers) == 3 })
}

func TestConsumeTelemetryRetriesAFailedStoreInsteadOfSkippingIt(t *testing.T) {
	brokers := cluster(t, event("a"))
	store := &fakeStore{failures: 1}
	client := consumer(t, brokers)
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ConsumeTelemetry(ctx, client, store)

	eventually(t, "the retried reading", func() bool { return store.count() == 1 })
}

func TestConsumeTelemetryLetsTheClientCloseOnShutdown(t *testing.T) {
	brokers := cluster(t, event("a"))
	store := &fakeStore{}
	client := consumer(t, brokers)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() { ConsumeTelemetry(ctx, client, store); close(done) }()
	eventually(t, "the reading", func() bool { return store.count() == 1 })
	cancel()
	<-done

	closed := make(chan struct{})
	go func() { client.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("client.Close is still waiting to leave the consumer group")
	}
}

// The gateway reads commands with KafkaJS, which cannot decode Snappy, franz-go's default.
func TestCommandsAreProducedUncompressed(t *testing.T) {
	brokers := cluster(t)
	producer, err := kgo.NewClient(append(ProducerOptions(), kgo.SeedBrokers(brokers...))...)
	if err != nil {
		t.Fatal(err)
	}
	defer producer.Close()
	// Full size: franz-go leaves a batch uncompressed when compressing would not shrink it.
	command := []byte(`{"commandId":"ad995ffe-2bca-4e80-a796-2fdfb7203221","deviceId":"sim-temp-humidity-001",` +
		`"deviceType":"temperature_humidity","command":"set_power","params":{"on":false},` +
		`"issuedAt":"2026-12-24T12:34:50.719Z","expiresAt":"2026-12-24T12:34:53.719Z"}`)
	if err := (Publisher{Client: producer, Topic: topic}).Publish(context.Background(), "d", command); err != nil {
		t.Fatal(err)
	}

	reader, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	record := reader.PollFetches(ctx).Records()[0]

	if codec := record.Attrs.CompressionType(); codec != 0 {
		t.Errorf("compression codec = %d, want 0 (none)", codec)
	}
}
