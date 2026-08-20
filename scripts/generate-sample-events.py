#!/usr/bin/env python3
import argparse
import json
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone


API_URL = "http://localhost:8080/api/v1/logs"
BASE_DATE = (datetime.now(timezone.utc) - timedelta(days=7)).replace(
    hour=12, minute=0, second=0, microsecond=0
)


def publish(event):
    request = urllib.request.Request(
        API_URL,
        data=json.dumps(event).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(request, timeout=10) as response:
        if response.status != 202:
            raise RuntimeError(f"unexpected status: {response.status}")


def event(event_id, event_type, user_id, day, payload):
    return {
        "event_id": event_id,
        "event_type": event_type,
        "user_id": user_id,
        "game_id": "demo-game",
        "platform": "android" if int(user_id.split("-")[-1]) % 2 else "ios",
        "country": "KR",
        "occurred_at": (BASE_DATE + timedelta(days=day)).isoformat().replace("+00:00", "Z"),
        "payload": payload,
    }


def build_events():
    events = []
    for number in range(1, 11):
        user = f"user-{number}"
        events.append(event(f"login-{number}-d0", "login", user, 0, {"source": "sample"}))
        events.append(event(f"session-{number}-d0", "session_end", user, 0, {"duration_seconds": 180 + number * 12}))

        if number <= 7:
            events.append(event(f"login-{number}-d1", "login", user, 1, {"source": "sample"}))
        if number <= 4:
            events.append(event(f"login-{number}-d7", "login", user, 7, {"source": "sample"}))
        if number in (1, 2, 3):
            events.append(event(f"purchase-{number}-d1", "purchase", user, 1, {"amount": 4900 + number * 1000, "currency": "KRW"}))
    return events


def main():
    parser = argparse.ArgumentParser(description="Generate virtual game events for local testing")
    parser.add_argument(
        "--run-id",
        default="",
        help="Optional prefix that makes event_id values unique for a test run",
    )
    args = parser.parse_args()
    events = build_events()
    for index, item in enumerate(events, start=1):
        if args.run_id:
            item["event_id"] = f"{args.run_id}-{item['event_id']}"
        try:
            publish(item)
            print(f"[{index}/{len(events)}] accepted {item['event_id']}")
        except urllib.error.HTTPError as error:
            print(error.read().decode("utf-8"))
            raise
        time.sleep(0.03)
    print(f"published {len(events)} sample events")


if __name__ == "__main__":
    main()
