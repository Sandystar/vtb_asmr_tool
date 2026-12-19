package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// LogEntry represents a structured log line pushed to the UI console drawer.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Source    string `json:"source"`
	Message   string `json:"message"`
}

// Hub manages daily rotating slog output, retention cleanup, ring-buffer history,
// and live subscribers (for SSE in server mode and Wails Events in desktop mode).
type Hub struct {
	mu            sync.Mutex
	logsDir       string
	retentionDays int
	levelVar      *slog.LevelVar
	currentDate   string
	currentFile   *os.File
	logger        *slog.Logger

	ring        []LogEntry
	ringMax     int
	subscribers map[int]chan LogEntry
	nextSubID   int
	onLog       func(LogEntry)
	stopCleanup chan struct{}
}

func NewHub(logsDir string, level string, retentionDays int) (*Hub, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create logs dir: %w", err)
	}
	if retentionDays <= 0 {
		retentionDays = 7
	}

	lv := new(slog.LevelVar)
	lv.Set(parseLevel(level))

	h := &Hub{
		logsDir:       logsDir,
		retentionDays: retentionDays,
		levelVar:      lv,
		ring:          make([]LogEntry, 0, 500),
		ringMax:       500,
		subscribers:   make(map[int]chan LogEntry),
		stopCleanup:   make(chan struct{}),
	}

	if err := h.rotateIfNeededLocked(time.Now()); err != nil {
		return nil, err
	}

	mw := io.MultiWriter(os.Stdout, &dailyWriter{hub: h})
	textHandler := slog.NewTextHandler(mw, &slog.HandlerOptions{Level: lv})
	h.logger = slog.New(&broadcastHandler{inner: textHandler, hub: h})
	slog.SetDefault(h.logger)

	h.CleanupExpired()
	go h.cleanupLoop()
	return h, nil
}

func (h *Hub) Logger() *slog.Logger {
	return h.logger
}

func (h *Hub) SetConfig(level string, retentionDays int) {
	h.mu.Lock()
	h.levelVar.Set(parseLevel(level))
	if retentionDays > 0 {
		h.retentionDays = retentionDays
	}
	h.mu.Unlock()
	h.CleanupExpired()
}

func (h *Hub) Recent(limit int) []LogEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	if limit <= 0 || limit >= len(h.ring) {
		out := make([]LogEntry, len(h.ring))
		copy(out, h.ring)
		return out
	}
	out := make([]LogEntry, limit)
	copy(out, h.ring[len(h.ring)-limit:])
	return out
}

func (h *Hub) ClearRing() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ring = h.ring[:0]
}

func (h *Hub) SetOnLog(fn func(LogEntry)) {
	h.mu.Lock()
	h.onLog = fn
	h.mu.Unlock()
}

func (h *Hub) Subscribe() (int, <-chan LogEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := h.nextSubID
	h.nextSubID++
	ch := make(chan LogEntry, 128)
	h.subscribers[id] = ch
	return id, ch
}

func (h *Hub) Unsubscribe(id int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ch, ok := h.subscribers[id]; ok {
		delete(h.subscribers, id)
		close(ch)
	}
}

func (h *Hub) Close() {
	select {
	case <-h.stopCleanup:
	default:
		close(h.stopCleanup)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.currentFile != nil {
		_ = h.currentFile.Close()
		h.currentFile = nil
	}
}

func (h *Hub) CleanupExpired() {
	h.mu.Lock()
	retention := h.retentionDays
	dir := h.logsDir
	h.mu.Unlock()

	if retention <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -retention)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "app-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		datePart := strings.TrimSuffix(strings.TrimPrefix(name, "app-"), ".log")
		t, err := time.ParseInLocation("2006-01-02", datePart, time.Local)
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func (h *Hub) cleanupLoop() {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			h.CleanupExpired()
		case <-h.stopCleanup:
			return
		}
	}
}

func (h *Hub) rotateIfNeededLocked(now time.Time) error {
	dateStr := now.Format("2006-01-02")
	if h.currentDate == dateStr && h.currentFile != nil {
		return nil
	}
	if h.currentFile != nil {
		_ = h.currentFile.Close()
		h.currentFile = nil
	}
	path := filepath.Join(h.logsDir, fmt.Sprintf("app-%s.log", dateStr))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h.currentDate = dateStr
	h.currentFile = f
	return nil
}

func (h *Hub) writeBytes(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.rotateIfNeededLocked(time.Now()); err != nil {
		return 0, err
	}
	return h.currentFile.Write(p)
}

func (h *Hub) publish(entry LogEntry) {
	h.mu.Lock()
	if len(h.ring) >= h.ringMax {
		copy(h.ring, h.ring[1:])
		h.ring[len(h.ring)-1] = entry
	} else {
		h.ring = append(h.ring, entry)
	}
	for _, ch := range h.subscribers {
		select {
		case ch <- entry:
		default:
		}
	}
	onLog := h.onLog
	h.mu.Unlock()
	if onLog != nil {
		onLog(entry)
	}
}

type dailyWriter struct {
	hub *Hub
}

func (w *dailyWriter) Write(p []byte) (int, error) {
	return w.hub.writeBytes(p)
}

type broadcastHandler struct {
	inner slog.Handler
	hub   *Hub
	attrs []slog.Attr
}

func (b *broadcastHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return b.inner.Enabled(ctx, level)
}

func (b *broadcastHandler) Handle(ctx context.Context, r slog.Record) error {
	err := b.inner.Handle(ctx, r)

	source := "app"
	var kv []string
	for _, a := range b.attrs {
		if a.Key == "component" || a.Key == "stage" {
			source = a.Value.String()
		} else {
			kv = append(kv, fmt.Sprintf("%s=%v", a.Key, a.Value.Any()))
		}
	}
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "component" || a.Key == "stage" {
			source = a.Value.String()
		} else {
			kv = append(kv, fmt.Sprintf("%s=%v", a.Key, a.Value.Any()))
		}
		return true
	})

	msg := r.Message
	if len(kv) > 0 {
		msg = msg + " (" + strings.Join(kv, ", ") + ")"
	}
	b.hub.publish(LogEntry{
		Timestamp: r.Time.Format("15:04:05"),
		Level:     strings.ToLower(r.Level.String()),
		Source:    source,
		Message:   msg,
	})
	return err
}

func (b *broadcastHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(b.attrs)+len(attrs))
	merged = append(merged, b.attrs...)
	merged = append(merged, attrs...)
	return &broadcastHandler{inner: b.inner.WithAttrs(attrs), hub: b.hub, attrs: merged}
}

func (b *broadcastHandler) WithGroup(name string) slog.Handler {
	return &broadcastHandler{inner: b.inner.WithGroup(name), hub: b.hub, attrs: b.attrs}
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
