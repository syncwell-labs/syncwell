package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

//go:embed admin.html
var adminHTML []byte

//go:embed admin.css
var adminCSS []byte

//go:embed admin.js
var adminJS []byte

// ServeAdminUI serves the static dashboard shell. It contains no room data;
// every data request is authenticated with a bearer admin token.
func (h *Hub) ServeAdminUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(adminHTML)
}

// ServeAdminCSS serves the admin dashboard stylesheet.
func (h *Hub) ServeAdminCSS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(adminCSS)
}

// ServeAdminJS serves the admin dashboard script.
func (h *Hub) ServeAdminJS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(adminJS)
}

type adminRoom struct {
	ID string `json:"id"`
	RoomStats
}

// ServeAdminRooms returns the live room list as JSON for the dashboard.
func (h *Hub) ServeAdminRooms(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodGet {
		writeProblem(w, req, http.StatusMethodNotAllowed, "Method Not Allowed", "expected GET")
		return
	}
	if !h.adminAllowed(req) {
		writeProblem(w, req, http.StatusUnauthorized, "Unauthorized", "missing or invalid admin token")
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
	defer cancel()
	stats, ok := h.StatsContext(ctx)
	if !ok {
		writeProblem(w, req, http.StatusServiceUnavailable, "Service Unavailable", "stats timeout")
		return
	}
	rooms := make([]adminRoom, 0, len(stats))
	for id, s := range stats {
		rooms = append(rooms, adminRoom{ID: id, RoomStats: s})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"rooms": rooms, "node": h.nodeID})
}

// ServeAdminRoomAction performs an operator action on one room:
//
//	GET  /admin/api/rooms/{room}/state
//	GET  /admin/api/rooms/{room}/snapshot
//	POST /admin/api/rooms/{room}/resnapshot
//	POST /admin/api/rooms/{room}/evict
//	POST /admin/api/rooms/{room}/purge
func (h *Hub) ServeAdminRoomAction(w http.ResponseWriter, req *http.Request) {
	if !originOK(req.Header.Get("Origin"), h.cfg.Origins) {
		writeProblem(w, req, http.StatusForbidden, "Forbidden", "forbidden origin")
		return
	}
	if !h.adminAllowed(req) {
		writeProblem(w, req, http.StatusUnauthorized, "Unauthorized", "missing or invalid admin token")
		return
	}
	rest := strings.TrimPrefix(req.URL.Path, "/admin/api/rooms/")
	idx := strings.LastIndex(rest, "/")
	if idx <= 0 || idx == len(rest)-1 {
		writeProblem(w, req, http.StatusBadRequest, "Bad Request", "bad room action")
		return
	}
	room, action := rest[:idx], rest[idx+1:]

	if req.Method == http.MethodGet {
		switch action {
		case "state", "live":
			live, ok := h.LiveRoom(room)
			if !ok {
				writeProblem(w, req, http.StatusNotFound, "Not Found", "room not found")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "room": room, "state": live})
			return
		case "snapshot":
			snap, ok := h.ExportRoom(room)
			if !ok {
				writeProblem(w, req, http.StatusNotFound, "Not Found", "room not found")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "room": room, "snapshot": snap})
			return
		default:
			writeProblem(w, req, http.StatusNotFound, "Not Found", "unknown action")
			return
		}
	}

	if req.Method != http.MethodPost {
		writeProblem(w, req, http.StatusMethodNotAllowed, "Method Not Allowed", "expected GET or POST")
		return
	}
	var ok bool
	switch action {
	case "resnapshot":
		ok = h.ResnapshotRoomWithRequestID(room, RequestID(req.Context()))
	case "evict":
		ok = h.EvictRoomWithRequestID(room, RequestID(req.Context()))
	case "purge":
		err := h.PurgeRoom(room, RequestID(req.Context()))
		if err != nil {
			LogRequestEvent(req, "room_purge_error", map[string]any{"room": h.logRoomID(room), "error": err.Error()})
			h.recordAudit(req, "room.purge", room, "error")
			writeProblem(w, req, http.StatusConflict, "Conflict", "room purge failed")
			return
		}
		h.recordAudit(req, "room.purge", room, "ok")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "room": room, "action": action})
		return
	default:
		writeProblem(w, req, http.StatusNotFound, "Not Found", "unknown action")
		return
	}
	if !ok {
		h.recordAudit(req, "room."+action, room, "error")
		writeProblem(w, req, http.StatusNotFound, "Not Found", "room not found")
		return
	}
	h.recordAudit(req, "room."+action, room, "ok")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "room": room, "action": action})
}
