// Package logging sets up the slog default logger shared by every
// sd-report-collector binary (the collector and its dashboard, MQTT and
// InfluxDB plugins).
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"sd-report-collector/internal/config"
)

// Setup installs a text-based slog default logger writing to stderr at the
// given level. When running under systemd (detected via JOURNAL_STREAM, set
// by systemd whenever StandardError=journal, the default) each line is
// prefixed with its systemd/syslog priority so "journalctl -p" filtering
// and coloring work; plain stderr output is left untouched otherwise, since
// a human reading a terminal has no use for a literal "<3>" prefix.
func Setup(level slog.Level) {
	slog.SetDefault(slog.New(NewHandler(os.Stderr, level)))
}

// NewHandler builds the slog.Handler Setup installs, for callers that need
// something other than the process-wide default logger (e.g. tests).
func NewHandler(w io.Writer, level slog.Level) slog.Handler {
	inner := slog.NewTextHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: replaceLevelAttr,
	})
	if !underJournal() {
		return inner
	}
	return &prefixHandler{mu: &sync.Mutex{}, w: w, inner: inner}
}

// underJournal reports whether this process's stderr was connected by
// systemd to the journal. systemd sets JOURNAL_STREAM to the device and
// inode of that stream for every service with StandardError=journal (the
// default), and clears it otherwise; see systemd.exec(5).
func underJournal() bool {
	return os.Getenv("JOURNAL_STREAM") != ""
}

// replaceLevelAttr renders config.LevelCritical as "CRITICAL" instead of
// slog's default "ERROR+4", so quarantined-report log lines stand out.
func replaceLevelAttr(groups []string, a slog.Attr) slog.Attr {
	if a.Key == slog.LevelKey {
		if lvl, ok := a.Value.Any().(slog.Level); ok && lvl == config.LevelCritical {
			a.Value = slog.StringValue("CRITICAL")
		}
	}
	return a
}

// priority maps a slog level to the syslog/journal priority systemd expects
// in a "<N>" line prefix (see systemd.exec(5) SyslogLevelPrefix=, on by
// default): 2 crit, 3 err, 4 warning, 6 info, 7 debug.
func priority(l slog.Level) int {
	switch {
	case l >= config.LevelCritical:
		return 2
	case l >= slog.LevelError:
		return 3
	case l >= slog.LevelWarn:
		return 4
	case l >= slog.LevelInfo:
		return 6
	default:
		return 7
	}
}

// prefixHandler wraps a slog.TextHandler, writing each record's "<N>"
// systemd priority prefix immediately ahead of it. mu is shared with every
// handler derived from the same root via WithAttrs/WithGroup, so the
// prefix-then-write sequence for a given record can never be split apart by
// a concurrent log call on another derived handler.
type prefixHandler struct {
	mu    *sync.Mutex
	w     io.Writer
	inner slog.Handler
}

func (h *prefixHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *prefixHandler) Handle(ctx context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err := fmt.Fprintf(h.w, "<%d>", priority(r.Level)); err != nil {
		return err
	}
	return h.inner.Handle(ctx, r)
}

func (h *prefixHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &prefixHandler{mu: h.mu, w: h.w, inner: h.inner.WithAttrs(attrs)}
}

func (h *prefixHandler) WithGroup(name string) slog.Handler {
	return &prefixHandler{mu: h.mu, w: h.w, inner: h.inner.WithGroup(name)}
}
