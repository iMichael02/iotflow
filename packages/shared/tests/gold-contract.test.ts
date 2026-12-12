import { describe, expect, it } from "vitest";
import { z } from "zod";
import contract from "../fixtures/gold-contract.json";
import {
    DeviceSchemas,
    GOLD_SCHEMA_VERSION,
    TelemetryHourlySchema,
    TelemetryRecordSchema,
} from "../src/index";

/** The Python data pipeline runs the same fixture: it must turn `silver` into exactly `gold`. */
describe("Gold contract fixture", () => {
    it("uses the current Gold schema version", () => {
        expect(contract.schemaVersion).toBe(GOLD_SCHEMA_VERSION);
    });

    it("holds valid Silver and Gold records", () => {
        for (const record of contract.silver) {
            expect(TelemetryRecordSchema.strict().parse(record)).toEqual(record);
        }
        for (const record of contract.gold) {
            expect(TelemetryHourlySchema.strict().parse(record)).toEqual(record);
        }
    });

    it("covers every device type", () => {
        const covered = new Set(contract.gold.map((record) => record.deviceType));

        expect([...covered].sort()).toEqual(Object.keys(DeviceSchemas).sort());
    });
});

describe("TelemetryHourlySchema", () => {
    it("aggregates every numeric measurement of every device schema", () => {
        const numeric = Object.values(DeviceSchemas)
            .flatMap((schema) => Object.entries(schema.shape))
            .filter(([, type]) => (type as z.ZodType) instanceof z.ZodNumber)
            .map(([field]) => field);

        expect(numeric).not.toHaveLength(0);
        for (const field of numeric) {
            for (const aggregate of ["Count", "Min", "Max", "Avg"]) {
                expect(Object.keys(TelemetryHourlySchema.shape)).toContain(`${field}${aggregate}`);
            }
        }
    });

    it("rejects a window that does not start on the hour", () => {
        const record = { ...contract.gold[0], windowStart: "2026-11-03T08:30:00.000Z" };

        expect(() => TelemetryHourlySchema.parse(record)).toThrow();
    });
});
