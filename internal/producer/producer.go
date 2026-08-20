package producer

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Producer interface {
	Publish(ctx context.Context, key []byte, value []byte) error
	Ping(ctx context.Context) error
	Close()
}

type Kafka struct {
	client *kgo.Client
	topic  string
}

func NewKafka(brokers []string, topic string, maxBufferedRecords int) (*Kafka, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID("gameops-ingestion-api"),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.MaxProduceRequestsInflightPerBroker(1),
		kgo.MaxBufferedRecords(maxBufferedRecords),
		kgo.ProducerBatchMaxBytes(1<<20),
		kgo.ProducerLinger(5_000_000),
		kgo.RecordRetries(5),
	)
	if err != nil {
		return nil, err
	}
	return &Kafka{client: client, topic: topic}, nil
}

func (k *Kafka) Publish(ctx context.Context, key []byte, value []byte) error {
	record := &kgo.Record{Topic: k.topic, Key: key, Value: value}
	result := k.client.ProduceSync(ctx, record)
	return result.FirstErr()
}

func (k *Kafka) Ping(ctx context.Context) error {
	return k.client.Ping(ctx)
}

func (k *Kafka) Close() {
	k.client.Close()
}
