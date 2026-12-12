package main

// Logging: log/slog to stderr with a level per component, chosen by --log-level / $WHOAMI_LOG_LEVEL:
//   info                 every component at info
//   info,http=debug      info, the request handling at debug
// Components: main, http. --log-format / $WHOAMI_LOG_FORMAT: text (key=value) or json.
// The access log is separate: one Apache Combined line per request on stdout (accesslog.go).

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
)

const (
	EnvLogLevel  = "WHOAMI_LOG_LEVEL"
	EnvLogFormat = "WHOAMI_LOG_FORMAT"
)

var logComponents = []string{"main", "http"}

// LogSpec is a parsed --log-level: the default level and the levels of single components.
type LogSpec struct {
	Default slog.Level
	Comp    map[string]slog.Level
}

// ParseLogSpec reads "level[,component=level...]"; levels are debug, info, warn, error.
func ParseLogSpec(s string) (LogSpec, error) {
	spec := LogSpec{Default: slog.LevelInfo, Comp: map[string]slog.Level{}}
	seenDefault := false
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		comp, lvl, hasComp := strings.Cut(part, "=")
		if !hasComp {
			lvl, comp = comp, ""
		}
		var l slog.Level
		if err := l.UnmarshalText([]byte(strings.TrimSpace(lvl))); err != nil {
			return spec, fmt.Errorf("log level %q: want debug, info, warn or error", lvl)
		}
		if !hasComp {
			if seenDefault {
				return spec, fmt.Errorf("log level %q: two default levels", s)
			}
			spec.Default, seenDefault = l, true
			continue
		}
		comp = strings.TrimSpace(comp)
		if !knownComponent(comp) {
			return spec, fmt.Errorf("log level: unknown component %q (known: %s)", comp, strings.Join(logComponents, ", "))
		}
		spec.Comp[comp] = l
	}
	return spec, nil
}

func knownComponent(c string) bool {
	for _, k := range logComponents {
		if k == c {
			return true
		}
	}
	return false
}

// Level of a component.
func (s LogSpec) Level(comp string) slog.Level {
	if l, ok := s.Comp[comp]; ok {
		return l
	}
	return s.Default
}

func (s LogSpec) String() string {
	parts := []string{strings.ToLower(s.Default.String())}
	comps := make([]string, 0, len(s.Comp))
	for c := range s.Comp {
		comps = append(comps, c)
	}
	sort.Strings(comps)
	for _, c := range comps {
		parts = append(parts, c+"="+strings.ToLower(s.Comp[c].String()))
	}
	return strings.Join(parts, ",")
}

// compHandler drops records below its component's level and passes the rest to the shared handler.
type compHandler struct {
	level slog.Level
	next  slog.Handler
}

func (h compHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.level && h.next.Enabled(ctx, l)
}
func (h compHandler) Handle(ctx context.Context, r slog.Record) error { return h.next.Handle(ctx, r) }
func (h compHandler) WithAttrs(a []slog.Attr) slog.Handler {
	return compHandler{h.level, h.next.WithAttrs(a)}
}
func (h compHandler) WithGroup(n string) slog.Handler {
	return compHandler{h.level, h.next.WithGroup(n)}
}

var (
	logMu   sync.RWMutex
	loggers = map[string]*slog.Logger{}
)

// SetupLogging points every component logger at out. format: text or json.
func SetupLogging(out io.Writer, spec LogSpec, format string) error {
	opts := &slog.HandlerOptions{Level: slog.LevelDebug}
	var base slog.Handler
	switch format {
	case "text":
		base = slog.NewTextHandler(out, opts)
	case "json":
		base = slog.NewJSONHandler(out, opts)
	default:
		return fmt.Errorf("log format %q: want text or json", format)
	}
	logMu.Lock()
	defer logMu.Unlock()
	for _, c := range logComponents {
		loggers[c] = slog.New(compHandler{spec.Level(c), base}).With("component", c)
	}
	return nil
}

// lg returns the logger of a component; before SetupLogging it discards everything.
func lg(comp string) *slog.Logger {
	logMu.RLock()
	defer logMu.RUnlock()
	if l, ok := loggers[comp]; ok {
		return l
	}
	return slog.New(slog.DiscardHandler)
}
