import { GatewayEventBaseSchema } from "./common.js";
import { buildManifest, verifyManifest } from "./manifest.js";
import { DeviceSchemas, DeviceType } from "./registry.js";

export * from "./alert.js";
export * from "./gold.js";
export * from "./manifest.js";
export * from "./registry.js";
export * from "./silver.js";

export const parseGatewayEvent = (input: unknown) => {
    const baseEvent = GatewayEventBaseSchema.parse(input);

    const schema = DeviceSchemas[baseEvent.deviceType as DeviceType];

    if (!schema) {
        throw new Error(`Unsupported device type: ${baseEvent.deviceType}`);
    }

    // Validate a device-supplied manifest, or inject one when absent.
    // The checksum covers the raw data, so it is checked before schema parsing strips keys.
    const manifest = baseEvent.manifest ?? buildManifest(baseEvent);

    if (baseEvent.manifest) {
        verifyManifest(baseEvent.manifest, baseEvent);
    }

    const data = schema.parse(baseEvent.data);

    return {
        ...baseEvent,
        manifest,
        data,
    };
};

export type ParsedGatewayEvent = ReturnType<typeof parseGatewayEvent>;
