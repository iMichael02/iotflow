import {
    commandTopic,
    deviceIdFromTopic,
    isCommandExpired,
    parseCommandResponse,
    parseDeviceCommand,
    type ParsedCommandResponse,
} from "@iotflow/shared";

/**
 * Validates a command from Kafka and prepares it for the device's MQTT command topic, with its manifest.
 * Throws for an invalid or expired command: a command that arrives too late must not be carried out.
 */
export const forwardCommand = (raw: string, now: Date): { topic: string; payload: string } => {
    const command = parseDeviceCommand(JSON.parse(raw));

    if (isCommandExpired(command, now)) {
        throw new Error(`Command ${command.commandId} expired at ${command.expiresAt}`);
    }

    return { topic: commandTopic(command.deviceId), payload: JSON.stringify(command) };
};

/** Validates a device's response to a command. A device may only answer on its own topic. */
export const receiveCommandResponse = (topic: string, raw: string): ParsedCommandResponse => {
    const response = parseCommandResponse(JSON.parse(raw));

    if (deviceIdFromTopic(topic) !== response.deviceId) {
        throw new Error(`Response deviceId ${response.deviceId} does not match topic ${topic}`);
    }

    return response;
};
