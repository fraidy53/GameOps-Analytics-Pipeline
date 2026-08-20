import json
import logging
import os
import time
from pathlib import Path

import psycopg
from kafka import KafkaConsumer


logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s %(levelname)s %(message)s",
)
LOGGER = logging.getLogger("gameops-analytics")

BROKERS = os.getenv("KAFKA_BROKERS", "kafka:9092").split(",")
TOPIC = os.getenv("KAFKA_TOPIC", "game-logs")
GROUP_ID = os.getenv("KAFKA_GROUP_ID", "gameops-analytics")
DATABASE_URL = os.getenv(
    "DATABASE_URL", "postgresql://gameops:gameops-local@postgres:5432/gameops"
)


def retry(label, factory, attempts=30, delay=2):
    last_error = None
    for attempt in range(1, attempts + 1):
        try:
            return factory()
        except Exception as error:  # startup retry is intentionally broad
            last_error = error
            LOGGER.warning("%s connection failed (%s/%s): %s", label, attempt, attempts, error)
            time.sleep(delay)
    raise RuntimeError(f"{label} did not become ready") from last_error


def connect_db():
    return psycopg.connect(DATABASE_URL, autocommit=True)


def connect_kafka():
    return KafkaConsumer(
        TOPIC,
        bootstrap_servers=BROKERS,
        group_id=GROUP_ID,
        enable_auto_commit=False,
        auto_offset_reset="earliest",
        value_deserializer=lambda raw: json.loads(raw.decode("utf-8")),
    )


def initialize_schema(connection):
    schema = Path(__file__).with_name("schema.sql").read_text(encoding="utf-8")
    with connection.cursor() as cursor:
        cursor.execute(schema)


def store_event(connection, event):
    with connection.cursor() as cursor:
        cursor.execute(
            """
            INSERT INTO game_events (
                event_id, event_type, user_id, game_id, platform, country,
                occurred_at, received_at, request_id, payload
            ) VALUES (
                %(event_id)s, %(event_type)s, %(user_id)s, %(game_id)s,
                %(platform)s, %(country)s, %(occurred_at)s, %(received_at)s,
                %(request_id)s, %(payload)s::jsonb
            )
            ON CONFLICT (event_id) DO NOTHING
            """,
            {
                "event_id": event["event_id"],
                "event_type": event["event_type"],
                "user_id": event["user_id"],
                "game_id": event["game_id"],
                "platform": event.get("platform"),
                "country": event.get("country"),
                "occurred_at": event["occurred_at"],
                "received_at": event.get("received_at"),
                "request_id": event.get("request_id"),
                "payload": json.dumps(event.get("payload", {})),
            },
        )
        return cursor.rowcount == 1


def main():
    db = retry("PostgreSQL", connect_db)
    initialize_schema(db)
    consumer = retry("Kafka", connect_kafka)
    LOGGER.info("consumer ready topic=%s group=%s", TOPIC, GROUP_ID)

    for message in consumer:
        try:
            inserted = store_event(db, message.value)
            consumer.commit()
            LOGGER.info(
                "event processed event_id=%s inserted=%s partition=%s offset=%s",
                message.value.get("event_id"), inserted, message.partition, message.offset,
            )
        except Exception:
            LOGGER.exception("event processing failed; offset is not committed")
            time.sleep(1)


if __name__ == "__main__":
    main()
