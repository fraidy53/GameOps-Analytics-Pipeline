package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/fraidy53/gameops-analytics-pipeline/internal/producer"
)

type Handler struct {
	producer       producer.Producer
	logger         *slog.Logger
	topic          string
	maxBodyBytes   int64
	publishTimeout time.Duration
	semaphore      chan struct{}
}

type LogEvent struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	UserID     string          `json:"user_id"`
	GameID     string          `json:"game_id"`
	Platform   string          `json:"platform,omitempty"`
	Country    string          `json:"country,omitempty"`
	OccurredAt string          `json:"occurred_at"`
	ReceivedAt string          `json:"received_at,omitempty"`
	RequestID  string          `json:"request_id,omitempty"`
	Payload    json.RawMessage `json:"payload"`
}

type errorResponse struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id,omitempty"`
}

func New(p producer.Producer, logger *slog.Logger, topic string, maxBodyBytes int64, publishTimeout time.Duration, maxInflight int) http.Handler {
	h := &Handler{
		producer: p, logger: logger, topic: topic, maxBodyBytes: maxBodyBytes,
		publishTimeout: publishTimeout, semaphore: make(chan struct{}, maxInflight),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/logs", h.logs)
	mux.HandleFunc("GET /health/live", h.live)
	mux.HandleFunc("GET /health/ready", h.ready)
	return h.recoverPanic(h.requestID(mux))
}

func (h *Handler) logs(w http.ResponseWriter, r *http.Request) {
	requestID := requestIDFrom(r.Context())
	if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		h.writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json", requestID)
		return
	}

	select {
	case h.semaphore <- struct{}{}:
		defer func() { <-h.semaphore }()
	default:
		h.writeError(w, http.StatusServiceUnavailable, "server is busy; retry with backoff", requestID)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var event LogEvent
	if err := decoder.Decode(&event); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			h.writeError(w, http.StatusRequestEntityTooLarge, "request body is too large", requestID)
			return
		}
		h.writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error(), requestID)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		h.writeError(w, http.StatusBadRequest, "request body must contain one JSON object", requestID)
		return
	}
	if err := validate(event); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error(), requestID)
		return
	}

	event.RequestID = requestID
	event.ReceivedAt = time.Now().UTC().Format(time.RFC3339Nano)
	value, err := json.Marshal(event)
	if err != nil {
		h.writeError(w, http.StatusInternalServerError, "failed to encode event", requestID)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.publishTimeout)
	defer cancel()
	started := time.Now()
	if err := h.producer.Publish(ctx, []byte(event.UserID), value); err != nil {
		h.logger.Error("kafka publish failed", "request_id", requestID, "event_id", event.EventID, "error", err)
		h.writeError(w, http.StatusServiceUnavailable, "log queue is temporarily unavailable", requestID)
		return
	}

	h.logger.Info("event accepted", "request_id", requestID, "event_id", event.EventID, "topic", h.topic, "publish_ms", time.Since(started).Milliseconds())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": "accepted", "event_id": event.EventID, "request_id": requestID,
	})
}

func validate(event LogEvent) error {
	required := map[string]string{
		"event_id": event.EventID, "event_type": event.EventType, "user_id": event.UserID,
		"game_id": event.GameID, "occurred_at": event.OccurredAt,
	}
	for field, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", field)
		}
	}
	if len(event.EventID) > 128 || len(event.EventType) > 128 || len(event.UserID) > 256 || len(event.GameID) > 128 {
		return errors.New("one or more fields exceed their maximum length")
	}
	if _, err := time.Parse(time.RFC3339Nano, event.OccurredAt); err != nil {
		return errors.New("occurred_at must be RFC3339")
	}
	if len(event.Payload) == 0 || string(event.Payload) == "null" {
		return errors.New("payload is required")
	}
	var object map[string]any
	if err := json.Unmarshal(event.Payload, &object); err != nil || object == nil {
		return errors.New("payload must be a JSON object")
	}
	return nil
}

func (h *Handler) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.producer.Ping(ctx); err != nil {
		h.writeError(w, http.StatusServiceUnavailable, "kafka is not ready", requestIDFrom(r.Context()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message, requestID string) {
	writeJSON(w, status, errorResponse{Error: message, RequestID: requestID})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

type contextKey string

const requestIDKey contextKey = "request_id"

func (h *Handler) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 128 {
			id = newID()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func (h *Handler) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				h.logger.Error("panic recovered", "request_id", requestIDFrom(r.Context()), "error", recovered)
				h.writeError(w, http.StatusInternalServerError, "internal server error", requestIDFrom(r.Context()))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func newID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}
