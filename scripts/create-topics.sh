#!/usr/bin/env bash
set -euo pipefail

/opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 \
  --create \
  --if-not-exists \
  --topic "${KAFKA_TOPIC}" \
  --partitions "${KAFKA_PARTITIONS}" \
  --replication-factor 1 \
  --config "retention.ms=${KAFKA_RETENTION_MS}" \
  --config min.insync.replicas=1

/opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:9092 \
  --describe \
  --topic "${KAFKA_TOPIC}"

