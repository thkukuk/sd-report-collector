package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"sd-report-collector/internal/config"
)

func TestNewHandlerWithoutJournalStreamWritesPlainText(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "")

	var buf bytes.Buffer
	slog.New(NewHandler(&buf, slog.LevelDebug)).Error("boom")

	if strings.Contains(buf.String(), "<3>") {
		t.Errorf("expected no priority prefix outside systemd, got %q", buf.String())
	}
	if !strings.Contains(buf.String(), "boom") {
		t.Errorf("expected message in output, got %q", buf.String())
	}
}

func TestNewHandlerUnderJournalPrefixesPriority(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "42:1337")

	cases := []struct {
		level    slog.Level
		logFunc  func(l *slog.Logger, msg string, args ...any)
		priority string
	}{
		{slog.LevelDebug, (*slog.Logger).Debug, "<7>"},
		{slog.LevelInfo, (*slog.Logger).Info, "<6>"},
		{slog.LevelWarn, (*slog.Logger).Warn, "<4>"},
		{slog.LevelError, (*slog.Logger).Error, "<3>"},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		logger := slog.New(NewHandler(&buf, slog.LevelDebug))
		tc.logFunc(logger, "msg")
		if !strings.HasPrefix(buf.String(), tc.priority) {
			t.Errorf("level %v: output %q does not start with %q", tc.level, buf.String(), tc.priority)
		}
	}

	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, slog.LevelDebug))
	logger.Log(context.Background(), config.LevelCritical, "quarantined")
	if !strings.HasPrefix(buf.String(), "<2>") {
		t.Errorf("LevelCritical: output %q does not start with <2>", buf.String())
	}
	if !strings.Contains(buf.String(), "CRITICAL") {
		t.Errorf("LevelCritical: expected level rendered as CRITICAL, got %q", buf.String())
	}
}

func TestNewHandlerUnderJournalConcurrentWritesStayPaired(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "42:1337")

	var buf bytes.Buffer
	logger := slog.New(NewHandler(&buf, slog.LevelDebug)).With("worker", "shared")

	var wg sync.WaitGroup
	for range 50 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			logger.Info("info line")
		}()
		go func() {
			defer wg.Done()
			logger.Error("error line")
		}()
	}
	wg.Wait()

	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		switch {
		case strings.Contains(line, "info line"):
			if !strings.HasPrefix(line, "<6>") {
				t.Errorf("info line has wrong or missing prefix: %q", line)
			}
		case strings.Contains(line, "error line"):
			if !strings.HasPrefix(line, "<3>") {
				t.Errorf("error line has wrong or missing prefix: %q", line)
			}
		default:
			t.Errorf("unexpected line: %q", line)
		}
	}
}
