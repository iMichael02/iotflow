import {
    CommandResponseBaseSchema,
    CommandResultSchema,
    DeviceCommandBaseSchema,
    GatewayEventBaseSchema,
} from "./common.js";
import {
    buildCommandManifest,
    buildManifest,
    verifyCommandManifest,
    verifyManifest,
} from "./manifest.js";
import { DeviceCommands, DeviceSchemas, DeviceType } from "./registry.js";

export * from "./alert.js";
export * from "./common.js";
export * from "./gold.js";
export * from "./manifest.js";
export * from "./registry.js";
export * from "./silver.js";
export * from "./topics.js";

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

/**
 * Validates a device command: the device type must accept the command and its params.
 * A sender-supplied manifest is verified; one is injected when absent.
 */
export const parseDeviceCommand = (input: unknown) => {
    const base = DeviceCommandBaseSchema.parse(input);

    const commands = DeviceCommands[base.deviceType as DeviceType];

    if (!commands) {
        throw new Error(`Unsupported device type: ${base.deviceType}`);
    }

    const schema = Object.hasOwn(commands, base.command)
        ? commands[base.command as keyof typeof commands]
        : undefined;

    if (!schema) {
        throw new Error(`Unsupported command for ${base.deviceType}: ${base.command}`);
    }

    if (Date.parse(base.expiresAt) <= Date.parse(base.issuedAt)) {
        throw new Error("Command expiresAt must be after issuedAt");
    }

    if (base.manifest) {
        verifyCommandManifest(base.manifest, base, base.params);
    }

    return {
        ...base,
        manifest: base.manifest ?? buildCommandManifest(base, base.params),
        params: schema.parse(base.params),
    };
};

export type ParsedDeviceCommand = ReturnType<typeof parseDeviceCommand>;

export const isCommandExpired = (command: ParsedDeviceCommand, now: Date): boolean =>
    now.getTime() >= Date.parse(command.expiresAt);

/** Validates a device's response to a command, verifying or injecting its manifest like {@link parseDeviceCommand}. */
export const parseCommandResponse = (input: unknown) => {
    const base = CommandResponseBaseSchema.parse(input);

    if (base.manifest) {
        verifyCommandManifest(base.manifest, base, base.result);
    }

    return {
        ...base,
        manifest: base.manifest ?? buildCommandManifest(base, base.result),
        result: CommandResultSchema.parse(base.result),
    };
};

export type ParsedCommandResponse = ReturnType<typeof parseCommandResponse>;
