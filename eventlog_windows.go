//go:build windows

package sloghelper

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/MatusOllah/slogcolor"
	"golang.org/x/sys/windows/svc/eventlog"
)

// Event IDs for different log levels (must be 1-1000 for EventCreate.exe compatibility)
const (
	eventIDDebug = 1
	eventIDInfo  = 2
	eventIDWarn  = 3
	eventIDError = 4
)

func newEventLogLogger(opts *Options) *slog.Logger {
	if opts.EventLogSource == "" {
		colorOpts := slogcolor.DefaultOptions
		colorOpts.Level = opts.Level
		logger := slog.New(slogcolor.NewHandler(os.Stderr, colorOpts))
		logger.Error("EventLogSource is required for eventlog format, falling back to color")
		return logger
	}

	log, err := eventlog.Open(opts.EventLogSource)
	if err != nil {
		colorOpts := slogcolor.DefaultOptions
		colorOpts.Level = opts.Level
		logger := slog.New(slogcolor.NewHandler(os.Stderr, colorOpts))
		logger.Warn("Failed to open Windows Event Log, falling back to color",
			"source", opts.EventLogSource, "error", err)
		return logger
	}

	return slog.New(&eventLogHandler{
		log:   log,
		level: opts.Level,
	})
}

// eventLogHandler implements slog.Handler for Windows Event Log.
type eventLogHandler struct {
	log   *eventlog.Log
	level slog.Level
	attrs []slog.Attr
	group string
}

func (h *eventLogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *eventLogHandler) Handle(_ context.Context, r slog.Record) error {
	var sb strings.Builder
	sb.WriteString(r.Message)

	// Add pre-existing attrs from WithAttrs
	for _, a := range h.attrs {
		sb.WriteString(" ")
		if h.group != "" {
			sb.WriteString(h.group)
			sb.WriteString(".")
		}
		sb.WriteString(a.Key)
		sb.WriteString("=")
		sb.WriteString(formatEventLogValue(a.Value))
	}

	// Add attrs from this record
	r.Attrs(func(a slog.Attr) bool {
		sb.WriteString(" ")
		if h.group != "" {
			sb.WriteString(h.group)
			sb.WriteString(".")
		}
		sb.WriteString(a.Key)
		sb.WriteString("=")
		sb.WriteString(formatEventLogValue(a.Value))
		return true
	})

	msg := sb.String()

	switch {
	case r.Level >= slog.LevelError:
		return h.log.Error(eventIDError, msg)
	case r.Level >= slog.LevelWarn:
		return h.log.Warning(eventIDWarn, msg)
	default:
		// Info and Debug both map to Info in Windows Event Log
		eid := eventIDInfo
		if r.Level < slog.LevelInfo {
			eid = eventIDDebug
		}
		return h.log.Info(uint32(eid), msg)
	}
}

func (h *eventLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newAttrs := make([]slog.Attr, len(h.attrs), len(h.attrs)+len(attrs))
	copy(newAttrs, h.attrs)
	newAttrs = append(newAttrs, attrs...)
	return &eventLogHandler{
		log:   h.log,
		level: h.level,
		attrs: newAttrs,
		group: h.group,
	}
}

func (h *eventLogHandler) WithGroup(name string) slog.Handler {
	newGroup := name
	if h.group != "" {
		newGroup = h.group + "." + name
	}
	return &eventLogHandler{
		log:   h.log,
		level: h.level,
		attrs: h.attrs,
		group: newGroup,
	}
}

func formatEventLogValue(v slog.Value) string {
	switch v.Kind() {
	case slog.KindString:
		s := v.String()
		if strings.ContainsAny(s, " \t\n\"") {
			return fmt.Sprintf("%q", s)
		}
		return s
	default:
		return v.String()
	}
}

// InstallEventSource registers the event source in the Windows registry.
// This is required before the application can write to the Event Log.
// It uses EventCreate.exe as the message file, which limits event IDs to 1-1000.
//
// This function requires administrative privileges and should typically be
// called during application installation, not at runtime.
func InstallEventSource(source string) error {
	return eventlog.InstallAsEventCreate(source, eventlog.Info|eventlog.Warning|eventlog.Error)
}

// RemoveEventSource removes the event source registration from the Windows registry.
// This should be called during application uninstallation.
//
// This function requires administrative privileges.
func RemoveEventSource(source string) error {
	return eventlog.Remove(source)
}
