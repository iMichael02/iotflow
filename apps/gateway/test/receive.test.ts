import { describe, it, expect } from "vitest";
import { buildManifest } from "@iotflow/shared";
import { receiveEvent } from "../src/lib/receive";

const topic = "iotflow/devices/dev-1/telemetry";
const receivedAt = new Date("2026-11-03T08:00:00.120Z");

const reading = {
    deviceId: "dev-1",
    deviceType: "temperature_humidity",
    recordedAt: "2026-11-03T08:00:00.000Z",
    data: { temperature: 21.5, humidity: 50 },
};

describe("receiveEvent", () => {
    it("sets the receive time and topic when the device sends neither", () => {
        const event = receiveEvent(topic, JSON.stringify(reading), receivedAt);

        expect(event).toMatchObject({
            ...reading,
            receivedAt: "2026-11-03T08:00:00.120Z",
            topic,
        });
    });

    it.each([
        ["valid", { receivedAt: "2020-01-01T00:00:00.000Z", topic: "spoofed" }],
        ["malformed", { receivedAt: "not a date", topic: 42 }],
    ])("ignores %s values sent by the device", (_name, sent) => {
        const event = receiveEvent(topic, JSON.stringify({ ...reading, ...sent }), receivedAt);

        expect(event.receivedAt).toBe("2026-11-03T08:00:00.120Z");
        expect(event.topic).toBe(topic);
    });

    it("keeps the device's recordedAt and manifest", () => {
        const manifest = buildManifest(reading);

        const event = receiveEvent(topic, JSON.stringify({ ...reading, manifest }), receivedAt);

        expect(event.recordedAt).toBe(reading.recordedAt);
        expect(event.manifest).toEqual(manifest);
    });

    it.each(["not json", "null", "[]", '"text"', "{}"])("rejects the payload %s", (payload) => {
        expect(() => receiveEvent(topic, payload, receivedAt)).toThrow();
    });
});
