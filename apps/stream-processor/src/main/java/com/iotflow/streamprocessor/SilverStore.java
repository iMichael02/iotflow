package com.iotflow.streamprocessor;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.stream.Collectors;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.NoSuchBucketException;

/** Writes Silver records to object storage as Parquet, partitioned by day. */
public class SilverStore {

    /** Must match {@code SILVER_SCHEMA_VERSION} in packages/shared. */
    private static final String SILVER_SCHEMA_VERSION = "1.0.0";

    private static final Logger log = LoggerFactory.getLogger(SilverStore.class);

    private final S3Client s3;
    private final String bucket;

    public SilverStore(S3Client s3, String bucket) {
        this.s3 = s3;
        this.bucket = bucket;
    }

    public void ensureBucket() {
        try {
            s3.headBucket(request -> request.bucket(bucket));
        } catch (NoSuchBucketException e) {
            s3.createBucket(request -> request.bucket(bucket));
            log.info("Created Silver bucket: {}", bucket);
        }
    }

    /** Writes one Parquet object per UTC day of the readings in the batch. Returns the object keys. */
    public List<String> writeBatch(List<TelemetryRecord> records) {
        Map<String, List<TelemetryRecord>> partitions = records.stream().collect(Collectors.groupingBy(
                record -> "dt=" + record.timestamp().substring(0, 10), LinkedHashMap::new, Collectors.toList()));

        List<String> keys = new ArrayList<>();
        partitions.forEach((partition, partitionRecords) -> {
            String key = "silver/telemetry/%s/%d-%s.parquet"
                    .formatted(partition, System.currentTimeMillis(), UUID.randomUUID());

            // Self-describing, like Bronze objects: schema version and size travel with the object.
            s3.putObject(request -> request
                            .bucket(bucket)
                            .key(key)
                            .contentType("application/vnd.apache.parquet")
                            .metadata(Map.of(
                                    "schema-version", SILVER_SCHEMA_VERSION,
                                    "record-count", String.valueOf(partitionRecords.size()))),
                    RequestBody.fromBytes(SilverParquet.encode(partitionRecords)));
            keys.add(key);
        });
        return keys;
    }
}
