package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLogEventWritesStructuredJSON(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	LogEvent("room_gc", map[string]any{"room": "demo", "tombstones": 3})

	out := strings.TrimSpace(buf.String())
	if !strings.HasPrefix(out, "{") {
		t.Fatalf("expected pure JSON line with no leading timestamp prefix, got: %q", out)
	}
	if !json.Valid([]byte(out)) {
		t.Fatalf("output is not valid JSON: %q", out)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("unmarshal log line: %v", err)
	}
	tsRaw, ok := parsed["ts"].(string)
	if !ok || tsRaw == "" {
		t.Fatalf("missing ts field: %+v", parsed)
	}
	ts, err := time.Parse(time.RFC3339Nano, tsRaw)
	if err != nil {
		t.Fatalf("invalid RFC3339Nano ts %q: %v", tsRaw, err)
	}
	if ts.Location() != time.UTC && !strings.HasSuffix(tsRaw, "Z") {
		t.Fatalf("expected UTC ts ending in Z, got %q", tsRaw)
	}
	if parsed["event"] != "room_gc" {
		t.Fatalf("event = %v, want room_gc", parsed["event"])
	}
	if parsed["room"] != "demo" {
		t.Fatalf("room = %v, want demo", parsed["room"])
	}
	if parsed["tombstones"] != float64(3) {
		t.Fatalf("tombstones = %v, want 3", parsed["tombstones"])
	}
}

func TestLogRequestEventIncludesRequestID(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	req := httptest.NewRequest(http.MethodPost, "/admin/api/rooms/r/resnapshot", nil)
	ctx := context.WithValue(req.Context(), requestIDContextKey{}, "request-1234")
	LogRequestEvent(req.WithContext(ctx), "admin_action", map[string]any{"action": "room.resnapshot"})
	if !strings.Contains(buf.String(), `"request_id":"request-1234"`) {
		t.Fatalf("request id missing from structured event: %s", buf.String())
	}
}
