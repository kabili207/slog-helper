//go:build !linux

package sloghelper

import (
	"log/slog"
	"os"

	"github.com/MatusOllah/slogcolor"
)

func newJournalLogger(opts *Options) *slog.Logger {
	// Journal is only available on Linux, fall back to color
	colorOpts := slogcolor.DefaultOptions
	colorOpts.Level = opts.Level
	logger := slog.New(slogcolor.NewHandler(os.Stderr, colorOpts))
	logger.Warn("Journal logging is only available on Linux, falling back to color")
	return logger
}
