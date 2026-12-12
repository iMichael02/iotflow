"""Builds Silver data with the Parquet schema the stream processor writes."""

import io
from datetime import datetime

import pyarrow as pa
import pyarrow.parquet as pq

_TIMESTAMP = pa.timestamp("ms", tz="UTC")

SILVER_SCHEMA = pa.schema(
    [
        pa.field("deviceId", pa.string(), nullable=False),
        pa.field("deviceType", pa.string(), nullable=False),
        pa.field("schemaVersion", pa.string(), nullable=False),
        pa.field("timestamp", _TIMESTAMP, nullable=False),
        pa.field("receivedAt", _TIMESTAMP, nullable=False),
        pa.field("temperature", pa.float64()),
        pa.field("humidity", pa.float64()),
        pa.field("detected", pa.bool_()),
        pa.field("state", pa.string()),
        pa.field("voltage", pa.float64()),
        pa.field("current", pa.float64()),
        pa.field("watts", pa.float64()),
    ]
)


def silver_table(records: list[dict]) -> pa.Table:
    parsed = [
        {
            **record,
            "timestamp": datetime.fromisoformat(record["timestamp"]),
            "receivedAt": datetime.fromisoformat(record["receivedAt"]),
        }
        for record in records
    ]
    return pa.Table.from_pylist(parsed, schema=SILVER_SCHEMA)


def parquet(table: pa.Table) -> bytes:
    buffer = io.BytesIO()
    pq.write_table(table, buffer)
    return buffer.getvalue()
