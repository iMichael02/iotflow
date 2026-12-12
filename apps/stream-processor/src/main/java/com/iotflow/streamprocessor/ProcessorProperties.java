package com.iotflow.streamprocessor;

import java.net.URI;
import java.time.Duration;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties("iotflow")
public record ProcessorProperties(String topic, Minio minio, Batch batch) {

    public record Minio(String endpoint, int port, String region, String accessKey, String secretKey, String bucket) {

        URI uri() {
            return URI.create("http://" + endpoint + ":" + port);
        }
    }

    /** A batch is written when it holds {@code size} records or its first record is {@code flushInterval} old. */
    public record Batch(int size, Duration flushInterval) {
    }
}
