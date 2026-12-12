package com.iotflow.streamprocessor;

import static org.apache.parquet.schema.LogicalTypeAnnotation.stringType;
import static org.apache.parquet.schema.LogicalTypeAnnotation.timestampType;
import static org.apache.parquet.schema.PrimitiveType.PrimitiveTypeName.BINARY;
import static org.apache.parquet.schema.PrimitiveType.PrimitiveTypeName.BOOLEAN;
import static org.apache.parquet.schema.PrimitiveType.PrimitiveTypeName.DOUBLE;
import static org.apache.parquet.schema.PrimitiveType.PrimitiveTypeName.INT64;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.time.LocalDateTime;
import java.time.ZoneOffset;
import java.util.List;

import org.apache.parquet.conf.PlainParquetConfiguration;
import org.apache.parquet.example.data.Group;
import org.apache.parquet.example.data.simple.SimpleGroupFactory;
import org.apache.parquet.hadoop.ParquetWriter;
import org.apache.parquet.hadoop.example.ExampleParquetWriter;
import org.apache.parquet.io.DelegatingPositionOutputStream;
import org.apache.parquet.io.OutputFile;
import org.apache.parquet.io.PositionOutputStream;
import org.apache.parquet.schema.LogicalTypeAnnotation.TimeUnit;
import org.apache.parquet.schema.MessageType;
import org.apache.parquet.schema.Types;

/** Encodes Silver records as a single in-memory Parquet file. */
final class SilverParquet {

    private static final MessageType SCHEMA = Types.buildMessage()
            .required(BINARY).as(stringType()).named("deviceId")
            .required(BINARY).as(stringType()).named("deviceType")
            .required(BINARY).as(stringType()).named("schemaVersion")
            .required(INT64).as(timestampType(true, TimeUnit.MILLIS)).named("timestamp")
            .required(INT64).as(timestampType(true, TimeUnit.MILLIS)).named("receivedAt")
            .optional(DOUBLE).named("temperature")
            .optional(DOUBLE).named("humidity")
            .optional(BOOLEAN).named("detected")
            .optional(BINARY).as(stringType()).named("state")
            .optional(DOUBLE).named("voltage")
            .optional(DOUBLE).named("current")
            .optional(DOUBLE).named("watts")
            .named("root");

    private SilverParquet() {
    }

    static byte[] encode(List<TelemetryRecord> records) {
        InMemoryOutputFile file = new InMemoryOutputFile();
        SimpleGroupFactory rows = new SimpleGroupFactory(SCHEMA);

        try (ParquetWriter<Group> writer = ExampleParquetWriter.builder(file)
                .withConf(new PlainParquetConfiguration())
                .withType(SCHEMA)
                .build()) {
            for (TelemetryRecord record : records) {
                writer.write(toRow(record, rows.newGroup()));
            }
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return file.bytes.toByteArray();
    }

    private static Group toRow(TelemetryRecord record, Group row) {
        row.add("deviceId", record.deviceId());
        row.add("deviceType", record.deviceType());
        row.add("schemaVersion", record.schemaVersion());
        row.add("timestamp", toEpochMillis(record.timestamp()));
        row.add("receivedAt", toEpochMillis(record.receivedAt()));
        addIfReported(row, "temperature", record.temperature());
        addIfReported(row, "humidity", record.humidity());
        if (record.detected() != null) {
            row.add("detected", record.detected());
        }
        if (record.state() != null) {
            row.add("state", record.state());
        }
        addIfReported(row, "voltage", record.voltage());
        addIfReported(row, "current", record.current());
        addIfReported(row, "watts", record.watts());
        return row;
    }

    private static void addIfReported(Group row, String column, Double value) {
        if (value != null) {
            row.add(column, value);
        }
    }

    /** The contract allows any number of fraction digits; java.time stops at nine and the column holds three. */
    private static long toEpochMillis(String timestamp) {
        String truncated = timestamp.replaceFirst("(\\.\\d{3})\\d+Z$", "$1Z");
        return LocalDateTime.parse(truncated.substring(0, truncated.length() - 1))
                .toInstant(ZoneOffset.UTC).toEpochMilli();
    }

    private static final class InMemoryOutputFile implements OutputFile {

        private final ByteArrayOutputStream bytes = new ByteArrayOutputStream();

        @Override
        public PositionOutputStream create(long blockSizeHint) {
            return new DelegatingPositionOutputStream(bytes) {
                @Override
                public long getPos() {
                    return bytes.size();
                }
            };
        }

        @Override
        public PositionOutputStream createOrOverwrite(long blockSizeHint) {
            bytes.reset();
            return create(blockSizeHint);
        }

        @Override
        public boolean supportsBlockSize() {
            return false;
        }

        @Override
        public long defaultBlockSize() {
            return 0;
        }
    }
}
