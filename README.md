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
             [planned]    [planned]  [planned]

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
   Gateway ──► Kafka ──► Stream Processor ──► Silver (MinIO, Parquet)   [built] validated, normalized (T-07, T-08)
   Silver ──► Data Pipeline ──► Gold (MinIO, Parquet)   [built] hourly aggregates per device (T-10)
```

| Component | Location | Status |
| --- | --- | --- |
| IoT Gateway (MQTT to Bronze and PostgreSQL, manifest validation) | `apps/gateway` | Built |
| Device Simulator (temperature/humidity over MQTT) | `devices/simulator` | Built |
| Shared data contracts and manifest | `packages/shared` | Built |
| Stream Processor (Bronze to Silver, Java and Spring Boot) | `apps/stream-processor` | Built (T-07, T-08) |
| Hot-path Alerting (Kafka consumer, threshold rules, console/webhook notifiers) | `apps/alerting` | Built (T-04) |
| Kafka, MinIO, Mosquitto, PostgreSQL | `infrastructure/` | Built |
| Device, Alert and Analytics services (gRPC) | not yet created | Planned |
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

### Prerequisites

- [pnpm](https://pnpm.io/) (version 11.23.0+)
- Docker/Kubernetes (for local Kafka and MinIO instances)
- JDK 21 (for the stream processor; Maven is downloaded by its wrapper)
- [uv](https://docs.astral.sh/uv/) (for the data pipeline; it installs Python and the dependencies)

### Running the Project

1. **Install dependencies:**
    ```bash
    pnpm install
    ```
2. **Run the development gateway:**
    ```bash
    pnpm dev:gateway
    ```
3. **Run the stream processor** (configuration: `apps/stream-processor/.env.example`):
    ```bash
    pnpm dev:stream-processor
    ```
4. **Aggregate a day of Silver data into Gold** (configuration: `apps/data-pipeline/.env.example`):
    ```bash
    pnpm aggregate:gold 2026-11-03
    ```
    Without a date it aggregates yesterday (UTC). Running a day again replaces its output, which also picks up late events.
5. **Build the workspace and run the built services:**
    ```bash
    pnpm -r build
    pnpm --filter @iotflow/gateway start
    pnpm --filter @iotflow/alerting start
    ```
    Built services use the compiled `packages/shared`, so run the whole build again after changing it. The `dev` scripts read its TypeScript source and need no build.
6. **Test the stream processor and the data pipeline** (needs no running infrastructure):
    ```bash
    pnpm --filter @iotflow/stream-processor test
    pnpm --filter @iotflow/data-pipeline test
    ```

### Tracing Gold back to its source

Each Gold file lists the Silver objects it was built from, in the `iotflow.manifest` entry of its Parquet metadata. Within those objects, a Gold record's readings are the ones with its `deviceId` and a `timestamp` inside its hour. The original messages are in the Bronze bucket under `bronze/{deviceId}/{recordedAt}/`, named by the time the gateway received them (Unix milliseconds).

### Changing the telemetry contract

The contract lives in `packages/shared`, and the stream processor implements it again in Java. The fixtures in `packages/shared/fixtures/silver-contract.json` run against both, so a new device type or schema version needs a fixture there and a matching change in `EventTransformer`.

The Gold schema works the same way: `TelemetryHourlySchema` and `fixtures/gold-contract.json` in `packages/shared`, implemented in Python by `aggregation.py`.
