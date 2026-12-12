package com.iotflow.streamprocessor;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.time.Instant;
import java.util.List;
import java.util.Map;

import org.apache.parquet.example.data.Group;
import org.apache.parquet.schema.MessageTypeParser;
import org.junit.jupiter.api.Test;
import software.amazon.awssdk.services.s3.model.S3Exception;

class SilverStoreTest {

    private final InMemoryS3 s3 = new InMemoryS3();
    private final SilverStore store = new SilverStore(s3, "silver");

    @Test
    void keepsTheColumnsAndTypesOfExistingSilverFiles() {
        store.writeBatch(List.of(temperatureAt("2026-11-03T08:00:00.000Z")));

        // Schema of the files written by the original TypeScript processor (T-07).
        assertThat(s3.objects.getFirst().schema()).isEqualTo(MessageTypeParser.parseMessageType("""
                message root {
                  required binary deviceId (STRING);
                  required binary deviceType (STRING);
                  required binary schemaVersion (STRING);
                  required int64 timestamp (TIMESTAMP(MILLIS,true));
                  required int64 receivedAt (TIMESTAMP(MILLIS,true));
                  optional double temperature;
                  optional double humidity;
                  optional boolean detected;
                  optional binary state (STRING);
                  optional double voltage;
                  optional double current;
                  optional double watts;
                }"""));
    }

    @Test
    void storesEveryMeasurementAndLeavesUnreportedOnesNull() {
        store.writeBatch(List.of(
                new TelemetryRecord("dev-1", "all", "1.0.0", "2026-11-03T08:00:00.000Z", "2026-11-03T08:00:00.120Z",
                        21.5, 50.0, false, "open", 230.0, 1.5, 345.0),
                new TelemetryRecord("dev-2", "none", "1.0.0", "2026-11-03T08:00:00.000Z", "2026-11-03T08:00:00.120Z",
                        null, null, null, null, null, null, null)));

        List<Group> rows = s3.rows();
        assertThat(rows).hasSize(2);
        assertThat(rows.getFirst().toString().lines()).containsExactly(
                "deviceId: dev-1", "deviceType: all", "schemaVersion: 1.0.0",
                "timestamp: " + Instant.parse("2026-11-03T08:00:00.000Z").toEpochMilli(),
                "receivedAt: " + Instant.parse("2026-11-03T08:00:00.120Z").toEpochMilli(),
                "temperature: 21.5", "humidity: 50.0", "detected: false", "state: open",
                "voltage: 230.0", "current: 1.5", "watts: 345.0");
        assertThat(rows.get(1).toString()).contains("dev-2")
                .doesNotContain("temperature", "humidity", "detected", "state", "voltage", "current", "watts");
    }

    @Test
    void acceptsEveryTimestampPrecisionTheContractAllows() {
        store.writeBatch(List.of(new TelemetryRecord("dev-1", "door", "1.0.0", "2026-11-03T23:59Z",
                "2026-11-03T23:59:59.12399999999Z", null, null, null, "open", null, null, null)));

        Group row = s3.rows().getFirst();
        assertThat(row.getLong("timestamp", 0)).isEqualTo(Instant.parse("2026-11-03T23:59:00Z").toEpochMilli());
        assertThat(row.getLong("receivedAt", 0)).isEqualTo(Instant.parse("2026-11-03T23:59:59.123Z").toEpochMilli());
    }

    @Test
    void writesOneSelfDescribingObjectPerDay() {
        List<String> keys = store.writeBatch(List.of(
                temperatureAt("2026-11-03T23:59:59.000Z"),
                temperatureAt("2026-11-04T00:00:01.000Z"),
                temperatureAt("2026-11-04T00:00:02.000Z")));

        assertThat(keys).hasSize(2).isEqualTo(s3.objects.stream().map(InMemoryS3.StoredObject::key).toList());
        assertThat(keys.get(0)).matches("silver/telemetry/dt=2026-11-03/\\d+-[0-9a-f-]{36}\\.parquet");
        assertThat(keys.get(1)).startsWith("silver/telemetry/dt=2026-11-04/");
        assertThat(s3.objects.get(1).metadata())
                .isEqualTo(Map.of("schema-version", "1.0.0", "record-count", "2"));
        assertThat(s3.objects.get(1).contentType()).isEqualTo("application/vnd.apache.parquet");
    }

    @Test
    void createsTheBucketOnlyWhenItIsMissing() {
        store.ensureBucket();
        assertThat(s3.buckets).containsExactly("silver");

        store.ensureBucket();
        assertThat(s3.buckets).containsExactly("silver");
    }

    @Test
    void reportsAnOutageInsteadOfTreatingTheBucketAsMissing() {
        s3.unavailable = true;

        assertThatThrownBy(store::ensureBucket).isInstanceOf(S3Exception.class);
        assertThat(s3.buckets).isEmpty();
    }

    private static TelemetryRecord temperatureAt(String timestamp) {
        return new TelemetryRecord("dev-1", "temperature_humidity", "1.0.0", timestamp, timestamp,
                21.5, 50.0, null, null, null, null, null);
    }
}
