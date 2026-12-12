package com.iotflow.streamprocessor;

import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;

import org.apache.kafka.clients.consumer.Consumer;
import org.apache.kafka.clients.consumer.ConsumerRecord;
import org.apache.kafka.common.TopicPartition;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.kafka.listener.ConsumerAwareRebalanceListener;
import org.springframework.kafka.support.Acknowledgment;
import org.springframework.stereotype.Component;

/**
 * Collects Silver records into batches and stores each batch when it is full or its flush interval has passed.
 *
 * <p>Offsets are committed only once the records before them are stored, so an event is never lost: after a crash or a
 * failed write Kafka delivers it again. Methods are synchronized because the flush timer runs on its own thread.
 */
@Component
public class TelemetryListener implements ConsumerAwareRebalanceListener {

    private static final Logger log = LoggerFactory.getLogger(TelemetryListener.class);

    private final EventTransformer transformer;
    private final SilverStore store;
    private final ScheduledExecutorService flushTimer;
    private final ProcessorProperties.Batch batch;

    private final List<TelemetryRecord> buffer = new ArrayList<>();
    /** Latest unacknowledged message per partition. Acknowledging it covers every earlier one. */
    private final Map<TopicPartition, Acknowledgment> pendingAcks = new HashMap<>();
    private ScheduledFuture<?> scheduledFlush;

    public TelemetryListener(EventTransformer transformer, SilverStore store, ScheduledExecutorService flushTimer,
            ProcessorProperties properties) {
        this.transformer = transformer;
        this.store = store;
        this.flushTimer = flushTimer;
        this.batch = properties.batch();
    }

    @KafkaListener(topics = "${iotflow.topic}")
    public synchronized void onMessage(ConsumerRecord<String, String> message, Acknowledgment ack) {
        if (buffer.size() >= batch.size()) {
            // The last write failed. If this one fails too, the exception makes Kafka redeliver this message later,
            // which keeps the buffer from growing while storage is down.
            flush();
        }

        bufferIfValid(message);
        pendingAcks.put(new TopicPartition(message.topic(), message.partition()), ack);

        if (buffer.isEmpty()) {
            acknowledgePending();
        } else if (buffer.size() >= batch.size()) {
            flushOrRetryLater();
        } else if (scheduledFlush == null) {
            scheduleFlush();
        }
    }

    /** Also called on shutdown, when the consumer gives up its partitions. */
    @Override
    public synchronized void onPartitionsRevokedBeforeCommit(Consumer<?, ?> consumer,
            Collection<TopicPartition> partitions) {
        try {
            flush();
        } catch (RuntimeException e) {
            log.error("Failed to write {} Silver record(s) before losing partitions; they will be redelivered",
                    buffer.size(), e);
            discard();
        }
    }

    /** Another consumer already owns the partitions and receives the uncommitted messages again. */
    @Override
    public synchronized void onPartitionsLost(Consumer<?, ?> consumer, Collection<TopicPartition> partitions) {
        discard();
    }

    private void bufferIfValid(ConsumerRecord<String, String> message) {
        if (message.value() == null) {
            return;
        }
        try {
            buffer.add(transformer.transform(message.value()));
        } catch (InvalidEventException e) {
            log.warn("Skipping invalid event at {}-{}@{}: {}", message.topic(), message.partition(), message.offset(),
                    e.getMessage());
        }
    }

    private synchronized void flushOrRetryLater() {
        try {
            flush();
        } catch (RuntimeException e) {
            log.error("Failed to write {} Silver record(s); retrying in {}", buffer.size(), batch.flushInterval(), e);
            scheduleFlush();
        }
    }

    private void flush() {
        if (!buffer.isEmpty()) {
            List<String> keys = store.writeBatch(buffer);
            log.info("Wrote {} Silver record(s): {}", buffer.size(), String.join(", ", keys));
        }
        acknowledgePending();
        discard();
    }

    private void acknowledgePending() {
        pendingAcks.values().forEach(Acknowledgment::acknowledge);
        pendingAcks.clear();
    }

    private void discard() {
        buffer.clear();
        pendingAcks.clear();
        cancelScheduledFlush();
    }

    private void scheduleFlush() {
        cancelScheduledFlush();
        scheduledFlush = flushTimer.schedule(this::flushOrRetryLater, batch.flushInterval().toMillis(),
                TimeUnit.MILLISECONDS);
    }

    private void cancelScheduledFlush() {
        if (scheduledFlush != null) {
            scheduledFlush.cancel(false);
            scheduledFlush = null;
        }
    }
}
