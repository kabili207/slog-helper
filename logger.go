package sloghelper

import (
	"io"
	"log/slog"
	"os"

	"github.com/MatusOllah/slogcolor"
)

// NewHandler creates a new slog.Handler based on the provided options.
// For platform-specific formats (journal, eventlog), see NewLogger which
// handles fallback behavior.
func NewHandler(w io.Writer, opts *Options) slog.Handler {
	if opts == nil {
		opts = DefaultOptions()
	}

	switch opts.Format {
	case FormatJSON:
		return slog.NewJSONHandler(w, &slog.HandlerOptions{
			Level: opts.Level,
		})
	case FormatColor:
		fallthrough
	default:
		colorOpts := slogcolor.DefaultOptions
		colorOpts.Level = opts.Level
		return slogcolor.NewHandler(w, colorOpts)
	}
}

// NewLogger creates a new *slog.Logger based on the provided options.
// For platform-specific formats (journal, eventlog), this function handles
// initialization and falls back to color format on failure.
//
// When using FormatEventLog, Options.EventLogSource must be set.
func NewLogger(opts *Options) *slog.Logger {
	if opts == nil {
		opts = DefaultOptions()
	}

	switch opts.Format {
	case FormatJournal:
		return newJournalLogger(opts)
	case FormatEventLog:
		return newEventLogLogger(opts)
	default:
		return slog.New(NewHandler(os.Stderr, opts))
	}
}

// Init creates a logger with the given options and sets it as the default.
// This is a convenience function combining NewLogger and slog.SetDefault.
func Init(opts *Options) *slog.Logger {
	logger := NewLogger(opts)
	slog.SetDefault(logger)
	return logger
}

// InitFromEnv creates a logger using only environment variables and sets it
// as the default. Useful for early initialization before config is loaded.
func InitFromEnv() *slog.Logger {
	return Init(&Options{
		Level:  ResolveLevel(""),
		Format: ResolveFormat(""),
	})
}

// InitFromConfig creates a logger using config values (with env var overrides)
// and sets it as the default. Useful after config file is loaded.
func InitFromConfig(configLevel, configFormat, eventLogSource string) *slog.Logger {
	return Init(&Options{
		Level:          ResolveLevel(configLevel),
		Format:         ResolveFormat(configFormat),
		EventLogSource: eventLogSource,
	})
}
