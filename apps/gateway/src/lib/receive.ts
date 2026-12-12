import { parseGatewayEvent, type ParsedGatewayEvent } from "@iotflow/shared";

/**
 * Parses a device message and records when and where the gateway received it.
 * Any `receivedAt` or `topic` the device sent is replaced, so latency never depends on its clock.
 */
export const receiveEvent = (
    topic: string,
    rawPayload: string,
    receivedAt: Date,
): ParsedGatewayEvent =>
    parseGatewayEvent({
        ...JSON.parse(rawPayload),
        receivedAt: receivedAt.toISOString(),
        topic,
    });
