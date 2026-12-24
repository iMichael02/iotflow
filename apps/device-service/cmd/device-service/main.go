// Command device-service serves the digital twin of every device over gRPC and sends commands to devices.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	devicev1 "github.com/iMichael02/iotflow/packages/proto/gen/go/iotflow/device/v1"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/iMichael02/iotflow/apps/device-service/internal/api"
	"github.com/iMichael02/iotflow/apps/device-service/internal/command"
	"github.com/iMichael02/iotflow/apps/device-service/internal/config"
	"github.com/iMichael02/iotflow/apps/device-service/internal/stream"
	"github.com/iMichael02/iotflow/apps/device-service/internal/twin"
)

func main() {
	if err := run(); err != nil {
		slog.Error("device service stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()
	store := twin.NewStore(pool, cfg.DatabaseSchema)
	if err := store.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	producer, err := kgo.NewClient(append(stream.ProducerOptions(), kgo.SeedBrokers(cfg.KafkaBrokers...))...)
	if err != nil {
		return err
	}
	defer producer.Close()
	if err := stream.EnsureTopics(ctx, producer, cfg.CommandTopic, cfg.CommandResponseTopic); err != nil {
		return fmt.Errorf("create Kafka topics: %w", err)
	}

	telemetry, err := kgo.NewClient(append(stream.TelemetryConsumerOptions(cfg.TelemetryTopic, cfg.GroupID),
		kgo.SeedBrokers(cfg.KafkaBrokers...))...)
	if err != nil {
		return err
	}
	defer telemetry.Close()

	// Responses produced from now on are read, however long the first fetch takes.
	responses, err := kgo.NewClient(kgo.SeedBrokers(cfg.KafkaBrokers...), kgo.ConsumeTopics(cfg.CommandResponseTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AfterMilli(time.Now().UnixMilli())))
	if err != nil {
		return err
	}
	defer responses.Close()

	commander := command.New(stream.Publisher{Client: producer, Topic: cfg.CommandTopic}, cfg.CommandTimeout)
	// The consumers must stop before their clients close, so run waits for them.
	var consumers sync.WaitGroup
	defer consumers.Wait()
	consumers.Go(func() { stream.ConsumeTelemetry(ctx, telemetry, store) })
	consumers.Go(func() { stream.ConsumeResponses(ctx, responses, commander.HandleResponse) })

	listener, err := net.Listen("tcp", cfg.GRPCAddress)
	if err != nil {
		return err
	}
	server := grpc.NewServer()
	devicev1.RegisterDeviceServiceServer(server, api.New(store, commander))
	healthv1.RegisterHealthServer(server, health.NewServer())
	reflection.Register(server)

	go func() {
		<-ctx.Done()
		slog.Info("shutting down")
		server.GracefulStop()
	}()
	slog.Info("device service ready", "grpc", listener.Addr().String(), "telemetry", cfg.TelemetryTopic,
		"commands", cfg.CommandTopic)
	err = server.Serve(listener)
	stop() // also ends the consumers when Serve fails on its own
	return err
}
