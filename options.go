// Package sloghelper provides centralized slog initialization with support for
// multiple output formats: color (development), JSON (production), journal (systemd),
// and eventlog (Windows).
package sloghelper

import (
	"log/slog"
	"os"
	"strings"
)

// Format represents the log output format.
type Format string

const (
	// FormatColor uses slogcolor for colorized terminal output (default).
	FormatColor Format = "color"
	// FormatJSON uses slog.JSONHandler for structured JSON output.
	FormatJSON Format = "json"
	// FormatJournal uses systemd journal with inlined attributes (Linux only).
	FormatJournal Format = "journal"
	// FormatEventLog uses Windows Event Log (Windows only).
	FormatEventLog Format = "eventlog"
)

// Options configures the logger initialization.
type Options struct {
	// Level sets the minimum log level. If empty, resolved from environment/config.
	Level slog.Level

	// Format sets the output format. If empty, defaults to FormatColor.
	Format Format

	// EventLogSource is the source name for Windows Event Log.
	// Required when Format is FormatEventLog.
	EventLogSource string
}

// DefaultOptions returns sensible defaults for development.
func DefaultOptions() *Options {
	return &Options{
		Level:  slog.LevelInfo,
		Format: FormatColor,
	}
}

// ParseLevel parses a string into a slog.Level.
// Accepts: debug, info, warn/warning, error (case-insensitive).
// Returns the level and true if valid, or LevelInfo and false if invalid.
func ParseLevel(s string) (slog.Level, bool) {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

// ResolveLevel determines the log level from environment variables and config.
// Priority (highest to lowest):
//  1. LOG_LEVEL env var
//  2. DEBUG env var (shorthand for debug level)
//  3. configLevel parameter
//  4. Default: info
func ResolveLevel(configLevel string) slog.Level {
	if envLevel := os.Getenv("LOG_LEVEL"); envLevel != "" {
		if level, ok := ParseLevel(envLevel); ok {
			return level
		}
	}
	if os.Getenv("DEBUG") != "" {
		return slog.LevelDebug
	}
	if configLevel != "" {
		if level, ok := ParseLevel(configLevel); ok {
			return level
		}
	}
	return slog.LevelInfo
}

// ParseFormat parses a string into a Format.
// Accepts: color, json, journal, eventlog (case-insensitive).
// Returns the format and true if valid, or FormatColor and false if invalid.
func ParseFormat(s string) (Format, bool) {
	switch strings.ToLower(s) {
	case "color":
		return FormatColor, true
	case "json":
		return FormatJSON, true
	case "journal":
		return FormatJournal, true
	case "eventlog":
		return FormatEventLog, true
	default:
		return FormatColor, false
	}
}

// ResolveFormat determines the log format from environment variables and config.
// Priority (highest to lowest):
//  1. LOG_FORMAT env var
//  2. configFormat parameter
//  3. Default: color
func ResolveFormat(configFormat string) Format {
	if envFormat := os.Getenv("LOG_FORMAT"); envFormat != "" {
		if format, ok := ParseFormat(envFormat); ok {
			return format
		}
	}
	if configFormat != "" {
		if format, ok := ParseFormat(configFormat); ok {
			return format
		}
	}
	return FormatColor
}
