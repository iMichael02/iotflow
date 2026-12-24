import mqtt from "mqtt";
import { randomUUID } from "crypto";

import { config } from "./config.js";
import { forwardCommand, receiveCommandResponse } from "./lib/commands.js";
import { receiveEvent } from "./lib/receive.js";
import { saveTelemetry, ensureBronzeBucket } from "./services/telemetry.js";
import {
    connectKafka,
    consumeCommands,
    disconnectKafka,
    publishCommandResponse,
    publishTelemetry,
} from "./services/kafka.js";
import { prisma } from "./lib/prisma.js";

const client = mqtt.connect(config.mqttBrokerUrl, {
    clientId: `iotflow-gateway-${randomUUID()}`,
});

const start = async () => {
    try {
        await prisma.$connect();

        console.log("[gateway] Connected to PostgreSQL");

        await ensureBronzeBucket();

        await connectKafka();

        await consumeCommands(handleCommand, () => shutdown(1));

        console.log("[gateway] Bronze bucket ready");
    } catch (error) {
        console.error("[gateway] Failed to start gateway", error);

        await shutdown(1);
    }
};

const connectMqtt = () => {
    client.on("connect", () => {
        console.log(
            `[gateway] Connected to MQTT broker: ${config.mqttBrokerUrl}`,
        );

        for (const topic of [config.mqttTopic, config.mqttCommandResponseTopic]) {
            client.subscribe(topic, { qos: 1 }, (error) => {
                if (error) {
                    console.error(`[gateway] Failed to subscribe to ${topic}`, error);

                    return;
                }

                console.log(`[gateway] Subscribed to: ${topic}`);
            });
        }
    });

    client.on("message", async (topic, message) => {
        if (topic.endsWith("/command-responses")) {
            await handleCommandResponse(topic, message);
        } else {
            await handleMessage(topic, message);
        }
    });

    client.on("error", (error) => {
        console.error("[gateway] MQTT error:", error);
    });
};

const handleMessage = async (topic: string, message: Buffer): Promise<void> => {
    const receivedAt = new Date();

    try {
        const rawPayload = message.toString();

        console.log(`[gateway] Received message from ${topic}`);

        const telemetry = receiveEvent(topic, rawPayload, receivedAt);

        // Hot path: publish immediately, concurrently with persistence.
        const published = publishTelemetry(telemetry);

        await saveTelemetry(telemetry, rawPayload);
        await published;
        console.log(
            `[gateway] Saved telemetry for device ${telemetry.deviceId}`,
        );
    } catch (error) {
        console.error("[gateway] Invalid telemetry event", {
            topic,
            payload: message.toString(),
            error,
        });
    }
};
/** Command from the Device service (Kafka) to the device (MQTT). */
const handleCommand = async (raw: string): Promise<void> => {
    try {
        const { topic, payload } = forwardCommand(raw, new Date());

        await client.publishAsync(topic, payload, { qos: 1 });

        console.log(`[gateway] Forwarded command to ${topic}`);
    } catch (error) {
        console.error("[gateway] Dropped command", { command: raw, error });
    }
};

/** Device's answer (MQTT) back to the Device service (Kafka). */
const handleCommandResponse = async (topic: string, message: Buffer): Promise<void> => {
    try {
        const response = receiveCommandResponse(topic, message.toString());

        await publishCommandResponse(response);

        console.log(`[gateway] Returned response to command ${response.commandId}`);
    } catch (error) {
        console.error("[gateway] Dropped command response", { topic, payload: message.toString(), error });
    }
};

const shutdown = async (exitCode = 0) => {
    console.log("[gateway] Shutting down...");

    client.end(true);

    await disconnectKafka();

    await prisma.$disconnect();

    process.exit(exitCode);
};

process.on("SIGINT", () => shutdown());

process.on("SIGTERM", () => shutdown());

start();
connectMqtt();
