import { Kafka } from "kafkajs";
import type { ParsedCommandResponse, ParsedGatewayEvent } from "@iotflow/shared";
import { config } from "../config.js";

const kafka = new Kafka({
    clientId: "iotflow-gateway",
    brokers: config.kafka.brokers,
});

const producer = kafka.producer();
const commandConsumer = kafka.consumer({ groupId: config.kafka.groupId });

export const connectKafka = async () => {
    const admin = kafka.admin();

    await admin.connect();
    await admin.createTopics({
        topics: [config.kafka.topic, config.kafka.commandTopic, config.kafka.commandResponseTopic].map(
            (topic) => ({ topic }),
        ),
    });
    await admin.disconnect();

    await producer.connect();

    console.log(`[gateway] Kafka producer ready: ${config.kafka.topic}`);
};

/**
 * Publishes a validated event (with its manifest) to the hot path.
 * Failures are logged, not thrown, so persistence to Bronze/Postgres is never blocked.
 */
export const publishTelemetry = async (event: ParsedGatewayEvent) => {
    try {
        await producer.send({
            topic: config.kafka.topic,
            messages: [{ key: event.deviceId, value: JSON.stringify(event) }],
        });
    } catch (error) {
        console.error("[gateway] Failed to publish to Kafka", error);
    }
};

/**
 * Passes each command from the Device service to onCommand, which forwards it to the device.
 * onFatal runs if the consumer stops for good: carrying on would drop every command without a word.
 */
export const consumeCommands = async (
    onCommand: (raw: string) => Promise<void>,
    onFatal: () => void,
) => {
    commandConsumer.on(commandConsumer.events.CRASH, ({ payload }) => {
        if (!payload.restart) {
            console.error("[gateway] Command consumer stopped", payload.error);
            onFatal();
        }
    });

    await commandConsumer.connect();
    await commandConsumer.subscribe({ topic: config.kafka.commandTopic, fromBeginning: false });
    await commandConsumer.run({
        eachMessage: async ({ message }) => {
            if (message.value) {
                await onCommand(message.value.toString());
            }
        },
    });

    console.log(`[gateway] Forwarding commands from: ${config.kafka.commandTopic}`);
};

/** Returns a device's response to the Device service. Throws if Kafka is unavailable. */
export const publishCommandResponse = async (response: ParsedCommandResponse) => {
    await producer.send({
        topic: config.kafka.commandResponseTopic,
        messages: [{ key: response.deviceId, value: JSON.stringify(response) }],
    });
};

export const disconnectKafka = async () => {
    await commandConsumer.disconnect();
    await producer.disconnect();
};
