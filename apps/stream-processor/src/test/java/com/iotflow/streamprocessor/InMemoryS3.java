package com.iotflow.streamprocessor;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArrayList;

import org.apache.parquet.ParquetReadOptions;
import org.apache.parquet.conf.PlainParquetConfiguration;
import org.apache.parquet.example.data.Group;
import org.apache.parquet.example.data.simple.convert.GroupRecordConverter;
import org.apache.parquet.hadoop.ParquetFileReader;
import org.apache.parquet.io.ColumnIOFactory;
import org.apache.parquet.io.DelegatingSeekableInputStream;
import org.apache.parquet.io.InputFile;
import org.apache.parquet.io.RecordReader;
import org.apache.parquet.io.SeekableInputStream;
import org.apache.parquet.schema.MessageType;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.CreateBucketRequest;
import software.amazon.awssdk.services.s3.model.CreateBucketResponse;
import software.amazon.awssdk.services.s3.model.HeadBucketRequest;
import software.amazon.awssdk.services.s3.model.HeadBucketResponse;
import software.amazon.awssdk.services.s3.model.NoSuchBucketException;
import software.amazon.awssdk.services.s3.model.PutObjectRequest;
import software.amazon.awssdk.services.s3.model.PutObjectResponse;
import software.amazon.awssdk.services.s3.model.S3Exception;

/** S3 double that keeps objects in memory and can simulate an outage. */
class InMemoryS3 implements S3Client {

    record StoredObject(String key, Map<String, String> metadata, String contentType, byte[] body) {

        MessageType schema() {
            try (ParquetFileReader reader = open()) {
                return reader.getFileMetaData().getSchema();
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        List<Group> rows() {
            try (ParquetFileReader reader = open()) {
                MessageType schema = reader.getFileMetaData().getSchema();
                List<Group> rows = new ArrayList<>();
                for (var pages = reader.readNextRowGroup(); pages != null; pages = reader.readNextRowGroup()) {
                    RecordReader<Group> records = new ColumnIOFactory().getColumnIO(schema)
                            .getRecordReader(pages, new GroupRecordConverter(schema));
                    for (long i = 0; i < pages.getRowCount(); i++) {
                        rows.add(records.read());
                    }
                }
                return rows;
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        private ParquetFileReader open() throws IOException {
            return ParquetFileReader.open(new BytesInputFile(body),
                    ParquetReadOptions.builder(new PlainParquetConfiguration()).build());
        }
    }

    final Set<String> buckets = new HashSet<>();
    final List<StoredObject> objects = new CopyOnWriteArrayList<>();
    volatile boolean unavailable;

    @Override
    public HeadBucketResponse headBucket(HeadBucketRequest request) {
        failIfUnavailable();
        if (!buckets.contains(request.bucket())) {
            throw NoSuchBucketException.builder().statusCode(404).build();
        }
        return HeadBucketResponse.builder().build();
    }

    @Override
    public CreateBucketResponse createBucket(CreateBucketRequest request) {
        buckets.add(request.bucket());
        return CreateBucketResponse.builder().build();
    }

    @Override
    public PutObjectResponse putObject(PutObjectRequest request, RequestBody body) {
        failIfUnavailable();
        try (var stream = body.contentStreamProvider().newStream()) {
            objects.add(new StoredObject(request.key(), request.metadata(), request.contentType(),
                    stream.readAllBytes()));
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return PutObjectResponse.builder().build();
    }

    List<Group> rows() {
        return objects.stream().flatMap(object -> object.rows().stream()).toList();
    }

    private void failIfUnavailable() {
        if (unavailable) {
            throw S3Exception.builder().statusCode(503).message("storage unavailable").build();
        }
    }

    @Override
    public String serviceName() {
        return "s3";
    }

    @Override
    public void close() {
    }

    private record BytesInputFile(byte[] bytes) implements InputFile {

        @Override
        public long getLength() {
            return bytes.length;
        }

        @Override
        public SeekableInputStream newStream() {
            var source = new java.io.ByteArrayInputStream(bytes) {
                void seek(long position) {
                    pos = (int) position;
                }

                long position() {
                    return pos;
                }
            };
            return new DelegatingSeekableInputStream(source) {
                @Override
                public long getPos() {
                    return source.position();
                }

                @Override
                public void seek(long position) {
                    source.seek(position);
                }
            };
        }
    }
}
