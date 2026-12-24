package twin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// newStore connects to DEVICE_SERVICE_TEST_DATABASE_URL, or starts a throwaway PostgreSQL in Docker.
// Each test gets its own schema, so tests never see each other's rows.
func newStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	url := os.Getenv("DEVICE_SERVICE_TEST_DATABASE_URL")
	if url == "" {
		container, err := postgres.Run(ctx, "postgres:18", postgres.BasicWaitStrategies())
		if err != nil {
			t.Fatalf("start PostgreSQL (needs Docker, or set DEVICE_SERVICE_TEST_DATABASE_URL): %v", err)
		}
		t.Cleanup(func() { _ = container.Terminate(context.Background()) })
		if url, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
			t.Fatal(err)
		}
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	schema := fmt.Sprintf("device_service_test_%d", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	store := NewStore(pool, schema)
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return store
}

func reading(deviceID string, recordedAt string, temperature float64) Reading {
	at, _ := ParseTimestamp(recordedAt)
	state, _ := json.Marshal(map[string]float64{"temperature": temperature, "humidity": 50})
	return Reading{DeviceID: deviceID, DeviceType: TemperatureHumidity, RecordedAt: at, ReceivedAt: at.Add(time.Second), State: state}
}

func temperatureOf(t *testing.T, store *Store, deviceID string) float64 {
	t.Helper()
	twin, err := store.Get(context.Background(), deviceID)
	if err != nil {
		t.Fatal(err)
	}
	var state struct{ Temperature float64 }
	if err := json.Unmarshal(twin.State, &state); err != nil {
		t.Fatal(err)
	}
	return state.Temperature
}

func TestStoreKeepsTheNewestReading(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()

	for _, r := range []Reading{
		reading("d1", "2026-11-03T08:00:00.000Z", 20),
		reading("d1", "2026-11-03T08:00:02.000Z", 22),
		reading("d1", "2026-11-03T08:00:01.000Z", 21), // late
		reading("d1", "2026-11-03T08:00:02.000Z", 99), // same time again: a duplicate, not newer
	} {
		if err := store.Save(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	if got := temperatureOf(t, store, "d1"); got != 22 {
		t.Errorf("temperature = %v, want 22", got)
	}
}

func TestStoreGetReturnsNotFoundForAnUnknownDevice(t *testing.T) {
	if _, err := newStore(t).Get(context.Background(), "nobody"); err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestStoreListsDevicesInPages(t *testing.T) {
	store := newStore(t)
	ctx := context.Background()
	for _, id := range []string{"c", "a", "b"} {
		if err := store.Save(ctx, reading(id, "2026-11-03T08:00:00.000Z", 20)); err != nil {
			t.Fatal(err)
		}
	}

	first, err := store.List(ctx, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	rest, err := store.List(ctx, first[len(first)-1].DeviceID, 2)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, twin := range append(first, rest...) {
		ids = append(ids, twin.DeviceID)
	}
	if fmt.Sprint(ids) != "[a b c]" || len(first) != 2 {
		t.Errorf("pages = %v then %v", first, rest)
	}
}

func TestStoreMigrateIsRepeatable(t *testing.T) {
	store := newStore(t)
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
}
