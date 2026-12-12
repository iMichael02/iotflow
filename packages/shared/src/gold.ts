import { z } from "zod";

export const GOLD_SCHEMA_VERSION = "1.0.0";

const count = z.number().int().nonnegative().nullable();
const value = z.number().nullable();

/**
 * Gold layer record: one device's telemetry aggregated over one UTC hour.
 *
 * Columns of a measurement the device did not report in that hour are `null`,
 * including its count. Written by apps/data-pipeline, which keeps its own copy
 * of this schema in step through fixtures/gold-contract.json.
 */
export const TelemetryHourlySchema = z.object({
    deviceId: z.string().min(1),
    deviceType: z.string().min(1),
    /** Start of the hour (ISO 8601). The window covers [windowStart, windowStart + 1h). */
    windowStart: z.iso.datetime().regex(/T\d{2}:00:00\.000Z$/),
    /** Distinct readings in the window, after removing redelivered duplicates. */
    readingCount: z.number().int().positive(),

    temperatureCount: count,
    temperatureMin: value,
    temperatureMax: value,
    temperatureAvg: value,

    humidityCount: count,
    humidityMin: value,
    humidityMax: value,
    humidityAvg: value,

    voltageCount: count,
    voltageMin: value,
    voltageMax: value,
    voltageAvg: value,

    currentCount: count,
    currentMin: value,
    currentMax: value,
    currentAvg: value,

    wattsCount: count,
    wattsMin: value,
    wattsMax: value,
    wattsAvg: value,

    /** Readings that reported motion. */
    motionDetectedCount: count,
    /** Readings that reported the door open / closed. */
    doorOpenCount: count,
    doorClosedCount: count,
});

export type TelemetryHourly = z.infer<typeof TelemetryHourlySchema>;
