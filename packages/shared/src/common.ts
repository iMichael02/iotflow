import { z } from "zod";
import { CommandManifestSchema, ManifestSchema } from "./manifest.js";

export const GatewayEventBaseSchema = z.object({
    deviceId: z.string().min(1),

    recordedAt: z.iso.datetime(),
    receivedAt: z.iso.datetime(),

    topic: z.string().min(1),

    deviceType: z.string().min(1),

    data: z.unknown(),

    manifest: ManifestSchema.optional(),
});

export type GatewayEventBase = z.infer<typeof GatewayEventBaseSchema>;

/** A command for one device, published by the Device service and forwarded to the device by the gateway. */
export const DeviceCommandBaseSchema = z.object({
    commandId: z.uuid(),
    deviceId: z.string().min(1),
    deviceType: z.string().min(1),

    command: z.string().min(1),
    params: z.unknown(),

    issuedAt: z.iso.datetime(),
    /** The gateway drops a command it receives at or after this time, and the device ignores it. */
    expiresAt: z.iso.datetime(),

    manifest: CommandManifestSchema.optional(),
});

export type DeviceCommandBase = z.infer<typeof DeviceCommandBaseSchema>;

export const CommandResultSchema = z.object({
    status: z.enum(["succeeded", "failed"]),
    message: z.string().min(1).optional(),
});

export type CommandResult = z.infer<typeof CommandResultSchema>;

/** A device's answer to a command, matched to it by commandId. */
export const CommandResponseBaseSchema = z.object({
    commandId: z.uuid(),
    deviceId: z.string().min(1),

    result: z.unknown(),
    respondedAt: z.iso.datetime(),

    manifest: CommandManifestSchema.optional(),
});
