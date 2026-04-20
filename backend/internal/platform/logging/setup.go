// Package logging configures the process-wide slog logger and optional Gin writers.
package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"

	"liujie/backend/internal/config"
)

// Manager holds resources for shutdown (e.g. log file handle).
type Manager struct {
	file   *os.File
	writer io.Writer
}

// Writer is shared by slog and Gin (access / error lines).
func (m *Manager) Writer() io.Writer { return m.writer }

// Close releases the log file if one was opened.
func (m *Manager) Close() error {
	if m.file == nil {
		return nil
	}
	return m.file.Close()
}

// Init sets slog.Default from config: console and/or file, text or JSON.
// If both console and file are disabled but file path empty, falls back to stdout.
func Init(cfg config.Logging) (*Manager, error) {
	level := parseLevel(cfg.Level)
	opts := &slog.HandlerOptions{Level: level}

	var writers []io.Writer
	if cfg.Console {
		writers = append(writers, os.Stdout)
	}
	var file *os.File
	if cfg.FilePath != "" {
		f, err := os.OpenFile(cfg.FilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return nil, err
		}
		file = f
		writers = append(writers, f)
	}
	if len(writers) == 0 {
		writers = append(writers, os.Stdout)
	}

	w := io.MultiWriter(writers...)
	var h slog.Handler
	switch strings.ToLower(cfg.Format) {
	case "json":
		h = slog.NewJSONHandler(w, opts)
	default:
		h = slog.NewTextHandler(w, opts)
	}
	slog.SetDefault(slog.New(h))

	return &Manager{file: file, writer: w}, nil
}

func parseLevel(s string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
