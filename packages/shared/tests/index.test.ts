import { readFileSync } from "node:fs";
import { describe, it, expect } from "vitest";
import {
    parseGatewayEvent,
    buildManifest,
    CURRENT_SCHEMA_VERSION,
    AlertRuleSchema,
    AlertSchema,
    DeviceSchemas,
    SILVER_SCHEMA_VERSION,
    TELEMETRY_RECORD_MEASUREMENTS,
    TelemetryRecordSchema,
    buildCommandManifest,
    commandResponseTopic,
    commandTopic,
    deviceIdFromTopic,
    isCommandExpired,
    parseCommandResponse,
    parseDeviceCommand,
} from "../src/index";

const recordedAt = "2026-11-03T08:00:00.000Z";

const baseEvent = () => ({
    deviceId: "dev-1",
    deviceType: "temperature_humidity",
    recordedAt,
    receivedAt: recordedAt,
    topic: "iotflow/devices/dev-1/telemetry",
    data: { temperature: 21.5, humidity: 50 },
});

describe("parseGatewayEvent", () => {
    it("parses an event and injects a manifest when none is supplied", () => {
        const result = parseGatewayEvent(baseEvent());

        expect(result.data).toEqual({ temperature: 21.5, humidity: 50 });
        expect(result.manifest).toMatchObject({
            schemaVersion: CURRENT_SCHEMA_VERSION,
            deviceId: "dev-1",
            deviceType: "temperature_humidity",
            recordedAt,
            integrity: { algorithm: "sha256" },
        });
    });

    it("accepts a valid device-supplied manifest", () => {
        const event = baseEvent();
        const manifest = buildManifest(event);

        const result = parseGatewayEvent({ ...event, manifest });

        expect(result.manifest).toEqual(manifest);
    });

    it("rejects a manifest whose checksum does not match the data", () => {
        const event = baseEvent();
        const manifest = buildManifest(event);

        expect(() =>
            parseGatewayEvent({ ...event, manifest, data: { temperature: 99, humidity: 50 } }),
        ).toThrow("checksum");
    });

    it("rejects a manifest with an unsupported schema version", () => {
        const event = baseEvent();
        const manifest = { ...buildManifest(event), schemaVersion: "9.9.9" };

        expect(() => parseGatewayEvent({ ...event, manifest })).toThrow("schema version");
    });

    it("rejects a manifest whose source metadata does not match the event", () => {
        const event = baseEvent();
        const manifest = { ...buildManifest(event), deviceId: "other" };

        expect(() => parseGatewayEvent({ ...event, manifest })).toThrow("deviceId");
    });

    it("rejects an unsupported device type", () => {
        expect(() => parseGatewayEvent({ ...baseEvent(), deviceType: "toaster" })).toThrow(
            "Unsupported device type",
        );
    });
});

describe("alert contract", () => {
    it("applies the default severity to a rule", () => {
        const rule = AlertRuleSchema.parse({
            id: "r1",
            deviceType: "temperature_humidity",
            field: "temperature",
            operator: "gt",
            threshold: 30,
        });

        expect(rule.severity).toBe("warning");
    });

    it("rejects a rule with an unknown operator", () => {
        expect(() =>
            AlertRuleSchema.parse({
                id: "r1",
                deviceType: "door",
                field: "x",
                operator: "between",
                threshold: 1,
            }),
        ).toThrow();
    });

    it("parses a well-formed alert", () => {
        expect(
            AlertSchema.parse({
                ruleId: "r1",
                deviceId: "dev-1",
                deviceType: "temperature_humidity",
                field: "temperature",
                operator: "gt",
                threshold: 30,
                value: 35,
                severity: "critical",
                recordedAt,
                triggeredAt: recordedAt,
                latencyMs: 12,
            }).value,
        ).toBe(35);
    });
});

describe("silver contract", () => {
    const record = () => ({
        deviceId: "dev-1",
        deviceType: "temperature_humidity",
        schemaVersion: SILVER_SCHEMA_VERSION,
        timestamp: recordedAt,
        receivedAt: recordedAt,
        temperature: 21.5,
        humidity: 50,
        detected: null,
        state: null,
        voltage: null,
        current: null,
        watts: null,
    });

    it("parses a well-formed Silver record", () => {
        expect(TelemetryRecordSchema.parse(record()).temperature).toBe(21.5);
    });

    it("requires measurement columns to be present (null, not missing)", () => {
        const { watts: _watts, ...incomplete } = record();

        expect(() => TelemetryRecordSchema.parse(incomplete)).toThrow();
    });

    it("rejects a non-ISO timestamp", () => {
        expect(() => TelemetryRecordSchema.parse({ ...record(), timestamp: 1725350400000 })).toThrow();
    });

    it("has a column for every field of every registered device schema", () => {
        const deviceFields = Object.values(DeviceSchemas).flatMap((schema) => Object.keys(schema.shape));

        for (const field of deviceFields) {
            expect(TELEMETRY_RECORD_MEASUREMENTS).toContain(field);
        }
    });

    it("keeps measurement columns in sync with the gateway persistence model", () => {
        const prisma = readFileSync(
            new URL("../../../apps/gateway/prisma/schema.prisma", import.meta.url),
            "utf8",
        );
        const telemetryModel = /model Telemetry \{([\s\S]*?)\n\}/.exec(prisma)?.[1] ?? "";

        for (const field of TELEMETRY_RECORD_MEASUREMENTS) {
            expect(telemetryModel).toMatch(new RegExp(`^\\s+${field}\\s`, "m"));
        }
    });
});

describe("device commands", () => {
    const command = (overrides: Record<string, unknown> = {}) => ({
        commandId: "6f1c2a4e-8a3b-4c5d-9e0f-1a2b3c4d5e6f",
        deviceId: "dev-1",
        deviceType: "temperature_humidity",
        command: "set_power",
        params: { on: false },
        issuedAt: "2026-11-03T08:00:00.000Z",
        expiresAt: "2026-11-03T08:00:30.000Z",
        ...overrides,
    });

    it.each(Object.keys(DeviceSchemas))("accepts set_power for %s and injects a manifest", (deviceType) => {
        const result = parseDeviceCommand(command({ deviceType }));

        expect(result.params).toEqual({ on: false });
        expect(result.manifest).toMatchObject({
            schemaVersion: CURRENT_SCHEMA_VERSION,
            commandId: command().commandId,
            deviceId: "dev-1",
            integrity: { algorithm: "sha256" },
        });
    });

    it("accepts a valid sender-supplied manifest", () => {
        const manifest = buildCommandManifest(command(), command().params);

        expect(parseDeviceCommand({ ...command(), manifest }).manifest).toEqual(manifest);
    });

    it("rejects params that do not match the manifest checksum", () => {
        const manifest = buildCommandManifest(command(), command().params);

        expect(() => parseDeviceCommand({ ...command({ params: { on: true } }), manifest })).toThrow("checksum");
    });

    it("rejects a manifest for another command", () => {
        const manifest = buildCommandManifest(
            { ...command(), commandId: "0d9c8b7a-6f5e-4d3c-8b2a-1f0e9d8c7b6a" },
            command().params,
        );

        expect(() => parseDeviceCommand({ ...command(), manifest })).toThrow("commandId");
    });

    it("rejects a command the device type does not support", () => {
        expect(() => parseDeviceCommand(command({ command: "self_destruct" }))).toThrow(
            "Unsupported command for temperature_humidity: self_destruct",
        );
    });

    it("rejects an unsupported device type", () => {
        expect(() => parseDeviceCommand(command({ deviceType: "toaster" }))).toThrow("Unsupported device type");
    });

    it("rejects invalid params", () => {
        expect(() => parseDeviceCommand(command({ params: { on: "no" } }))).toThrow();
    });

    it("rejects a command that expires before it is issued", () => {
        expect(() => parseDeviceCommand(command({ expiresAt: "2026-11-03T07:59:59.000Z" }))).toThrow("expiresAt");
    });

    it("reports whether a command has expired", () => {
        const parsed = parseDeviceCommand(command());

        expect(isCommandExpired(parsed, new Date("2026-11-03T08:00:29.999Z"))).toBe(false);
        expect(isCommandExpired(parsed, new Date("2026-11-03T08:00:30.000Z"))).toBe(true);
    });
});

describe("command responses", () => {
    const response = (overrides: Record<string, unknown> = {}) => ({
        commandId: "6f1c2a4e-8a3b-4c5d-9e0f-1a2b3c4d5e6f",
        deviceId: "dev-1",
        result: { status: "succeeded" },
        respondedAt: "2026-11-03T08:00:01.000Z",
        ...overrides,
    });

    it("parses a response and injects a manifest", () => {
        const result = parseCommandResponse(response());

        expect(result.result).toEqual({ status: "succeeded" });
        expect(result.manifest.commandId).toBe(response().commandId);
    });

    it("keeps a failure message", () => {
        const result = parseCommandResponse(response({ result: { status: "failed", message: "relay stuck" } }));

        expect(result.result).toEqual({ status: "failed", message: "relay stuck" });
    });

    it("rejects a tampered result", () => {
        const manifest = buildCommandManifest(response(), response().result);

        expect(() =>
            parseCommandResponse({ ...response({ result: { status: "failed" } }), manifest }),
        ).toThrow("checksum");
    });

    it("rejects an unknown status", () => {
        expect(() => parseCommandResponse(response({ result: { status: "maybe" } }))).toThrow();
    });
});

describe("command topics", () => {
    it("builds and reads the per-device MQTT topics", () => {
        expect(commandTopic("dev-1")).toBe("iotflow/devices/dev-1/commands");
        expect(commandResponseTopic("dev-1")).toBe("iotflow/devices/dev-1/command-responses");
        expect(deviceIdFromTopic("iotflow/devices/dev-1/command-responses")).toBe("dev-1");
        expect(deviceIdFromTopic("elsewhere/dev-1")).toBeUndefined();
    });
});
