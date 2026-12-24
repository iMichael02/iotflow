package twin

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

// ErrNotFound means no reading has been stored for the device.
var ErrNotFound = errors.New("device not found")

// Store keeps one row per device in its own PostgreSQL schema, which the Device service owns.
type Store struct {
	pool   *pgxpool.Pool
	schema string
}

func NewStore(pool *pgxpool.Pool, schema string) *Store {
	return &Store{pool: pool, schema: schema}
}

// Migrate creates the schema if needed and applies any new migrations.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+pgx.Identifier{s.schema}.Sanitize()); err != nil {
		return fmt.Errorf("create schema: %w", err)
	}
	config := s.pool.Config().ConnConfig.Copy()
	config.RuntimeParams["search_path"] = s.schema
	db := stdlib.OpenDB(*config)
	defer db.Close()

	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	// The lock keeps two instances starting at once from applying the same migration twice.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, dir, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

// Save stores a reading unless the device already has one recorded at the same time or later, so a late or
// repeated event never replaces newer state.
func (s *Store) Save(ctx context.Context, r Reading) error {
	_, err := s.pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %[1]s.device_twins AS twin (device_id, device_type, state, recorded_at, received_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (device_id) DO UPDATE
		SET device_type = excluded.device_type, state = excluded.state, recorded_at = excluded.recorded_at,
		    received_at = excluded.received_at, updated_at = now()
		WHERE twin.recorded_at < excluded.recorded_at`, s.ident()),
		r.DeviceID, r.DeviceType, r.State, r.RecordedAt, r.ReceivedAt)
	return err
}

func (s *Store) Get(ctx context.Context, deviceID string) (Reading, error) {
	rows, err := s.query(ctx, "WHERE device_id = $1", deviceID)
	if err != nil {
		return Reading{}, err
	}
	if len(rows) == 0 {
		return Reading{}, ErrNotFound
	}
	return rows[0], nil
}

// List returns up to limit devices with an ID after the given one, ordered by ID.
func (s *Store) List(ctx context.Context, after string, limit int) ([]Reading, error) {
	return s.query(ctx, "WHERE device_id > $1 ORDER BY device_id LIMIT $2", after, limit)
}

func (s *Store) query(ctx context.Context, where string, args ...any) ([]Reading, error) {
	rows, err := s.pool.Query(ctx, fmt.Sprintf(
		"SELECT device_id, device_type, state, recorded_at, received_at FROM %s.device_twins %s", s.ident(), where),
		args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Reading, error) {
		var r Reading
		err := row.Scan(&r.DeviceID, &r.DeviceType, &r.State, &r.RecordedAt, &r.ReceivedAt)
		return r, err
	})
}

func (s *Store) ident() string { return pgx.Identifier{s.schema}.Sanitize() }
