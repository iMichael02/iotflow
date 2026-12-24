import "dotenv/config";
import mqtt from "mqtt";
import {
    buildCommandManifest,
    buildManifest,
    commandResponseTopic,
    commandTopic,
    isCommandExpired,
    parseDeviceCommand,
    type CommandResult,
    type DeviceType,
} from "@iotflow/shared";

const mqttBrokerUrl = process.env.MQTT_BROKER_URL ?? "mqtt://localhost:1883";
const deviceId = process.env.DEVICE_ID ?? "sim-temp-humidity-001";
const deviceType: DeviceType = "temperature_humidity";
// Set SIMULATOR_FORCE_ALERT=true to emit readings that violate the default alert rules.
const forceAlert = process.env.SIMULATOR_FORCE_ALERT === "true";
const intervalMs = parseInt(process.env.SIMULATOR_INTERVAL_MS ?? "5000");

const topic = `iotflow/devices/${deviceId}/telemetry`;

// Switched by the set_power command. A device that is off sends no telemetry but still listens for commands.
let powered = true;

const buildPayload = () => {
    const now = new Date().toISOString();

    const data = {
        temperature: (forceAlert ? 31 : 20) + Math.random() * 15,
        humidity: 40 + Math.random() * 50,
    };

    return {
        deviceId,
        deviceType,
        recordedAt: now,
        manifest: buildManifest({ deviceId, deviceType, recordedAt: now, data }),
        data,
    };
};

const client = mqtt.connect(mqttBrokerUrl, {
    clientId: `iotflow-simulator-${deviceId}`,
});

client.on("connect", () => {
    console.log(`[simulator] Connected to MQTT broker: ${mqttBrokerUrl}`);
    console.log(`[simulator] Publishing as ${deviceId} on ${topic} every ${intervalMs}ms`);

    client.subscribe(commandTopic(deviceId), { qos: 1 });
    console.log(`[simulator] Listening for commands on ${commandTopic(deviceId)}`);

    setInterval(() => {
        if (!powered) {
            return;
        }

        const payload = buildPayload();

        client.publish(topic, JSON.stringify(payload));

        console.log(`[simulator] Published`, payload);
    }, intervalMs);
});

client.on("message", (messageTopic, message) => {
    if (messageTopic === commandTopic(deviceId)) {
        handleCommand(message.toString());
    }
});

const handleCommand = (raw: string) => {
    let command;

    try {
        command = parseDeviceCommand(JSON.parse(raw));
    } catch (error) {
        console.error("[simulator] Ignoring invalid command", error);

        return;
    }

    if (command.deviceId !== deviceId || isCommandExpired(command, new Date())) {
        console.warn(`[simulator] Ignoring command ${command.commandId}: not for this device, or expired`);

        return;
    }

    powered = command.params.on;

    const result: CommandResult = { status: "succeeded", message: `Powered ${powered ? "on" : "off"}` };

    const response = {
        commandId: command.commandId,
        deviceId,
        result,
        respondedAt: new Date().toISOString(),
    };

    client.publish(
        commandResponseTopic(deviceId),
        JSON.stringify({ ...response, manifest: buildCommandManifest(response, result) }),
        { qos: 1 },
    );

    console.log(`[simulator] ${command.command} → ${result.message} (command ${command.commandId})`);
};

client.on("error", (error) => {
    console.error("[simulator] MQTT error:", error);
});

process.on("SIGINT", () => client.end(true, {}, () => process.exit(0)));
process.on("SIGTERM", () => client.end(true, {}, () => process.exit(0)));
