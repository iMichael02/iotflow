import io
import json
from datetime import date

import boto3
import pyarrow as pa
import pyarrow.parquet as pq
import pytest
from moto import mock_aws

from data_pipeline.job import build_gold_day
from silver import parquet, silver_table

DAY = date(2026, 11, 3)
GOLD_KEY = "gold/telemetry-hourly/dt=2026-11-03/telemetry-hourly.parquet"


@pytest.fixture
def s3():
    with mock_aws():
        client = boto3.client(
            "s3", region_name="us-east-1", aws_access_key_id="test", aws_secret_access_key="test"
        )
        client.create_bucket(Bucket="silver")
        yield client


def reading(time: str, temperature: float, day: str = "2026-11-03") -> dict:
    timestamp = f"{day}T{time}.000Z"
    return {
        "deviceId": "th-1",
        "deviceType": "temperature_humidity",
        "schemaVersion": "1.0.0",
        "timestamp": timestamp,
        "receivedAt": timestamp,
        "temperature": temperature,
        "humidity": 50,
    }


def put_silver(s3, name: str, table: pa.Table, day: str = "2026-11-03") -> str:
    key = f"silver/telemetry/dt={day}/{name}.parquet"
    s3.put_object(Bucket="silver", Key=key, Body=parquet(table))
    return key


def build(s3) -> str | None:
    return build_gold_day(s3, "silver", "gold", DAY)


def gold_keys(s3) -> list[str]:
    return [item["Key"] for item in s3.list_objects_v2(Bucket="gold").get("Contents", [])]


def read_gold(s3) -> pa.Table:
    return pq.read_table(io.BytesIO(s3.get_object(Bucket="gold", Key=GOLD_KEY)["Body"].read()))


def test_combines_the_silver_files_of_the_requested_day_only(s3):
    put_silver(s3, "1", silver_table([reading("08:00:00", 20)]))
    put_silver(s3, "2", silver_table([reading("08:30:00", 30), reading("08:00:00", 20)]))
    put_silver(s3, "3", silver_table([reading("08:00:00", 99, "2026-11-04")]), day="2026-11-04")

    assert build(s3) == GOLD_KEY

    [row] = read_gold(s3).to_pylist()
    assert (row["readingCount"], row["temperatureAvg"], row["temperatureMax"]) == (2, 25, 30)


def test_gold_object_describes_itself(s3):
    put_silver(s3, "1", silver_table([reading("08:00:00", 20), reading("09:00:00", 20)]))

    build(s3)

    gold = s3.head_object(Bucket="gold", Key=GOLD_KEY)
    assert gold["Metadata"] == {"schema-version": "1.0.0", "record-count": "2"}
    assert gold["ContentType"] == "application/vnd.apache.parquet"


def test_gold_object_lists_the_silver_objects_it_was_built_from(s3):
    keys = [put_silver(s3, name, silver_table([reading("08:00:00", 20)])) for name in ("1", "2")]

    build(s3)

    manifest = json.loads(read_gold(s3).schema.metadata[b"iotflow.manifest"])
    assert manifest == {
        "schemaVersion": "1.0.0",
        "date": "2026-11-03",
        "sourceBucket": "silver",
        "sourceObjects": keys,
    }


def test_rebuilding_a_day_replaces_it(s3):
    put_silver(s3, "1", silver_table([reading("08:00:00", 20)]))
    build(s3)
    first = read_gold(s3)

    build(s3)
    assert read_gold(s3).equals(first, check_metadata=True)

    put_silver(s3, "2-late", silver_table([reading("08:30:00", 30)]))
    build(s3)
    assert read_gold(s3)["readingCount"].to_pylist() == [2]
    assert gold_keys(s3) == [GOLD_KEY]


def test_combines_silver_files_from_before_and_after_a_column_was_added(s3):
    before = silver_table([reading("08:00:00", 20)])
    after = silver_table([reading("08:30:00", 30)])
    put_silver(s3, "1-before-watts", before.drop_columns(["watts"]))
    put_silver(s3, "2-with-pressure", after.append_column("pressure", pa.array([1013.0])))

    build(s3)

    [row] = read_gold(s3).to_pylist()
    assert (row["readingCount"], row["temperatureAvg"], row["wattsCount"]) == (2, 25, None)


def test_reads_days_with_more_objects_than_one_listing_returns(s3):
    for second in range(1001):
        time = f"08:{second // 60:02}:{second % 60:02}"
        put_silver(s3, f"{second:04}", silver_table([reading(time, 20)]))

    build(s3)

    assert read_gold(s3)["readingCount"].to_pylist() == [1001]


def test_writes_nothing_for_a_day_without_silver_data(s3):
    assert build(s3) is None
    assert "gold" not in [bucket["Name"] for bucket in s3.list_buckets()["Buckets"]]


def test_uses_an_existing_gold_bucket(s3):
    s3.create_bucket(Bucket="gold")
    put_silver(s3, "1", silver_table([reading("08:00:00", 20)]))

    assert build(s3) == GOLD_KEY
