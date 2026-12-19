package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"
)

var logWriteMu sync.Mutex

func writeJSONLogLine(line []byte) {
	buf := make([]byte, len(line)+1)
	copy(buf, line)
	buf[len(line)] = '\n'
	logWriteMu.Lock()
	defer logWriteMu.Unlock()
	_, _ = log.Writer().Write(buf)
}

// LogEvent writes a small structured JSON log line with an explicit UTC
// RFC3339Nano timestamp. The goal is to make the operational events in this
// server easy to scrape and grep without requiring a full logging stack.
func LogEvent(event string, fields map[string]any) {
	ts := time.Now().UTC().Format(time.RFC3339Nano)
	payload := map[string]any{
		"ts":    ts,
		"event": event,
	}
	for k, v := range fields {
		payload[k] = v
	}
	b, err := json.Marshal(payload)
	if err != nil {
		writeJSONLogLine([]byte(fmt.Sprintf(`{"ts":%q,"event":"log_error","error":%q}`, ts, err.Error())))
		return
	}
	writeJSONLogLine(b)
}

func LogRequestEvent(req *http.Request, event string, fields map[string]any) {
	withID := make(map[string]any, len(fields)+1)
	for key, value := range fields {
		withID[key] = value
	}
	if id := RequestID(req.Context()); id != "" {
		withID["request_id"] = id
	}
	LogEvent(event, withID)
}
