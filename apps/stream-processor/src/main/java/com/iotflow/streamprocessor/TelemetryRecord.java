package com.iotflow.streamprocessor;

/**
 * Silver layer record: one validated, normalized telemetry reading. Mirrors {@code TelemetryRecordSchema} in
 * packages/shared. A measurement the device does not report is {@code null}.
 *
 * @param schemaVersion manifest schema version of the event this record was derived from (lineage)
 * @param timestamp     when the device recorded the reading (ISO 8601, UTC)
 * @param receivedAt    when the gateway received the reading (ISO 8601, UTC)
 */
public record TelemetryRecord(
        String deviceId,
        String deviceType,
        String schemaVersion,
        String timestamp,
        String receivedAt,
        Double temperature,
        Double humidity,
        Boolean detected,
        String state,
        Double voltage,
        Double current,
        Double watts) {
}
