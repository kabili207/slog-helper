//go:build linux

package sloghelper

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"unicode"

	"github.com/MatusOllah/slogcolor"
	slogjournal "github.com/systemd/slog-journal"
)

func newJournalLogger(opts *Options) *slog.Logger {
	handler, err := slogjournal.NewHandler(&slogjournal.Options{
		Level: opts.Level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			a.Key = toJournalKey(a.Key)
			return a
		},
	})
	if err != nil {
		// Fall back to color if journal unavailable
		colorOpts := slogcolor.DefaultOptions
		colorOpts.Level = opts.Level
		logger := slog.New(slogcolor.NewHandler(os.Stderr, colorOpts))
		logger.Warn("Failed to initialize journal logging, falling back to color", "error", err)
		return logger
	}
	return slog.New(&journalInlineHandler{inner: handler})
}

// toJournalKey converts a slog attribute key to a valid systemd journal field name.
// Journal keys must be uppercase, start with a letter or underscore, and contain
// only letters, digits, and underscores.
func toJournalKey(key string) string {
	var result strings.Builder
	result.Grow(len(key))
	for i, r := range key {
		if r >= 'a' && r <= 'z' {
			result.WriteRune(unicode.ToUpper(r))
		} else if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			result.WriteRune(r)
		} else if r == '_' || r == '.' || r == '-' {
			result.WriteRune('_')
		} else if i == 0 {
			result.WriteRune('_')
		}
	}
	s := result.String()
	if s == "" {
		return "_"
	}
	if s[0] >= '0' && s[0] <= '9' {
		return "_" + s
	}
	return s
}

// journalInlineHandler wraps a journal handler to inline attributes into the
// message text. This makes key=value pairs visible in default journalctl output
// without needing -o verbose.
type journalInlineHandler struct {
	inner slog.Handler
	attrs []slog.Attr
	group string
}

func (h *journalInlineHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *journalInlineHandler) Handle(ctx context.Context, r slog.Record) error {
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
		sb.WriteString(formatAttrValue(a.Value))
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
		sb.WriteString(formatAttrValue(a.Value))
		return true
	})

	newRecord := slog.NewRecord(r.Time, r.Level, sb.String(), r.PC)

	// Re-add attrs so they're still available as structured fields
	for _, a := range h.attrs {
		newRecord.AddAttrs(a)
	}
	r.Attrs(func(a slog.Attr) bool {
		newRecord.AddAttrs(a)
		return true
	})

	return h.inner.Handle(ctx, newRecord)
}

func (h *journalInlineHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newAttrs := make([]slog.Attr, len(h.attrs), len(h.attrs)+len(attrs))
	copy(newAttrs, h.attrs)
	newAttrs = append(newAttrs, attrs...)
	return &journalInlineHandler{
		inner: h.inner.WithAttrs(attrs),
		attrs: newAttrs,
		group: h.group,
	}
}

func (h *journalInlineHandler) WithGroup(name string) slog.Handler {
	newGroup := name
	if h.group != "" {
		newGroup = h.group + "." + name
	}
	return &journalInlineHandler{
		inner: h.inner.WithGroup(name),
		attrs: h.attrs,
		group: newGroup,
	}
}

func formatAttrValue(v slog.Value) string {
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
