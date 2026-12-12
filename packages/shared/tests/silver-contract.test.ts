import { describe, expect, it } from "vitest";
import contract from "../fixtures/silver-contract.json";
import {
    computeChecksum,
    DeviceSchemas,
    parseGatewayEvent,
    SUPPORTED_SCHEMA_VERSIONS,
    TELEMETRY_RECORD_MEASUREMENTS,
    TelemetryRecordSchema,
} from "../src/index";

/**
 * The same fixtures run against the Java stream processor, so a contract change
 * that only reaches one of the two implementations fails a test.
 */
const accepted = contract.events.filter((event) => event.record !== null);
const rejected = contract.events.filter((event) => event.record === null);

describe("Silver contract fixtures", () => {
    it.each(accepted)("accepts: $name", ({ message, record }) => {
        const event = parseGatewayEvent(JSON.parse(message));
        const data = event.data as Record<string, unknown>;

        expect(TelemetryRecordSchema.strict().parse(record)).toEqual({
            deviceId: event.deviceId,
            deviceType: event.deviceType,
            schemaVersion: event.manifest.schemaVersion,
            timestamp: event.recordedAt,
            receivedAt: event.receivedAt,
            ...Object.fromEntries(
                TELEMETRY_RECORD_MEASUREMENTS.map((field) => [field, data[field] ?? null]),
            ),
        });
    });

    it.each(rejected)("rejects: $name", ({ message }) => {
        expect(() => parseGatewayEvent(JSON.parse(message))).toThrow();
    });

    it.each(contract.checksums)("checksum: $name", ({ json, checksum }) => {
        expect(computeChecksum(JSON.parse(json))).toBe(checksum);
    });

    it("has an accepted event for every device type and supported schema version", () => {
        const covered = (field: "deviceType" | "schemaVersion") =>
            [...new Set(accepted.map(({ record }) => record![field]))].sort();

        expect(covered("deviceType")).toEqual(Object.keys(DeviceSchemas).sort());
        expect(covered("schemaVersion")).toEqual([...SUPPORTED_SCHEMA_VERSIONS].sort());
    });
});
