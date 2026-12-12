package main

// Access log on stdout, one line per request, in one of three formats (--access-log-format):
//   pretty    (default) aligned columns for people, the time in the local time zone, the status coloured on a terminal:
//             2026-12-12 10:00:00 EET  200 GET  /path            1.2 KB    3ms  192.0.2.1  curl/8.5.0
//   combined  Apache / NCSA Combined Log Format, for log collectors:
//             192.0.2.1 - - [12/Dec/2026:10:00:00 +0200] "GET /path HTTP/1.1" 200 1234 "-" "curl/8.5.0"
//   json      one JSON object per line
// Every client-controlled field is escaped (quotes, backslashes, control characters as \xhh), so a request cannot
// break a line or fake another one; long fields are cut.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxLoggedField = 512

// AccessLogConfig: the format and whether to colour the pretty one.
type AccessLogConfig struct {
	Format     string // pretty, combined, json
	Color      bool
	TrustProxy bool
	Now        func() time.Time
}

func validAccessLogFormat(f string) bool { return f == "pretty" || f == "combined" || f == "json" }

// accessLog wraps a handler and writes one line per request. /healthz (the health check) is not logged.
func accessLog(next http.Handler, out io.Writer, c AccessLogConfig) http.Handler {
	if c.Now == nil {
		c.Now = time.Now
	}
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			next.ServeHTTP(w, r)
			return
		}
		start := c.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		e := entry{
			Time: start, Client: clientIP(r, c.TrustProxy), Method: r.Method, URI: r.RequestURI, Proto: r.Proto,
			Status: rec.status, Bytes: rec.bytes, Duration: c.Now().Sub(start), Referer: r.Referer(), UA: r.UserAgent(),
		}
		if r.Method == http.MethodHead {
			e.Bytes = 0 // net/http drops the body of a HEAD response
		}
		var line string
		switch c.Format {
		case "combined":
			line = e.combined()
		case "json":
			line = e.json()
		default:
			line = e.pretty(c.Color)
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = io.WriteString(out, line)
	})
}

type entry struct {
	Time     time.Time
	Client   string
	Method   string
	URI      string
	Proto    string
	Status   int
	Bytes    int64
	Duration time.Duration
	Referer  string
	UA       string
}

func (e entry) combined() string {
	return fmt.Sprintf("%s - - [%s] \"%s %s %s\" %d %s \"%s\" \"%s\"\n",
		orDash(field(e.Client)), e.Time.Format("02/Jan/2006:15:04:05 -0700"),
		field(e.Method), field(e.URI), field(e.Proto), e.Status, sizeField(e.Bytes),
		orDash(field(e.Referer)), orDash(field(e.UA)))
}

func (e entry) json() string {
	b, _ := json.Marshal(struct {
		Time       string  `json:"time"`
		Client     string  `json:"client"`
		Method     string  `json:"method"`
		URI        string  `json:"uri"`
		Proto      string  `json:"proto"`
		Status     int     `json:"status"`
		Bytes      int64   `json:"bytes"`
		DurationMS float64 `json:"duration_ms"`
		Referer    string  `json:"referer,omitempty"`
		UA         string  `json:"user_agent,omitempty"`
	}{
		e.Time.Format(time.RFC3339Nano), field(e.Client), field(e.Method), field(e.URI), field(e.Proto), e.Status,
		e.Bytes, float64(e.Duration.Microseconds()) / 1000, field(e.Referer), field(e.UA),
	})
	return string(b) + "\n"
}

// ANSI colours of the status in the pretty format (only on a terminal, or with --color always)
const (
	cReset  = "\x1b[0m"
	cDim    = "\x1b[2m"
	cGreen  = "\x1b[32m"
	cCyan   = "\x1b[36m"
	cYellow = "\x1b[33m"
	cRed    = "\x1b[31m"
	cBold   = "\x1b[1m"
)

func (e entry) pretty(color bool) string {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return code + s + cReset
	}
	sc := cGreen
	switch {
	case e.Status >= 500:
		sc = cRed
	case e.Status >= 400:
		sc = cYellow
	case e.Status >= 300:
		sc = cCyan
	}
	uri := field(e.URI)
	if len(uri) > 60 {
		uri = truncate(uri, 59) + "…"
	}
	ua := field(e.UA)
	if len(ua) > 80 {
		ua = truncate(ua, 79) + "…"
	}
	return fmt.Sprintf("%s  %s %-7s %-60s %9s %8s  %-15s  %s\n",
		paint(cDim, e.Time.In(time.Local).Format("2006-01-02 15:04:05 MST")),
		paint(cBold+sc, strconv.Itoa(e.Status)),
		field(e.Method), uri, humanBytes(e.Bytes), humanDuration(e.Duration),
		orDash(field(e.Client)), paint(cDim, orDash(ua)))
}

func humanBytes(n int64) string {
	switch {
	case n == 0:
		return "-"
	case n < 1024:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1024*1024:
		return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + " KB"
	}
	return strconv.FormatFloat(float64(n)/1024/1024, 'f', 1, 64) + " MB"
}

func humanDuration(d time.Duration) string {
	switch {
	case d < time.Millisecond:
		return strconv.FormatInt(d.Microseconds(), 10) + "µs"
	case d < time.Second:
		return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
	}
	return strconv.FormatFloat(d.Seconds(), 'f', 2, 64) + "s"
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// clientIP is the address of the client. With trustProxy it is the last address of X-Forwarded-For: the one the proxy
// in front (Traefik) added; earlier ones come from the client and can be forged. Otherwise the connection's address.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
			parts := strings.Split(xff[len(xff)-1], ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// field: a client-controlled value for the log, cut to maxLoggedField bytes and escaped.
func field(s string) string { return logField(truncate(s, maxLoggedField)) }

// logField escapes what could break the line or fake another one: quotes, backslashes, control characters, bytes
// that are not UTF-8 (as Apache does: \" \\ \xhh).
func logField(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(&b, "\\x%02x", c)
		case c >= 0x80:
			// keep valid UTF-8 text; escape the rest and C1 controls / bidi overrides like the text page does
			r, size := decodeRune(s[i:])
			if r < 0 {
				fmt.Fprintf(&b, "\\x%02x", c)
				continue
			}
			b.WriteString(safeText(s[i : i+size]))
			i += size - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func sizeField(n int64) string {
	if n == 0 {
		return "-"
	}
	return strconv.FormatInt(n, 10)
}
