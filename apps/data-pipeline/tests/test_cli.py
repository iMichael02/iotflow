from datetime import date

import pytest

from data_pipeline.__main__ import parse_day

TODAY = date(2026, 3, 1)


def test_aggregates_the_given_day():
    assert parse_day(["2026-02-10"], TODAY) == date(2026, 2, 10)


def test_defaults_to_yesterday_the_latest_complete_day():
    assert parse_day([], TODAY) == date(2026, 2, 28)


def test_rejects_something_that_is_not_a_date():
    with pytest.raises(SystemExit):
        parse_day(["10/02/2026"], TODAY)
