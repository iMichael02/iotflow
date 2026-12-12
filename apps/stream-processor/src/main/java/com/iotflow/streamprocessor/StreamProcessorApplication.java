package com.iotflow.streamprocessor;

import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;

import org.apache.kafka.clients.admin.NewTopic;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.kafka.config.TopicBuilder;
import org.springframework.kafka.listener.CommonErrorHandler;
import org.springframework.kafka.listener.DefaultErrorHandler;
import org.springframework.util.backoff.FixedBackOff;
import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;

@SpringBootApplication
@EnableConfigurationProperties(ProcessorProperties.class)
public class StreamProcessorApplication {

    public static void main(String[] args) {
        SpringApplication.run(StreamProcessorApplication.class, args);
    }

    @Bean
    NewTopic telemetryTopic(ProcessorProperties properties) {
        return TopicBuilder.name(properties.topic()).build();
    }

    @Bean
    S3Client s3Client(ProcessorProperties properties) {
        ProcessorProperties.Minio minio = properties.minio();
        return S3Client.builder()
                .endpointOverride(minio.uri())
                .region(Region.of(minio.region()))
                .credentialsProvider(StaticCredentialsProvider.create(
                        AwsBasicCredentials.create(minio.accessKey(), minio.secretKey())))
                .forcePathStyle(true)
                .build();
    }

    @Bean(initMethod = "ensureBucket")
    SilverStore silverStore(S3Client s3, ProcessorProperties properties) {
        return new SilverStore(s3, properties.minio().bucket());
    }

    /** Invalid events never get here, so a failure means storage is down: keep retrying rather than skip the event. */
    @Bean
    CommonErrorHandler retryUntilStorageRecovers() {
        return new DefaultErrorHandler(new FixedBackOff(1_000, FixedBackOff.UNLIMITED_ATTEMPTS));
    }

    /** {@code shutdownNow}, because the default would wait for a pending flush that the listener has already done. */
    @Bean(destroyMethod = "shutdownNow")
    ScheduledExecutorService flushTimer() {
        return Executors.newSingleThreadScheduledExecutor(Thread.ofPlatform().name("silver-flush").factory());
    }
}
