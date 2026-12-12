import json
from datetime import datetime
from pathlib import Path

import pyarrow as pa
import pytest

from data_pipeline.aggregation import GOLD_SCHEMA_VERSION, aggregate_hourly
from silver import silver_table

# Shared with the TypeScript contract tests in packages/shared.
CONTRACT = json.loads(
    (Path(__file__).parents[3] / "packages/shared/fixtures/gold-contract.json").read_text()
)


def expected_gold() -> list[dict]:
    return [
        {**record, "windowStart": datetime.fromisoformat(record["windowStart"])}
        for record in CONTRACT["gold"]
    ]


def test_matches_the_shared_contract():
    gold = aggregate_hourly(silver_table(CONTRACT["silver"]))

    assert gold.to_pylist() == expected_gold()
    assert gold.column_names == list(CONTRACT["gold"][0])
    assert GOLD_SCHEMA_VERSION == CONTRACT["schemaVersion"]


def test_result_does_not_depend_on_the_order_of_silver_records():
    gold = aggregate_hourly(silver_table(CONTRACT["silver"][::-1]))

    assert gold.to_pylist() == expected_gold()


def test_conflicting_readings_for_one_timestamp_keep_the_first_received():
    reading = CONTRACT["silver"][0]
    late = {**reading, "temperature": 99, "receivedAt": "2026-11-03T12:00:00.000Z"}

    for records in ([reading, late], [late, reading]):
        assert aggregate_hourly(silver_table(records))["temperatureMax"].to_pylist() == [20]


def test_silver_written_before_a_measurement_was_added_counts_as_not_reported():
    older = silver_table(CONTRACT["silver"]).drop_columns(["watts"])

    power = [row for row in aggregate_hourly(older).to_pylist() if row["deviceId"] == "power-1"]

    assert power[0]["voltageAvg"] == 235
    assert power[0]["wattsCount"] is None and power[0]["wattsAvg"] is None


def test_a_measurement_gold_does_not_know_yet_is_ignored():
    newer = silver_table(CONTRACT["silver"])
    newer = newer.append_column("pressure", pa.array([1013.0] * newer.num_rows))

    assert aggregate_hourly(newer).to_pylist() == expected_gold()


def test_silver_without_a_required_column_is_an_error():
    with pytest.raises(ValueError, match="deviceId"):
        aggregate_hourly(silver_table(CONTRACT["silver"]).drop_columns(["deviceId"]))
