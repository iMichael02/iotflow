"""Command line entry point: python -m data_pipeline [YYYY-MM-DD]"""

import argparse
import logging
import os
import sys
from datetime import UTC, date, datetime, timedelta

import boto3
from botocore.config import Config
from dotenv import load_dotenv

from data_pipeline.job import build_gold_day


def parse_day(argv: list[str], today: date) -> date:
    parser = argparse.ArgumentParser(
        prog="data_pipeline", description="Aggregate one UTC day of Silver telemetry into Gold."
    )
    parser.add_argument(
        "day",
        nargs="?",
        type=date.fromisoformat,
        default=today - timedelta(days=1),
        help="day to aggregate as YYYY-MM-DD (default: yesterday)",
    )
    return parser.parse_args(argv).day


def main() -> None:
    logging.basicConfig(level=logging.INFO, format="[data-pipeline] %(message)s")
    load_dotenv(".env")
    day = parse_day(sys.argv[1:], datetime.now(UTC).date())

    endpoint = os.getenv("MINIO_ENDPOINT", "localhost")
    s3 = boto3.client(
        "s3",
        endpoint_url=f"http://{endpoint}:{os.getenv('MINIO_PORT', '9000')}",
        region_name=os.getenv("MINIO_REGION", "us-east-1"),
        aws_access_key_id=os.getenv("MINIO_ACCESS_KEY", "minioadmin"),
        aws_secret_access_key=os.getenv("MINIO_SECRET_KEY", "minioadminpassword"),
        config=Config(s3={"addressing_style": "path"}),
    )
    build_gold_day(
        s3,
        silver_bucket=os.getenv("MINIO_SILVER_BUCKET", "silver"),
        gold_bucket=os.getenv("MINIO_GOLD_BUCKET", "gold"),
        day=day,
    )


if __name__ == "__main__":
    main()
