"""Silver to Gold: aggregates validated readings per device and UTC hour."""

import pyarrow as pa
import pyarrow.compute as pc

# Must match GOLD_SCHEMA_VERSION in packages/shared.
GOLD_SCHEMA_VERSION = "1.0.0"

_TIMESTAMP = pa.timestamp("ms", tz="UTC")
_NUMERIC_MEASUREMENTS = ("temperature", "humidity", "voltage", "current", "watts")

_REQUIRED_COLUMNS = {
    "deviceId": pa.string(),
    "deviceType": pa.string(),
    "timestamp": _TIMESTAMP,
    "receivedAt": _TIMESTAMP,
}
_OPTIONAL_COLUMNS = {
    **{name: pa.float64() for name in _NUMERIC_MEASUREMENTS},
    "detected": pa.bool_(),
    "state": pa.string(),
}

# Counterpart of TelemetryHourlySchema in packages/shared.
GOLD_SCHEMA = pa.schema(
    [
        pa.field("deviceId", pa.string(), nullable=False),
        pa.field("deviceType", pa.string(), nullable=False),
        pa.field("windowStart", _TIMESTAMP, nullable=False),
        pa.field("readingCount", pa.int64(), nullable=False),
        *(
            pa.field(f"{name}{aggregate}", pa.int64() if aggregate == "Count" else pa.float64())
            for name in _NUMERIC_MEASUREMENTS
            for aggregate in ("Count", "Min", "Max", "Avg")
        ),
        pa.field("motionDetectedCount", pa.int64()),
        pa.field("doorOpenCount", pa.int64()),
        pa.field("doorClosedCount", pa.int64()),
    ]
)


def select_silver_columns(silver: pa.Table) -> pa.Table:
    """Keeps the columns Gold uses, so Silver files with different schema versions can be combined.

    An optional column the file predates becomes null. A column added later is ignored until Gold
    learns about it.
    """
    missing = [name for name in _REQUIRED_COLUMNS if name not in silver.column_names]
    if missing:
        raise ValueError(f"Silver data lacks required column(s): {', '.join(missing)}")

    columns = {**_REQUIRED_COLUMNS, **_OPTIONAL_COLUMNS}
    return pa.table(
        {
            name: silver[name].cast(type_)
            if name in silver.column_names
            else pa.nulls(silver.num_rows, type_)
            for name, type_ in columns.items()
        }
    )


def aggregate_hourly(silver: pa.Table) -> pa.Table:
    """Returns one GOLD_SCHEMA row per device and hour, ordered by device and hour."""
    readings = _remove_duplicates(select_silver_columns(silver))

    readings = (
        readings.append_column("windowStart", pc.floor_temporal(readings["timestamp"], unit="hour"))
        .append_column("isDetected", readings["detected"].cast(pa.int64()))
        .append_column("isOpen", pc.equal(readings["state"], "open").cast(pa.int64()))
        .append_column("isClosed", pc.equal(readings["state"], "closed").cast(pa.int64()))
    )

    # Single-threaded, because the order floats are added in can change the last digit of an average.
    grouped = readings.group_by(["deviceId", "deviceType", "windowStart"], use_threads=False).aggregate(
        [
            ([], "count_all"),
            *(
                (name, function)
                for name in _NUMERIC_MEASUREMENTS
                for function in ("count", "min", "max", "mean")
            ),
            ("isDetected", "sum"),
            ("isOpen", "sum"),
            ("isClosed", "sum"),
        ]
    )

    columns = {
        "deviceId": grouped["deviceId"],
        "deviceType": grouped["deviceType"],
        "windowStart": grouped["windowStart"],
        "readingCount": grouped["count_all"],
        "motionDetectedCount": grouped["isDetected_sum"],
        "doorOpenCount": grouped["isOpen_sum"],
        "doorClosedCount": grouped["isClosed_sum"],
    }
    for name in _NUMERIC_MEASUREMENTS:
        count = grouped[f"{name}_count"]
        columns[f"{name}Count"] = pc.if_else(pc.equal(count, 0), None, count)
        columns[f"{name}Min"] = grouped[f"{name}_min"]
        columns[f"{name}Max"] = grouped[f"{name}_max"]
        columns[f"{name}Avg"] = grouped[f"{name}_mean"]

    gold = pa.table([columns[name] for name in GOLD_SCHEMA.names], schema=GOLD_SCHEMA)
    return gold.sort_by([("deviceId", "ascending"), ("deviceType", "ascending"), ("windowStart", "ascending")])


def _remove_duplicates(readings: pa.Table) -> pa.Table:
    """Keeps the first-received reading per device and timestamp. Silver is written at least once."""
    ordered = readings.append_column("row", pa.array(range(readings.num_rows), pa.int64())).sort_by(
        [(name, "ascending") for name in ("deviceId", "timestamp", "receivedAt", "row")]
    )
    ordered = ordered.set_column(
        ordered.column_names.index("row"), "row", pa.array(range(ordered.num_rows), pa.int64())
    )
    first = ordered.group_by(["deviceId", "timestamp"], use_threads=False).aggregate([("row", "min")])
    return ordered.take(first["row_min"].combine_chunks().sort())
