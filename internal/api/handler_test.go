package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeProducer struct {
	publishErr error
	pingErr    error
	key        []byte
	value      []byte
}

func (f *fakeProducer) Publish(_ context.Context, key, value []byte) error {
	f.key = append([]byte(nil), key...)
	f.value = append([]byte(nil), value...)
	return f.publishErr
}
func (f *fakeProducer) Ping(context.Context) error { return f.pingErr }
func (f *fakeProducer) Close()                     {}

func newTestHandler(p *fakeProducer, maxBody int64) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(p, logger, "game-logs", maxBody, time.Second, 2)
}

const validBody = `{"event_id":"test-001","event_type":"level_completed","user_id":"user-123","game_id":"test-game","occurred_at":"2026-08-07T12:34:56Z","payload":{"level":10}}`

func TestLogsAccepted(t *testing.T) {
	p := &fakeProducer{}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/logs", strings.NewReader(validBody))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newTestHandler(p, 1024).ServeHTTP(w, r)

	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", w.Code, w.Body.String())
	}
	if string(p.key) != "user-123" {
		t.Fatalf("expected user_id key, got %q", p.key)
	}
	if !strings.Contains(string(p.value), `"received_at"`) || !strings.Contains(string(p.value), `"request_id"`) {
		t.Fatalf("enriched fields missing: %s", p.value)
	}
}

func TestValidationErrors(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		body        string
		maxBody     int64
		want        int
	}{
		{"content type", "text/plain", validBody, 1024, http.StatusUnsupportedMediaType},
		{"invalid json", "application/json", `{`, 1024, http.StatusBadRequest},
		{"missing field", "application/json", `{"event_id":"x","payload":{}}`, 1024, http.StatusBadRequest},
		{"invalid timestamp", "application/json", `{"event_id":"x","event_type":"x","user_id":"x","game_id":"x","occurred_at":"y","payload":{}}`, 1024, http.StatusBadRequest},
		{"body too large", "application/json", validBody, 10, http.StatusRequestEntityTooLarge},
		{"unknown field", "application/json", `{"event_id":"x","event_type":"x","user_id":"x","game_id":"x","occurred_at":"2026-08-07T12:34:56Z","payload":{},"secret":"x"}`, 1024, http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/logs", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			newTestHandler(&fakeProducer{}, tc.maxBody).ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestKafkaFailureReturnsUnavailable(t *testing.T) {
	p := &fakeProducer{publishErr: errors.New("broker unavailable")}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/logs", strings.NewReader(validBody))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	newTestHandler(p, 1024).ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}

func TestHealthEndpoints(t *testing.T) {
	p := &fakeProducer{}
	h := newTestHandler(p, 1024)
	for _, path := range []string{"/health/live", "/health/ready"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s expected 200, got %d", path, w.Code)
		}
	}
	p.pingErr = errors.New("not ready")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w.Code)
	}
}
