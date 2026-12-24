// Package config reads the Device service's settings from the environment, or a .env file in the working directory.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	GRPCAddress          string
	DatabaseURL          string
	DatabaseSchema       string
	KafkaBrokers         []string
	TelemetryTopic       string
	GroupID              string
	CommandTopic         string
	CommandResponseTopic string
	CommandTimeout       time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load() // optional; variables already set win

	timeoutMs, err := strconv.Atoi(get("COMMAND_TIMEOUT_MS", "10000"))
	if err != nil || timeoutMs <= 0 {
		return Config{}, fmt.Errorf("COMMAND_TIMEOUT_MS must be a positive number of milliseconds")
	}
	return Config{
		GRPCAddress:          get("GRPC_ADDRESS", ":50051"),
		DatabaseURL:          get("DATABASE_URL", "postgres://iotflow:iotflow_password@localhost:5432/iotflow"),
		DatabaseSchema:       get("DATABASE_SCHEMA", "device_service"),
		KafkaBrokers:         strings.Split(get("KAFKA_BROKERS", "localhost:9092"), ","),
		TelemetryTopic:       get("KAFKA_TOPIC", "iotflow.telemetry"),
		GroupID:              get("KAFKA_GROUP_ID", "iotflow-device-service"),
		CommandTopic:         get("KAFKA_COMMAND_TOPIC", "iotflow.commands"),
		CommandResponseTopic: get("KAFKA_COMMAND_RESPONSE_TOPIC", "iotflow.command-responses"),
		CommandTimeout:       time.Duration(timeoutMs) * time.Millisecond,
	}, nil
}

func get(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok && value != "" {
		return value
	}
	return fallback
}
