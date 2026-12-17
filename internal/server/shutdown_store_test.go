package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"syncwell/internal/store"
)

func TestRoomEvictionClosesAppendDescriptor(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Append("room", store.Record{Key: "k", Reg: serverReg("v", 1, "n")}); err != nil {
		t.Fatal(err)
	}
	h := NewHub(Config{Store: st, IdleRoomTTL: -1})
	if _, err := h.room("room"); err != nil {
		t.Fatal(err)
	}
	if !h.EvictRoom("room") {
		t.Fatal("room eviction failed")
	}
	stats, err := st.Stats()
	if err != nil || stats.OpenFiles != 0 || stats.OpenLogs != 1 {
		t.Fatalf("persistence after eviction=%+v err=%v", stats, err)
	}
}

func TestHubShutdownCompactsAndClosesRoomStore(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Append("room", store.Record{Key: "k", Reg: serverReg("v", 1, "n")}); err != nil {
		t.Fatal(err)
	}
	h := NewHub(Config{Store: st, IdleRoomTTL: -1})
	if _, err := h.room("room"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	stats, err := st.Stats()
	if err != nil || stats.OpenFiles != 0 || stats.OpenLogs != 1 {
		t.Fatalf("persistence after shutdown=%+v err=%v", stats, err)
	}
	loaded, err := st.Load("room")
	if err != nil || len(loaded) != 1 {
		t.Fatalf("shutdown persisted state=%v err=%v", loaded, err)
	}
}

func TestHubShutdownLogsIncompleteRoomCountsForEveryDrainWait(t *testing.T) {
	for _, mode := range []string{"anti-entropy", "queue-admission", "room-completion"} {
		t.Run(mode, func(t *testing.T) {
			h := NewHub(Config{IdleRoomTTL: -1})
			r := &Room{cmds: make(chan command, 1), done: make(chan struct{})}
			h.rooms["stalled"] = r
			switch mode {
			case "anti-entropy":
				h.aeStop = make(chan struct{})
				h.aeDone = make(chan struct{})
			case "queue-admission":
				r.cmds <- command{kind: "occupy-queue"}
			}

			var output bytes.Buffer
			previous := log.Writer()
			log.SetOutput(&output)
			defer log.SetOutput(previous)

			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			if err := h.Shutdown(ctx); err != context.DeadlineExceeded {
				t.Fatalf("shutdown error = %v, want deadline exceeded", err)
			}
			line := output.String()
			for _, field := range []string{
				`"event":"shutdown_incomplete"`,
				`"rooms_total":1`,
				`"rooms_completed":0`,
				`"rooms_remaining":1`,
			} {
				if !strings.Contains(line, field) {
					t.Errorf("shutdown log missing %s: %s", field, line)
				}
			}
		})
	}
}

func TestHubShutdownPreservesFileStoreOnLoadError(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Append("room", store.Record{Key: "k1", Reg: serverReg("v1", 1, "n1")}); err != nil {
		t.Fatal(err)
	}
	if err := st.Append("room", store.Record{Key: "k2", Reg: serverReg("v2", 2, "n1")}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	logs, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("expected 1 log file, got %v err=%v", logs, err)
	}
	before, err := os.ReadFile(logs[0])
	if err != nil {
		t.Fatal(err)
	}

	st2, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	h := NewHub(Config{
		Store:       st2,
		IdleRoomTTL: -1,
		Limits:      Limits{MaxDocEntries: 1},
	})
	if _, err := h.room("room"); err != nil {
		t.Fatal(err)
	}
	// Wait for loadPersisted() inside the room goroutine to finish.
	h.Stats()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(logs[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("shutdown altered failed-load room log:\nbefore=%q\nafter=%q", before, after)
	}
}

func TestHubShutdownPreservesRedisStateOnLoadError(t *testing.T) {
	clock := newFakeRedisClock()
	reg1, _ := json.Marshal(serverReg("v1", 1, "n1"))
	reg2, _ := json.Marshal(serverReg("v2", 2, "n1"))
	fake := &fakeRedisRoomStore{
		clock:  clock,
		offset: 5,
		state: map[string]json.RawMessage{
			"k1": reg1,
			"k2": reg2,
		},
	}

	h := NewHub(Config{
		NodeID:       "node-a",
		RedisRoomLog: fake,
		IdleRoomTTL:  -1,
		Limits:       Limits{MaxDocEntries: 1},
	})
	if _, err := h.room("room"); err != nil {
		t.Fatal(err)
	}
	// Wait for loadRedisState() inside the room goroutine to finish.
	h.Stats()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.offset != 5 || len(fake.state) != 2 || !bytes.Equal(fake.state["k1"], reg1) || !bytes.Equal(fake.state["k2"], reg2) {
		t.Fatalf("shutdown altered failed-load redis state: offset=%d state=%v", fake.offset, fake.state)
	}
}
