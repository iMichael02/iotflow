/** MQTT topics of one device. Telemetry is published on `iotflow/devices/{deviceId}/telemetry`. */
const PREFIX = "iotflow/devices/";

export const commandTopic = (deviceId: string) => `${PREFIX}${deviceId}/commands`;

export const commandResponseTopic = (deviceId: string) => `${PREFIX}${deviceId}/command-responses`;

/** The device ID in a per-device topic, or undefined for any other topic. */
export const deviceIdFromTopic = (topic: string): string | undefined => {
    const match = /^iotflow\/devices\/([^/]+)\/[^/]+$/.exec(topic);

    return match?.[1];
};
