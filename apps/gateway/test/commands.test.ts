import { describe, it, expect } from "vitest";
import { buildCommandManifest } from "@iotflow/shared";
import { forwardCommand, receiveCommandResponse } from "../src/lib/commands";

const command = {
    commandId: "6f1c2a4e-8a3b-4c5d-9e0f-1a2b3c4d5e6f",
    deviceId: "dev-1",
    deviceType: "temperature_humidity",
    command: "set_power",
    params: { on: false },
    issuedAt: "2026-11-03T08:00:00.000Z",
    expiresAt: "2026-11-03T08:00:10.000Z",
};

const response = {
    commandId: command.commandId,
    deviceId: "dev-1",
    result: { status: "succeeded" },
    respondedAt: "2026-11-03T08:00:01.000Z",
};

describe("forwardCommand", () => {
    it("addresses the device's command topic and adds a manifest", () => {
        const { topic, payload } = forwardCommand(JSON.stringify(command), new Date("2026-11-03T08:00:01.000Z"));

        expect(topic).toBe("iotflow/devices/dev-1/commands");
        expect(JSON.parse(payload)).toEqual({ ...command, manifest: buildCommandManifest(command, command.params) });
    });

    it("refuses a command that has expired", () => {
        expect(() => forwardCommand(JSON.stringify(command), new Date("2026-11-03T08:00:10.000Z"))).toThrow("expired");
    });

    it("refuses a command the device type does not support", () => {
        expect(() =>
            forwardCommand(JSON.stringify({ ...command, command: "self_destruct" }), new Date(command.issuedAt)),
        ).toThrow("Unsupported command");
    });
});

describe("receiveCommandResponse", () => {
    it("validates a response from the device's own topic and adds a manifest", () => {
        const parsed = receiveCommandResponse("iotflow/devices/dev-1/command-responses", JSON.stringify(response));

        expect(parsed).toEqual({ ...response, manifest: buildCommandManifest(response, response.result) });
    });

    it("refuses a response published on another device's topic", () => {
        expect(() =>
            receiveCommandResponse("iotflow/devices/dev-2/command-responses", JSON.stringify(response)),
        ).toThrow("does not match");
    });

    it.each(["not json", "{}", JSON.stringify({ ...response, result: { status: "maybe" } })])(
        "refuses the payload %s",
        (payload) => {
            expect(() => receiveCommandResponse("iotflow/devices/dev-1/command-responses", payload)).toThrow();
        },
    );
});
