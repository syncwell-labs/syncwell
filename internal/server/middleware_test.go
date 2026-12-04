package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

var (
	_ http.Hijacker = (*trackableResponseWriter)(nil)
	_ http.Flusher  = (*trackableResponseWriter)(nil)
	_ http.Hijacker = (*gzipResponseWriter)(nil)
	_ http.Flusher  = (*gzipResponseWriter)(nil)
)

func TestRecoverMiddlewareReturnsCleanJSONAndLogsRequestID(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	h := TracingMiddleware(GzipMiddleware(RecoverMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("boom secret detail")
	}))))

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("X-Request-ID", "req-panic-1234")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	body := rr.Body.String()
	if strings.Contains(body, "boom secret detail") || strings.Contains(body, "goroutine") {
		t.Fatalf("response leaked panic/stack trace: %s", body)
	}
	var payload map[string]string
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("invalid JSON error body %q: %v", body, err)
	}
	if payload["error"] != "internal server error" || payload["request_id"] != "req-panic-1234" {
		t.Fatalf("unexpected error payload: %#v", payload)
	}
	if !strings.Contains(buf.String(), `"event":"http_panic"`) || !strings.Contains(buf.String(), `"request_id":"req-panic-1234"`) {
		t.Fatalf("expected structured panic log with request_id, got %s", buf.String())
	}
}

func TestGzipMiddlewareCompressesTextAndSkipsWebSocketUpgrade(t *testing.T) {
	h := TracingMiddleware(GzipMiddleware(RecoverMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws" {
			if _, ok := w.(http.Hijacker); !ok {
				t.Fatal("ResponseWriter lost http.Hijacker")
			}
			w.WriteHeader(http.StatusSwitchingProtocols)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hello":"world","repeat":"aaaaaaaaaaaaaaaaaaaa"}`))
	}))))

	// Normal request with Accept-Encoding: gzip should be compressed.
	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", rr.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(rr.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	plain, err := io.ReadAll(zr)
	_ = zr.Close()
	if err != nil || !strings.Contains(string(plain), `"hello":"world"`) {
		t.Fatalf("decompressed body = %q, err = %v", plain, err)
	}

	// WebSocket upgrade request must bypass gzip even if Accept-Encoding: gzip is sent.
	wsReq := httptest.NewRequest(http.MethodGet, "/ws", nil)
	wsReq.Header.Set("Accept-Encoding", "gzip")
	wsReq.Header.Set("Connection", "Upgrade")
	wsReq.Header.Set("Upgrade", "websocket")
	wsReq.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	wsRR := httptest.NewRecorder()
	h.ServeHTTP(wsRR, wsReq)
	if got := wsRR.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("WebSocket upgrade got Content-Encoding = %q, want empty", got)
	}
}

func TestWebSocketWorksThroughFullMiddlewareChain(t *testing.T) {
	hub := NewHub(Config{IdleRoomTTL: -1})
	mux := http.NewServeMux()
	mux.Handle("/ws", hub.WSHandler(hub.ServeWS))
	srv := httptest.NewServer(TracingMiddleware(GzipMiddleware(RecoverMiddleware(RejectSDKTraversal(mux)))))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?room=mw-test"
	dialer := websocket.Dialer{}
	conn, resp, err := dialer.Dial(wsURL, http.Header{"Accept-Encoding": {"gzip"}})
	if err != nil {
		t.Fatalf("websocket dial failed: %v", err)
	}
	defer conn.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want 101", resp.StatusCode)
	}
	if _, msg, err := conn.ReadMessage(); err != nil || !strings.Contains(string(msg), `"type":"snapshot"`) {
		t.Fatalf("initial message = %q, err = %v", msg, err)
	}
}

func TestWithCacheControlHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>hi</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte("<h1>page</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "syncwell.js"), []byte("export {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := WithCacheControl(http.FileServer(NoDirListFS(dir)), "public, max-age=300")

	for _, tc := range []struct {
		path string
		code int
		want string
	}{
		{"/", http.StatusOK, "no-cache"},
		{"/page.html", http.StatusOK, "no-cache"},
		{"/index.html", http.StatusMovedPermanently, ""},
		{"/syncwell.js", http.StatusOK, "public, max-age=300"},
		{"/missing.js", http.StatusNotFound, ""},
	} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != tc.code {
			t.Fatalf("GET %s status = %d, want %d", tc.path, rr.Code, tc.code)
		}
		if got := rr.Header().Get("Cache-Control"); got != tc.want {
			t.Fatalf("GET %s Cache-Control = %q, want %q", tc.path, got, tc.want)
		}
	}
}
