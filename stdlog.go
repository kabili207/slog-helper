package sloghelper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"runtime"
	"strings"
	"time"
)

// LogParser extracts structured information from a log message string.
// It receives the raw message and returns:
//   - level: the slog.Level to use (or the default if not determinable)
//   - message: the cleaned message text
//   - attrs: any additional attributes to include (key-value pairs)
type LogParser func(raw string, defaultLevel slog.Level) (level slog.Level, message string, attrs []any)

// argsToAttrs converts a list of alternating key-value pairs to slog.Attr slice.
// This mirrors slog's internal handling of ...any arguments.
func argsToAttrs(args []any) []slog.Attr {
	var attrs []slog.Attr
	for i := 0; i < len(args); i++ {
		switch x := args[i].(type) {
		case slog.Attr:
			attrs = append(attrs, x)
		case string:
			if i+1 < len(args) {
				attrs = append(attrs, slog.Any(x, args[i+1]))
				i++
			} else {
				attrs = append(attrs, slog.String("!BADKEY", x))
			}
		default:
			attrs = append(attrs, slog.Any("!BADKEY", x))
		}
	}
	return attrs
}

// StdLogger adapts slog to the standard library log.Logger interface.
// Many third-party libraries accept a logger with Printf/Println methods.
// This adapter routes those calls through slog with optional message parsing.
type StdLogger struct {
	handler      slog.Handler
	defaultLevel slog.Level
	parser       LogParser
	attrs        []slog.Attr
	capturePC    bool
}

// StdLoggerOption configures a StdLogger.
type StdLoggerOption func(*StdLogger)

// WithParser sets a custom parser to extract level and attributes from messages.
func WithParser(parser LogParser) StdLoggerOption {
	return func(l *StdLogger) {
		l.parser = parser
	}
}

// WithAttrs adds attributes that will be included with every log message.
// Arguments are converted to attributes as if by [slog.Logger.Log].
func WithAttrs(attrs ...any) StdLoggerOption {
	return func(l *StdLogger) {
		l.attrs = append(l.attrs, argsToAttrs(attrs)...)
	}
}

// WithCapturePC enables program counter capture for accurate source location.
// When enabled, log entries will show the caller's file:line instead of stdlog.go.
// This adds slight overhead due to runtime.Callers.
func WithCapturePC(capture bool) StdLoggerOption {
	return func(l *StdLogger) {
		l.capturePC = capture
	}
}

// NewStdLogger creates a new StdLogger that routes Printf/Println calls to slog.
//
// The defaultLevel is used when the parser cannot determine the level from the
// message, or when no parser is configured.
//
// Example:
//
//	// Simple adapter at info level
//	stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelInfo)
//
//	// With a custom parser for bracketed prefixes like "[DEBUG] message"
//	stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelInfo,
//	    sloghelper.WithParser(sloghelper.BracketedLevelParser))
//
//	// With static attributes
//	stdLog := sloghelper.NewStdLogger(slog.Default(), slog.LevelDebug,
//	    sloghelper.WithAttrs("component", "mqtt"))
func NewStdLogger(logger *slog.Logger, defaultLevel slog.Level, opts ...StdLoggerOption) *StdLogger {
	l := &StdLogger{
		handler:      logger.Handler(),
		defaultLevel: defaultLevel,
		capturePC:    true, // Enable by default for accurate source locations
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// Printf implements the Printf method expected by many logging interfaces.
func (l *StdLogger) Printf(format string, v ...any) {
	l.log(fmt.Sprintf(format, v...))
}

// Println implements the Println method expected by many logging interfaces.
func (l *StdLogger) Println(v ...any) {
	l.log(fmt.Sprintln(v...))
}

// Print implements the Print method for compatibility.
func (l *StdLogger) Print(v ...any) {
	l.log(fmt.Sprint(v...))
}

func (l *StdLogger) log(raw string) {
	raw = strings.TrimSpace(raw)

	level := l.defaultLevel
	message := raw
	var parsedAttrs []any

	if l.parser != nil {
		level, message, parsedAttrs = l.parser(raw, l.defaultLevel)
	}

	if !l.handler.Enabled(context.Background(), level) {
		return
	}

	// Capture program counter for source location
	var pc uintptr
	if l.capturePC {
		var pcs [1]uintptr
		// skip [runtime.Callers, log, Printf/Println/Print] to get caller
		runtime.Callers(3, pcs[:])
		pc = pcs[0]
	}

	// Build the record
	r := slog.NewRecord(time.Now(), level, message, pc)

	// Add static attrs
	r.AddAttrs(l.attrs...)

	// Add parsed attrs
	r.AddAttrs(argsToAttrs(parsedAttrs)...)

	_ = l.handler.Handle(context.Background(), r)
}

// BracketedLevelParser parses messages with a bracketed level prefix like "[DEBUG] message".
// It extracts the level and returns the remaining message.
// If no bracket prefix is found, returns the default level and original message.
func BracketedLevelParser(raw string, defaultLevel slog.Level) (slog.Level, string, []any) {
	if len(raw) < 3 || raw[0] != '[' {
		return defaultLevel, raw, nil
	}

	end := strings.Index(raw, "]")
	if end == -1 {
		return defaultLevel, raw, nil
	}

	levelStr := raw[1:end]
	level, ok := ParseLevel(levelStr)
	if !ok {
		return defaultLevel, raw, nil
	}

	message := strings.TrimSpace(raw[end+1:])
	return level, message, nil
}

// BracketedModuleParser parses messages with a bracketed module prefix like "[client] message".
// It extracts the module name as an attribute and returns the remaining message.
// The attrKey parameter specifies the attribute key for the module name.
func BracketedModuleParser(attrKey string) LogParser {
	return func(raw string, defaultLevel slog.Level) (slog.Level, string, []any) {
		if len(raw) < 3 || raw[0] != '[' {
			return defaultLevel, raw, nil
		}

		end := strings.Index(raw, "]")
		if end == -1 {
			return defaultLevel, raw, nil
		}

		module := raw[1:end]
		message := strings.TrimSpace(raw[end+1:])

		return defaultLevel, message, []any{attrKey, module}
	}
}

// ChainParsers combines multiple parsers, applying them in order.
// Each parser receives the message from the previous parser.
// Levels are taken from the first parser that returns a non-default level.
// Attributes from all parsers are combined.
func ChainParsers(parsers ...LogParser) LogParser {
	return func(raw string, defaultLevel slog.Level) (slog.Level, string, []any) {
		level := defaultLevel
		message := raw
		var allAttrs []any

		for _, parser := range parsers {
			parsedLevel, parsedMessage, attrs := parser(message, defaultLevel)
			message = parsedMessage
			allAttrs = append(allAttrs, attrs...)

			// Take the first non-default level
			if level == defaultLevel && parsedLevel != defaultLevel {
				level = parsedLevel
			}
		}

		return level, message, allAttrs
	}
}

// NewLogLogger returns a standard library *log.Logger that routes output through slog.
// This is useful for APIs that specifically require a *log.Logger.
//
// Unlike slog.NewLogLogger, this version supports message parsing for level/attribute
// extraction and static attributes.
//
// Example:
//
//	// Simple bridge at info level (equivalent to slog.NewLogLogger)
//	stdLog := sloghelper.NewLogLogger(slog.Default(), slog.LevelInfo)
//
//	// With parsing to extract level from bracketed prefixes
//	stdLog := sloghelper.NewLogLogger(slog.Default(), slog.LevelInfo,
//	    sloghelper.WithParser(sloghelper.BracketedLevelParser))
//
//	// With static attributes
//	stdLog := sloghelper.NewLogLogger(slog.Default(), slog.LevelDebug,
//	    sloghelper.WithAttrs("component", "http"))
func NewLogLogger(logger *slog.Logger, defaultLevel slog.Level, opts ...StdLoggerOption) *log.Logger {
	w := &stdLogWriter{
		handler:      logger.Handler(),
		defaultLevel: defaultLevel,
		capturePC:    true,
	}
	for _, opt := range opts {
		// Apply options to the writer via a temporary StdLogger
		tmp := &StdLogger{
			handler:      w.handler,
			defaultLevel: w.defaultLevel,
			capturePC:    w.capturePC,
		}
		opt(tmp)
		w.parser = tmp.parser
		w.attrs = tmp.attrs
		w.capturePC = tmp.capturePC
	}
	return log.New(w, "", 0)
}

// stdLogWriter implements io.Writer for use with log.Logger.
// It processes each write as a log message.
type stdLogWriter struct {
	handler      slog.Handler
	defaultLevel slog.Level
	parser       LogParser
	attrs        []slog.Attr
	capturePC    bool
}

func (w *stdLogWriter) Write(p []byte) (n int, err error) {
	origLen := len(p)

	// Remove trailing newline (log.Logger always adds one)
	msg := string(bytes.TrimSuffix(p, []byte{'\n'}))
	msg = strings.TrimSpace(msg)

	level := w.defaultLevel
	message := msg
	var parsedAttrs []any

	if w.parser != nil {
		level, message, parsedAttrs = w.parser(msg, w.defaultLevel)
	}

	if !w.handler.Enabled(context.Background(), level) {
		return origLen, nil
	}

	// Capture program counter for source location
	var pc uintptr
	if w.capturePC {
		var pcs [1]uintptr
		// skip [runtime.Callers, Write, log.Logger.Output, log.Print/Printf/Println] to get caller
		runtime.Callers(4, pcs[:])
		pc = pcs[0]
	}

	// Build the record
	r := slog.NewRecord(time.Now(), level, message, pc)

	// Add static attrs
	r.AddAttrs(w.attrs...)

	// Add parsed attrs
	r.AddAttrs(argsToAttrs(parsedAttrs)...)

	_ = w.handler.Handle(context.Background(), r)
	return origLen, nil
}

// Ensure stdLogWriter implements io.Writer
var _ io.Writer = (*stdLogWriter)(nil)
