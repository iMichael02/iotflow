"""Builds one day of the Gold layer from the Silver layer."""

import io
import json
import logging
from datetime import date

import pyarrow as pa
import pyarrow.parquet as pq
from botocore.exceptions import ClientError

from data_pipeline.aggregation import GOLD_SCHEMA_VERSION, aggregate_hourly, select_silver_columns

log = logging.getLogger(__name__)


def build_gold_day(s3, silver_bucket: str, gold_bucket: str, day: date) -> str | None:
    """Aggregates a UTC day of Silver data and returns the Gold object key, or None without data.

    Each day is a single object with a fixed key, so running a day again replaces it.
    """
    source_keys = _list_keys(s3, silver_bucket, f"silver/telemetry/dt={day}/")
    if not source_keys:
        log.warning("No Silver data for %s; nothing written", day)
        return None

    silver = pa.concat_tables([_read_silver(s3, silver_bucket, key) for key in source_keys])
    gold = aggregate_hourly(silver)

    # Lineage lives in the file because S3 object metadata is limited to 2 KB.
    manifest = {
        "schemaVersion": GOLD_SCHEMA_VERSION,
        "date": str(day),
        "sourceBucket": silver_bucket,
        "sourceObjects": source_keys,
    }
    body = io.BytesIO()
    pq.write_table(gold.replace_schema_metadata({"iotflow.manifest": json.dumps(manifest)}), body)

    key = f"gold/telemetry-hourly/dt={day}/telemetry-hourly.parquet"
    _ensure_bucket(s3, gold_bucket)
    s3.put_object(
        Bucket=gold_bucket,
        Key=key,
        Body=body.getvalue(),
        ContentType="application/vnd.apache.parquet",
        Metadata={"schema-version": GOLD_SCHEMA_VERSION, "record-count": str(gold.num_rows)},
    )
    log.info(
        "Aggregated %d Silver record(s) from %d object(s) into %d Gold record(s): %s",
        silver.num_rows,
        len(source_keys),
        gold.num_rows,
        key,
    )
    return key


def _list_keys(s3, bucket: str, prefix: str) -> list[str]:
    pages = s3.get_paginator("list_objects_v2").paginate(Bucket=bucket, Prefix=prefix)
    return sorted(item["Key"] for page in pages for item in page.get("Contents", []))


def _read_silver(s3, bucket: str, key: str) -> pa.Table:
    body = s3.get_object(Bucket=bucket, Key=key)["Body"].read()
    try:
        return select_silver_columns(pq.read_table(io.BytesIO(body)))
    except (pa.ArrowException, ValueError) as error:
        raise ValueError(f"Cannot read Silver object {key}: {error}") from error


def _ensure_bucket(s3, bucket: str) -> None:
    try:
        s3.head_bucket(Bucket=bucket)
    except ClientError as error:
        if error.response["ResponseMetadata"]["HTTPStatusCode"] != 404:
            raise
        s3.create_bucket(Bucket=bucket)
        log.info("Created Gold bucket: %s", bucket)
