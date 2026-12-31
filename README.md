# IoTFlow

IoTFlow is a robust, scalable IoT data processing environment built on a **Medallion Architecture** and a **Manifest-based self-describing data strategy**.

The project facilitates the routing of high-frequency sensor streams through **Kafka** into **S3-compatible storage (MinIO)**, enabling both real-time alerting and deep historical analysis.

## 🏗 Architecture

The project implements a **Medallion Architecture** to manage data quality and structure across three distinct layers:

- **Bronze (Raw):** Landing zone for raw, ingested sensor streams directly from the source.
- **Silver (Validated/Cleaned):** Data that has been parsed, validated against manifests, and cleaned of inconsistencies.

- **Gold (Aggregated/Business-ready):** Highly refined, aggregated, and feature-rich datasets prepared for analytical workloads and alerting.

### System Architecture

Status legend: `[built]` exists in the repo today, `[partial]` started, `[planned]` not started.

```text
                         INTERNET
                             │
                             ▼
                      ┌──────────────┐
                      │ React Client │  [planned]
                      └──────┬───────┘
                             │
                          GraphQL
                             │
                             ▼
                  ┌─────────────────────┐
                  │ GraphQL BFF / API   │
                  │ TypeScript          │  [planned]
                  └──────────┬──────────┘
                             │
                   ┌─────────┼─────────┐
                   │         │         │
                  gRPC      gRPC      gRPC
                   │         │         │
                   ▼         ▼         ▼
              Device       Alert    Analytics
              Service      Service   Service
                Go           Go      Python
             [built]      [planned]  [planned]

────────────────────────────────────────────────────────

                             ▲
                             │
                           Kafka  [built]
                             │
          ┌──────────────────┼──────────────────┐
          │                  │                  │
          ▼                  ▼                  ▼

     IoT Gateway       Stream Processor     Data Pipeline
     TypeScript        Java (Spring Boot)   Python
     [built]           [built]              [partial]
          ▲
          │
         MQTT
          │
          ▼
   Device Simulator [built]
   ESP32 hardware   [planned]

────────────────────────────────────────────────────────

 Storage (Medallion layers)

   Gateway ──► Bronze  (MinIO)      [built]   raw { manifest, payload }
   Gateway ──► PostgreSQL           [built]   devices + parsed telemetry
   Gateway ──► Kafka ──► Alerting   [built]   hot path, threshold alerts (T-04)
   Gateway ──► Kafka ──► Device Service ──► PostgreSQL   [built]   digital twin: latest state per device (T-05)
   Device Service ──► Kafka ──► Gateway ──► MQTT ──► device, and back   [built]   commands (T-05)
   Gateway ──► Kafka ──► Stream Processor ──► Silver (MinIO, Parquet)   [built] validated, normalized (T-07, T-08)
   Silver ──► Data Pipeline ──► Gold (MinIO, Parquet)   [built] hourly aggregates per device (T-10)
```

| Component | Location | Status |
| --- | --- | --- |
| IoT Gateway (MQTT to Bronze and PostgreSQL, manifest validation) | `apps/gateway` | Built |
| Device Simulator (temperature/humidity over MQTT, answers commands) | `devices/simulator` | Built |
| Shared data contracts and manifest | `packages/shared` | Built |
| Stream Processor (Bronze to Silver, Java and Spring Boot) | `apps/stream-processor` | Built (T-07, T-08) |
| Hot-path Alerting (Kafka consumer, threshold rules, console/webhook notifiers) | `apps/alerting` | Built (T-04) |
| Kafka, MinIO, Mosquitto, PostgreSQL | `infrastructure/` | Built |
| Container images and Docker Compose setup for every service | `infrastructure/`, each service's `Dockerfile` | Built (T-17) |
| Device service (digital twin and device commands, Go, gRPC) | `apps/device-service` | Built (T-05) |
| gRPC API definitions and generated documentation | `packages/proto` | Built (T-05) |
| Alert and Analytics services (gRPC) | not yet created | Planned |
| GraphQL BFF and React client | not yet created | Planned |
| Data Pipeline (Silver to Gold aggregation, Python) | `apps/data-pipeline` | Built (T-10); batch analytics planned (T-06) |

## 📊 Data Strategy: Manifest-based Self-Description

To ensure interoperability and scalability, IoTFlow utilizes a **Manifest-based strategy**. Every data stream is accompanied by a manifest that describes:

- **Schema Definitions:** Detailed structure of the payload.
- **Metadata:** Source information, timestamps, and sensor properties.
- **Data Contracts:** Enforced rules for ingestion and transformation.

This approach allows for a "self-describing" ecosystem where new devices and sensors can be integrated with minimal manual configuration.

## 🛠 Technology Stack

IoTFlow leverages a polyglot approach to utilize the best tools for each part of the pipeline:

- **Languages:** **Java**, **TypeScript**, **C++**, **Go**, and **Python** for high-performance processing, gateway logic, and analytical scripting.
- **Streaming & Messaging:** **Apache Kafka** for reliable, high-throughput message orchestration.
- **Storage:** **MinIO** (S3-compatible) for durable, scalable, and cost-effective object storage.
- **Package Management:** **pnpm** workspaces for efficient monorepo management.

## 🚀 Implementation Roadmap: "Tracer Bullets"

Development follows the **"Tracer Bullets"** methodology. We focus on implementing thin, end-to-end slices of functionality (from device ingestion to S3 storage) to validate the architecture, identify bottlenecks, and prove the technical feasibility of the Medallion and Manifest-based approaches before full-scale deployment.

## 📁 Project Structure

```text
.
├── apps/           # Core applications (Gateway, Alerting, etc.)
├── packages/       # Reusable libraries and modules
├── infrastructure/ # IaC, Kafka, and MinIO configurations
├── devices/        # IoT device simulations and integrations
├── CLAUDE.md       # Development guidelines
└── README.md       # Project overview
```

## 🛠 Getting Started

### Run everything in Docker

The only requirement is [Docker](https://docs.docker.com/get-docker/) with Compose v2 (and pnpm, for the shortcuts below; each one is a plain `docker compose -f infrastructure/docker-compose.yml …` command).

```bash
pnpm docker:up                      # build the images, start the infrastructure and every service, wait until healthy
pnpm docker:simulator               # add a simulated device (optional)
pnpm docker:aggregate-gold 2026-11-03   # aggregate one day of Silver into Gold, then exit
pnpm docker:logs                    # follow the logs
pnpm docker:down                    # stop and remove the containers (data volumes are kept)
```

| Service | Kind | Reachable from the host |
| --- | --- | --- |
| Mosquitto, Kafka, MinIO, PostgreSQL | Infrastructure | `localhost:1883`, `localhost:9092`, `localhost:9000` (console `9091`), `localhost:5432` |
| Gateway, alerting, stream processor | Long-running, restarted if they fail | – |
| Device service | Long-running, restarted if it fails | gRPC on `localhost:50051` |
| Simulator | Optional (profile `simulator`) | – |
| Data pipeline | One-off job (profile `jobs`) | – |

Inside Docker the services reach each other by service name (`kafka:29092`, `mqtt`, `minio`, `postgres`), and each one starts only after the infrastructure it needs is healthy. The gateway applies its database migrations on every start. The simulator reads `SIMULATOR_DEVICE_ID`, `SIMULATOR_INTERVAL_MS` and `SIMULATOR_FORCE_ALERT` from your shell or an `infrastructure/.env` file.

The passwords in `infrastructure/docker-compose.yml` are for local development only.

**Run the Gold job on a schedule.** It aggregates yesterday (UTC) when given no date, and running a day again replaces its output, so a daily cron entry is enough:

```cron
30 0 * * * cd /path/to/iotflow && docker compose -f infrastructure/docker-compose.yml run --rm data-pipeline
```

### Develop a service on your machine

Run the infrastructure (or the whole stack) in Docker, and the service you are changing on your machine in watch mode. Apps on your machine reach the containers through `localhost`, as in each service's `.env.example`. Stop that service's container first so that two copies don't share its work: for example `docker compose -f infrastructure/docker-compose.yml stop gateway`.

Prerequisites for running services on your machine:

- [pnpm](https://pnpm.io/) (version 11.23.0+)
- JDK 21 (for the stream processor; Maven is downloaded by its wrapper)
- [uv](https://docs.astral.sh/uv/) (for the data pipeline; it installs Python and the dependencies)
- [Go](https://go.dev/dl/) 1.26 or newer for the Device service, 1.26.7 or newer to regenerate gRPC code

1. **Start the infrastructure and install dependencies:**
    ```bash
    pnpm docker:infra
    pnpm install
    ```
2. **Apply the gateway's database migrations** (the gateway's container does this itself):
    ```bash
    pnpm --filter @iotflow/gateway exec prisma migrate deploy
    ```
3. **Run the development gateway:**
    ```bash
    pnpm dev:gateway
    ```
4. **Run the stream processor** (configuration: `apps/stream-processor/.env.example`):
    ```bash
    pnpm dev:stream-processor
    ```
5. **Aggregate a day of Silver data into Gold** (configuration: `apps/data-pipeline/.env.example`):
    ```bash
    pnpm aggregate:gold 2026-11-03
    ```
    Without a date it aggregates yesterday (UTC). Running a day again replaces its output, which also picks up late events.
6. **Build the workspace and run the built services:**
    ```bash
    pnpm -r build
    pnpm --filter @iotflow/gateway start
    pnpm --filter @iotflow/alerting start
    ```
    Built services use the compiled `packages/shared`, so run the whole build again after changing it. The `dev` scripts read its TypeScript source and need no build.
7. **Test the stream processor and the data pipeline** (needs no running infrastructure):
    ```bash
    pnpm --filter @iotflow/stream-processor test
    pnpm --filter @iotflow/data-pipeline test
    ```

Each service's `Dockerfile` builds from the repository root, because most of them depend on `packages/shared` or `packages/proto`. After changing one, rebuild with `pnpm docker:build` or `pnpm docker:up`.

### Device service (digital twin and commands)

The Device service keeps the latest state of every device in its own PostgreSQL schema, `device_service`, which it creates and migrates at startup. It serves that state, and sends commands to devices, over gRPC on port 50051. Configuration: `apps/device-service/.env.example`.

```bash
pnpm dev:device-service                          # run from source
pnpm --filter @iotflow/device-service build      # build bin/device-service
pnpm --filter @iotflow/device-service start      # run the build
pnpm --filter @iotflow/device-service test       # needs Docker: the store tests start a PostgreSQL container
```

The tests use `DEVICE_SERVICE_TEST_DATABASE_URL` instead of Docker when it is set.

A device appears once its first reading arrives. Its twin keeps the reading with the latest `recordedAt`, so a late or repeated event never replaces newer state. To try it with the simulator and [grpcurl](https://github.com/fullstorydev/grpcurl) (the service supports reflection):

```bash
grpcurl -plaintext localhost:50051 iotflow.device.v1.DeviceService/ListDevices
grpcurl -plaintext -d '{"device_id":"sim-temp-humidity-001","set_power":{"on":false}}' \
  localhost:50051 iotflow.device.v1.DeviceService/SendCommand
```

A command travels Device service → Kafka `iotflow.commands` → gateway → MQTT `iotflow/devices/{deviceId}/commands` → device, and the answer returns through `iotflow/devices/{deviceId}/command-responses` and Kafka `iotflow.command-responses`. If the device does not answer within `COMMAND_TIMEOUT_MS`, `SendCommand` fails with `DEADLINE_EXCEEDED`. The command expires at the same moment, so the gateway and the device drop it if it arrives later. The simulator stops sending telemetry while it is switched off.

### gRPC APIs

The `.proto` files of every gRPC service live in `packages/proto`. The API reference is generated from them: [`packages/proto/docs/api.md`](packages/proto/docs/api.md). After changing a `.proto` file, regenerate the Go code and the reference, and commit both:

```bash
pnpm proto:generate
```

The code generators are pinned as Go tools in `packages/proto/tools`, so only Go is needed.

### Tracing Gold back to its source

Each Gold file lists the Silver objects it was built from, in the `iotflow.manifest` entry of its Parquet metadata. Within those objects, a Gold record's readings are the ones with its `deviceId` and a `timestamp` inside its hour. The original messages are in the Bronze bucket under `bronze/{deviceId}/{recordedAt}/`, named by the time the gateway received them (Unix milliseconds).

### Changing the telemetry contract

The contract lives in `packages/shared`, and the stream processor implements it again in Java. The fixtures in `packages/shared/fixtures/silver-contract.json` run against both, so a new device type or schema version needs a fixture there and a matching change in `EventTransformer`.

The Gold schema works the same way: `TelemetryHourlySchema` and `fixtures/gold-contract.json` in `packages/shared`, implemented in Python by `aggregation.py`.

The Device service also reads telemetry, in `apps/device-service/internal/twin/event.go`, and its tests run against the same Silver fixtures. A new device type needs a matching change there and in `device.proto`.

Commands are defined in `packages/shared` as well: `DeviceCommands` in `registry.ts` lists the commands each device type accepts.
