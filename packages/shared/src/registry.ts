import { z } from "zod";
import {
    DoorSchema,
    MotionSchema,
    PowerMeterSchema,
    SetPowerParamsSchema,
    TemperatureHumiditySchema,
} from "./individualSchemas.js";

export const DeviceSchemas = {
    temperature_humidity: TemperatureHumiditySchema,

    motion: MotionSchema,

    door: DoorSchema,

    power_meter: PowerMeterSchema,
};

export type DeviceType = keyof typeof DeviceSchemas;
export type DeviceData<T extends DeviceType> = z.infer<
    (typeof DeviceSchemas)[T]
>;

/** Commands each device type accepts, with the schema of their params. */
export const DeviceCommands = {
    temperature_humidity: { set_power: SetPowerParamsSchema },

    motion: { set_power: SetPowerParamsSchema },

    door: { set_power: SetPowerParamsSchema },

    power_meter: { set_power: SetPowerParamsSchema },
} satisfies Record<DeviceType, Record<string, z.ZodType>>;
