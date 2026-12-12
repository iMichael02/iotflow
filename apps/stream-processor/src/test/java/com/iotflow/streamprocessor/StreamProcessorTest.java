package com.iotflow.streamprocessor;

import static org.assertj.core.api.Assertions.assertThat;
import static org.awaitility.Awaitility.await;

import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import org.apache.kafka.clients.admin.Admin;
import org.apache.kafka.clients.producer.KafkaProducer;
import org.apache.kafka.clients.producer.ProducerRecord;
import org.apache.kafka.common.TopicPartition;
import org.apache.kafka.common.serialization.StringSerializer;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.support.GenericApplicationContext;
import org.springframework.kafka.test.EmbeddedKafkaBroker;
import org.springframework.kafka.test.EmbeddedKafkaKraftBroker;
import software.amazon.awssdk.services.s3.S3Client;

/** Runs the whole application against an embedded Kafka broker. Only object storage is replaced. */
@ExtendWith(OutputCaptureExtension.class)
class StreamProcessorTest {

    private static final Duration NEVER = Duration.ofHours(1);

    private static EmbeddedKafkaBroker broker;
    private static KafkaProducer<String, String> producer;
    private static Admin admin;

    private final InMemoryS3 s3 = new InMemoryS3();
    private final String topic = "telemetry-" + UUID.randomUUID();
    private ConfigurableApplicationContext app;

    @BeforeAll
    static void startKafka() {
        broker = new EmbeddedKafkaKraftBroker(1, 1);
        broker.afterPropertiesSet();
        Map<String, Object> connection = Map.of("bootstrap.servers", broker.getBrokersAsString());
        producer = new KafkaProducer<>(connection, new StringSerializer(), new StringSerializer());
        admin = Admin.create(connection);
    }

    @AfterAll
    static void stopKafka() {
        producer.close();
        admin.close();
        broker.destroy();
    }

    @AfterEach
    void stopApp() {
        if (app != null) {
            app.close();
        }
    }

    @Test
    void writesABatchWhenItIsFull() {
        start(3, NEVER);

        send(door("a"), door("b"), door("c"), door("d"));

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a", "b", "c"));
        assertThat(s3.objects).hasSize(1);
        awaitCommitted(3);
    }

    @Test
    void writesAnIncompleteBatchAfterTheFlushInterval() {
        start(100, Duration.ofMillis(300));

        send(door("a"));

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a"));
        awaitCommitted(1);
    }

    @Test
    void logsAndSkipsInvalidEvents(CapturedOutput output) {
        start(2, NEVER);

        send(door("a"), "{not json", null, door("b"));

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a", "b"));
        assertThat(output).contains("Skipping invalid event at " + topic + "-0@1: Event is not valid JSON");
        awaitCommitted(4);
    }

    @Test
    void movesPastInvalidEventsWhenNothingIsBuffered() {
        start(100, NEVER);

        send("{not json");

        awaitCommitted(1);
    }

    @Test
    void commitsOnlyStoredEventsAndStoresTheRestOnShutdown(CapturedOutput output) {
        start(100, NEVER);

        send(door("a"), door("b"), "{not json");

        await().until(() -> output.getOut().contains("Skipping invalid event"));
        await().during(Duration.ofSeconds(1)).until(() -> committed() == 0);
        assertThat(s3.objects).isEmpty();

        app.close();

        assertThat(storedDevices()).containsExactly("a", "b");
        assertThat(committed()).isEqualTo(3);
    }

    @Test
    void storesEveryEventOnceAfterAnOutage(CapturedOutput output) {
        start(2, Duration.ofMillis(500));
        s3.unavailable = true;

        send(door("a"), door("b"), door("c"), door("d"), door("e"));
        await().until(() -> output.getAll().contains("Failed to write"));
        assertThat(committed()).isZero();
        s3.unavailable = false;

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a", "b", "c", "d", "e"));
        awaitCommitted(5);
    }

    @Test
    void retriesAFullBatchWithoutNeedingNewEvents(CapturedOutput output) {
        start(2, Duration.ofMillis(500));
        s3.unavailable = true;

        send(door("a"), door("b"));
        await().until(() -> output.getAll().contains("Failed to write"));
        s3.unavailable = false;

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a", "b"));
    }

    @Test
    void eventsThatCouldNotBeStoredOnShutdownAreProcessedAfterRestart(CapturedOutput output) {
        start(100, NEVER);
        send(door("a"), "{not json");
        await().until(() -> output.getOut().contains("Skipping invalid event"));

        s3.unavailable = true;
        app.close();
        s3.unavailable = false;
        assertThat(s3.objects).isEmpty();

        start(1, NEVER);

        await().untilAsserted(() -> assertThat(storedDevices()).containsExactly("a"));
    }

    private void start(int batchSize, Duration flushInterval) {
        app = new SpringApplicationBuilder(StreamProcessorApplication.class)
                .initializers(context -> ((GenericApplicationContext) context).registerBean(
                        "inMemoryS3", S3Client.class, () -> s3, definition -> definition.setPrimary(true)))
                .run("--KAFKA_BROKERS=" + broker.getBrokersAsString(),
                        "--KAFKA_TOPIC=" + topic,
                        "--KAFKA_GROUP_ID=" + topic,
                        "--MINIO_SILVER_BUCKET=silver",
                        "--SILVER_BATCH_SIZE=" + batchSize,
                        "--SILVER_FLUSH_INTERVAL_MS=" + flushInterval.toMillis());
    }

    private void send(String... messages) {
        for (String message : messages) {
            producer.send(new ProducerRecord<>(topic, message));
        }
        producer.flush();
    }

    private static String door(String deviceId) {
        return """
                {"deviceId": "%s", "deviceType": "door", "topic": "t", "data": {"state": "open"},
                 "recordedAt": "2026-11-03T08:00:00.000Z", "receivedAt": "2026-11-03T08:00:00.120Z"}"""
                .formatted(deviceId);
    }

    private List<String> storedDevices() {
        return s3.rows().stream().map(row -> row.getString("deviceId", 0)).toList();
    }

    private void awaitCommitted(long offset) {
        await().untilAsserted(() -> assertThat(committed()).isEqualTo(offset));
    }

    /** The offset the group would resume from after a crash. */
    private long committed() throws RuntimeException {
        try {
            var offset = admin.listConsumerGroupOffsets(topic).partitionsToOffsetAndMetadata().get()
                    .get(new TopicPartition(topic, 0));
            return offset == null ? 0 : offset.offset();
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }
}
