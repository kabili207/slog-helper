package sloghelper

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// captureLogger creates a logger that writes JSON to a buffer for testing
func captureLogger() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	return logger, buf
}

type logEntry struct {
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

func parseLogEntry(t *testing.T, buf *bytes.Buffer) logEntry {
	t.Helper()
	var entry logEntry
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("failed to parse log entry: %v\nraw: %s", err, buf.String())
	}
	return entry
}

func TestStdLogger_Printf(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewStdLogger(logger, slog.LevelInfo)

	stdLog.Printf("hello %s", "world")

	entry := parseLogEntry(t, buf)
	if entry.Msg != "hello world" {
		t.Errorf("Printf message = %q, want %q", entry.Msg, "hello world")
	}
	if entry.Level != "INFO" {
		t.Errorf("Printf level = %q, want %q", entry.Level, "INFO")
	}
}

func TestStdLogger_Println(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewStdLogger(logger, slog.LevelWarn)

	stdLog.Println("test message")

	entry := parseLogEntry(t, buf)
	if entry.Msg != "test message" {
		t.Errorf("Println message = %q, want %q", entry.Msg, "test message")
	}
	if entry.Level != "WARN" {
		t.Errorf("Println level = %q, want %q", entry.Level, "WARN")
	}
}

func TestStdLogger_WithAttrs(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewStdLogger(logger, slog.LevelInfo,
		WithAttrs("component", "mqtt", "version", 2))

	stdLog.Print("test")

	raw := buf.String()
	if !strings.Contains(raw, `"component":"mqtt"`) {
		t.Errorf("expected component attr in output: %s", raw)
	}
	if !strings.Contains(raw, `"version":2`) {
		t.Errorf("expected version attr in output: %s", raw)
	}
}

func TestBracketedLevelParser(t *testing.T) {
	tests := []struct {
		input         string
		expectedLevel slog.Level
		expectedMsg   string
	}{
		{"[DEBUG] debug message", slog.LevelDebug, "debug message"},
		{"[INFO] info message", slog.LevelInfo, "info message"},
		{"[WARN] warn message", slog.LevelWarn, "warn message"},
		{"[WARNING] warning message", slog.LevelWarn, "warning message"},
		{"[ERROR] error message", slog.LevelError, "error message"},
		{"[debug] lowercase works", slog.LevelDebug, "lowercase works"},
		{"[UNKNOWN] unknown level", slog.LevelInfo, "[UNKNOWN] unknown level"},
		{"no brackets", slog.LevelInfo, "no brackets"},
		{"[incomplete", slog.LevelInfo, "[incomplete"},
		{"", slog.LevelInfo, ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			level, msg, attrs := BracketedLevelParser(tt.input, slog.LevelInfo)
			if level != tt.expectedLevel {
				t.Errorf("level = %v, want %v", level, tt.expectedLevel)
			}
			if msg != tt.expectedMsg {
				t.Errorf("msg = %q, want %q", msg, tt.expectedMsg)
			}
			if len(attrs) != 0 {
				t.Errorf("attrs = %v, want empty", attrs)
			}
		})
	}
}

func TestBracketedModuleParser(t *testing.T) {
	parser := BracketedModuleParser("module")

	tests := []struct {
		input       string
		expectedMsg string
		expectedMod string
	}{
		{"[client] connected", "connected", "client"},
		{"[net] timeout", "timeout", "net"},
		{"no module", "no module", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			level, msg, attrs := parser(tt.input, slog.LevelInfo)
			if level != slog.LevelInfo {
				t.Errorf("level should remain default, got %v", level)
			}
			if msg != tt.expectedMsg {
				t.Errorf("msg = %q, want %q", msg, tt.expectedMsg)
			}
			if tt.expectedMod != "" {
				if len(attrs) != 2 || attrs[0] != "module" || attrs[1] != tt.expectedMod {
					t.Errorf("attrs = %v, want [module %s]", attrs, tt.expectedMod)
				}
			} else {
				if len(attrs) != 0 {
					t.Errorf("attrs = %v, want empty", attrs)
				}
			}
		})
	}
}

func TestChainParsers(t *testing.T) {
	// Chain level parser with module parser
	parser := ChainParsers(
		BracketedLevelParser,
		BracketedModuleParser("module"),
	)

	level, msg, attrs := parser("[DEBUG] [client] connection established", slog.LevelInfo)

	if level != slog.LevelDebug {
		t.Errorf("level = %v, want DEBUG", level)
	}
	if msg != "connection established" {
		t.Errorf("msg = %q, want %q", msg, "connection established")
	}
	if len(attrs) != 2 || attrs[0] != "module" || attrs[1] != "client" {
		t.Errorf("attrs = %v, want [module client]", attrs)
	}
}

func TestStdLogger_WithParser(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewStdLogger(logger, slog.LevelInfo,
		WithParser(BracketedLevelParser))

	stdLog.Printf("[DEBUG] this is a debug message")

	entry := parseLogEntry(t, buf)
	if entry.Msg != "this is a debug message" {
		t.Errorf("message = %q, want %q", entry.Msg, "this is a debug message")
	}
	if entry.Level != "DEBUG" {
		t.Errorf("level = %q, want %q", entry.Level, "DEBUG")
	}
}

func TestStdLogger_CapturePC(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	}))

	stdLog := NewStdLogger(logger, slog.LevelInfo)
	stdLog.Print("test with source") // This line number should appear in output

	raw := buf.String()
	// Should contain source info pointing to this test file
	if !strings.Contains(raw, "stdlog_test.go") {
		t.Errorf("expected source file in output, got: %s", raw)
	}
}

func TestStdLogger_DisableCapturePC(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	}))

	stdLog := NewStdLogger(logger, slog.LevelInfo, WithCapturePC(false))
	stdLog.Print("test without source")

	raw := buf.String()
	// With PC capture disabled, source should point to stdlog.go (the internal log method)
	if strings.Contains(raw, "stdlog_test.go") {
		t.Errorf("should not contain test file in source when PC capture disabled, got: %s", raw)
	}
}

func TestNewLogLogger_Basic(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewLogLogger(logger, slog.LevelInfo)

	stdLog.Print("hello from log.Logger")

	entry := parseLogEntry(t, buf)
	if entry.Msg != "hello from log.Logger" {
		t.Errorf("message = %q, want %q", entry.Msg, "hello from log.Logger")
	}
	if entry.Level != "INFO" {
		t.Errorf("level = %q, want %q", entry.Level, "INFO")
	}
}

func TestNewLogLogger_Printf(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewLogLogger(logger, slog.LevelWarn)

	stdLog.Printf("value is %d", 42)

	entry := parseLogEntry(t, buf)
	if entry.Msg != "value is 42" {
		t.Errorf("message = %q, want %q", entry.Msg, "value is 42")
	}
	if entry.Level != "WARN" {
		t.Errorf("level = %q, want %q", entry.Level, "WARN")
	}
}

func TestNewLogLogger_WithParser(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewLogLogger(logger, slog.LevelInfo,
		WithParser(BracketedLevelParser))

	stdLog.Print("[ERROR] something went wrong")

	entry := parseLogEntry(t, buf)
	if entry.Msg != "something went wrong" {
		t.Errorf("message = %q, want %q", entry.Msg, "something went wrong")
	}
	if entry.Level != "ERROR" {
		t.Errorf("level = %q, want %q", entry.Level, "ERROR")
	}
}

func TestNewLogLogger_WithAttrs(t *testing.T) {
	logger, buf := captureLogger()
	stdLog := NewLogLogger(logger, slog.LevelInfo,
		WithAttrs("service", "api"))

	stdLog.Print("request received")

	raw := buf.String()
	if !strings.Contains(raw, `"service":"api"`) {
		t.Errorf("expected service attr in output: %s", raw)
	}
}

func TestNewLogLogger_CapturePC(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{
		Level:     slog.LevelDebug,
		AddSource: true,
	}))

	stdLog := NewLogLogger(logger, slog.LevelInfo)
	stdLog.Print("test with source")

	raw := buf.String()
	if !strings.Contains(raw, "stdlog_test.go") {
		t.Errorf("expected source file in output, got: %s", raw)
	}
}
