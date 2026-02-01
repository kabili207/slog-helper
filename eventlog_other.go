//go:build !windows

package sloghelper

import (
	"errors"
	"log/slog"
	"os"

	"github.com/MatusOllah/slogcolor"
)

func newEventLogLogger(opts *Options) *slog.Logger {
	// Event Log is only available on Windows, fall back to color
	colorOpts := slogcolor.DefaultOptions
	colorOpts.Level = opts.Level
	logger := slog.New(slogcolor.NewHandler(os.Stderr, colorOpts))
	logger.Warn("Event Log is only available on Windows, falling back to color")
	return logger
}

// InstallEventSource is a no-op on non-Windows platforms.
func InstallEventSource(source string) error {
	return errors.New("Event Log is only available on Windows")
}

// RemoveEventSource is a no-op on non-Windows platforms.
func RemoveEventSource(source string) error {
	return errors.New("Event Log is only available on Windows")
}
