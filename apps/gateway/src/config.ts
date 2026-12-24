import "dotenv/config";

export const config = {
    mqttBrokerUrl: process.env.MQTT_BROKER_URL ?? "mqtt://localhost:1883",
    mqttTopic: process.env.MQTT_TOPIC ?? "iotflow/devices/+/telemetry",
    mqttCommandResponseTopic:
        process.env.MQTT_COMMAND_RESPONSE_TOPIC ?? "iotflow/devices/+/command-responses",

    kafka: {
        brokers: (process.env.KAFKA_BROKERS ?? "localhost:9092").split(","),
        topic: process.env.KAFKA_TOPIC ?? "iotflow.telemetry",
        commandTopic: process.env.KAFKA_COMMAND_TOPIC ?? "iotflow.commands",
        commandResponseTopic: process.env.KAFKA_COMMAND_RESPONSE_TOPIC ?? "iotflow.command-responses",
        groupId: process.env.KAFKA_GROUP_ID ?? "iotflow-gateway",
    },

    minio: {
        endpoint: process.env.MINIO_ENDPOINT ?? "localhost",
        port: parseInt(process.env.MINIO_PORT ?? "9000"),
        region: process.env.MINIO_REGION ?? "us-east-1",
        credentials: {
            accessKeyId: process.env.MINIO_ACCESS_KEY ?? "minioadmin",
            secretAccessKey: process.env.MINIO_SECRET_KEY ?? "minioadminpassword",
        },
        bucket: process.env.MINIO_BUCKET ?? "bronze",
    },
};
