package sloghelper

import (
	"log/slog"
	"os"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input    string
		expected slog.Level
		ok       bool
	}{
		{"debug", slog.LevelDebug, true},
		{"DEBUG", slog.LevelDebug, true},
		{"Debug", slog.LevelDebug, true},
		{"info", slog.LevelInfo, true},
		{"INFO", slog.LevelInfo, true},
		{"warn", slog.LevelWarn, true},
		{"warning", slog.LevelWarn, true},
		{"WARNING", slog.LevelWarn, true},
		{"error", slog.LevelError, true},
		{"ERROR", slog.LevelError, true},
		{"invalid", slog.LevelInfo, false},
		{"", slog.LevelInfo, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			level, ok := ParseLevel(tt.input)
			if level != tt.expected {
				t.Errorf("ParseLevel(%q) level = %v, want %v", tt.input, level, tt.expected)
			}
			if ok != tt.ok {
				t.Errorf("ParseLevel(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
		})
	}
}

func TestParseFormat(t *testing.T) {
	tests := []struct {
		input    string
		expected Format
		ok       bool
	}{
		{"color", FormatColor, true},
		{"COLOR", FormatColor, true},
		{"json", FormatJSON, true},
		{"JSON", FormatJSON, true},
		{"journal", FormatJournal, true},
		{"JOURNAL", FormatJournal, true},
		{"eventlog", FormatEventLog, true},
		{"EVENTLOG", FormatEventLog, true},
		{"invalid", FormatColor, false},
		{"", FormatColor, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			format, ok := ParseFormat(tt.input)
			if format != tt.expected {
				t.Errorf("ParseFormat(%q) format = %v, want %v", tt.input, format, tt.expected)
			}
			if ok != tt.ok {
				t.Errorf("ParseFormat(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
		})
	}
}

func TestResolveLevel(t *testing.T) {
	// Save and restore environment
	origLogLevel := os.Getenv("LOG_LEVEL")
	origDebug := os.Getenv("DEBUG")
	defer func() {
		os.Setenv("LOG_LEVEL", origLogLevel)
		os.Setenv("DEBUG", origDebug)
	}()

	tests := []struct {
		name        string
		logLevel    string
		debug       string
		configLevel string
		expected    slog.Level
	}{
		{"default", "", "", "", slog.LevelInfo},
		{"config only", "", "", "debug", slog.LevelDebug},
		{"DEBUG env", "", "1", "", slog.LevelDebug},
		{"LOG_LEVEL env", "warn", "", "", slog.LevelWarn},
		{"LOG_LEVEL overrides DEBUG", "error", "1", "", slog.LevelError},
		{"LOG_LEVEL overrides config", "error", "", "debug", slog.LevelError},
		{"DEBUG overrides config", "", "1", "error", slog.LevelDebug},
		{"invalid LOG_LEVEL falls through to DEBUG", "invalid", "1", "", slog.LevelDebug},
		{"invalid LOG_LEVEL falls through to config", "invalid", "", "warn", slog.LevelWarn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("LOG_LEVEL", tt.logLevel)
			os.Setenv("DEBUG", tt.debug)

			level := ResolveLevel(tt.configLevel)
			if level != tt.expected {
				t.Errorf("ResolveLevel(%q) = %v, want %v", tt.configLevel, level, tt.expected)
			}
		})
	}
}

func TestResolveFormat(t *testing.T) {
	// Save and restore environment
	origLogFormat := os.Getenv("LOG_FORMAT")
	defer os.Setenv("LOG_FORMAT", origLogFormat)

	tests := []struct {
		name         string
		logFormat    string
		configFormat string
		expected     Format
	}{
		{"default", "", "", FormatColor},
		{"config only", "", "json", FormatJSON},
		{"LOG_FORMAT env", "journal", "", FormatJournal},
		{"LOG_FORMAT overrides config", "json", "color", FormatJSON},
		{"invalid LOG_FORMAT falls through to config", "invalid", "json", FormatJSON},
		{"invalid both falls to default", "invalid", "invalid", FormatColor},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("LOG_FORMAT", tt.logFormat)

			format := ResolveFormat(tt.configFormat)
			if format != tt.expected {
				t.Errorf("ResolveFormat(%q) = %v, want %v", tt.configFormat, format, tt.expected)
			}
		})
	}
}
