package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("KAFKA_BROKERS", "")
	t.Setenv("MAX_BODY_BYTES", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.KafkaTopic != "game-logs" || cfg.MaxInflight != 256 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestInvalidConfig(t *testing.T) {
	t.Setenv("MAX_BODY_BYTES", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected invalid MAX_BODY_BYTES error")
	}
}
