package main

// The handler: what the server knows about itself and about the request, as an HTML page (browsers), tables (curl
// and other consoles, textview.go), raw plain text (?format=raw or ?raw, for scripts) or JSON. Read-only by design: GET and HEAD only, no request body, no files, nothing that
// lets a client make the server do work beyond rendering one bounded page.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	healthPath = "/healthz"

	// maxURI: longer request targets get 414. The server's header limit (maxHeaderBytes) bounds them anyway.
	maxURI = 2048
	// maxShownHeaders / maxShownValue bound the page: a client cannot make it large.
	maxShownHeaders = 100
	maxShownValue   = 1024
)

// Options of the handler (flags / environment, main.go).
type Options struct {
	Name        string // label of this instance, shown first (WHOAMI_NAME)
	ShowIPs     bool   // list the addresses of the network interfaces (off by default: internal addresses)
	TrustProxy  bool   // the client is the last X-Forwarded-For address (only behind a proxy that sets it)
	MaxInFlight int    // requests served at once; more get 503
	Now         func() time.Time
	Hostname    func() (string, error)
	InterfaceIP func() ([]net.Addr, error)
}

// Info is what one response shows.
type Info struct {
	Name     string    `json:"name,omitempty"`
	Hostname string    `json:"hostname"`
	Version  string    `json:"version"`
	Time     time.Time `json:"time"`
	IPs      []string  `json:"ips,omitempty"`
	Request  Request   `json:"request"`
}

// Request is what the server saw of the request.
type Request struct {
	Method     string   `json:"method"`
	URI        string   `json:"uri"`
	Proto      string   `json:"proto"`
	Host       string   `json:"host"`
	RemoteAddr string   `json:"remote_addr"`
	ClientIP   string   `json:"client_ip"`
	Headers    []Header `json:"headers"`
	// HeadersOmitted: headers beyond maxShownHeaders that are not shown.
	HeadersOmitted int `json:"headers_omitted,omitempty"`
}

// Header is one header line; Redacted ones show only their length.
type Header struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Redacted bool   `json:"redacted,omitempty"`
}

// sensitiveHeaders are never shown, whatever their value: credentials and session data of the client, which a page
// shown on a screen or saved in a log must not carry.
var sensitiveHeaders = map[string]bool{
	"Authorization":        true,
	"Proxy-Authorization":  true,
	"Cookie":               true,
	"Set-Cookie":           true,
	"X-Api-Key":            true,
	"X-Auth-Token":         true,
	"X-Csrf-Token":         true,
	"X-Xsrf-Token":         true,
	"X-Amz-Security-Token": true,
}

// sensitiveParts: a header whose name contains one of these is hidden too.
var sensitiveParts = []string{"auth", "token", "secret", "passw", "apikey", "api-key", "session", "cookie", "signature"}

func isSensitive(name string) bool {
	if sensitiveHeaders[http.CanonicalHeaderKey(name)] {
		return true
	}
	l := strings.ToLower(name)
	for _, p := range sensitiveParts {
		if strings.Contains(l, p) {
			return true
		}
	}
	return false
}

// maxTableRenders: console tables drawn at once (each takes up to ~4 MB for the largest page, textview.go); more wait
// for a slot, so the memory of the drawing stays bounded whatever MaxInFlight is.
const maxTableRenders = 4

type handler struct {
	opts   Options
	slots  chan struct{}
	tables chan struct{}
}

// newHandler returns the whole HTTP handler (without the access log).
func newHandler(o Options) http.Handler {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Hostname == nil {
		o.Hostname = os.Hostname
	}
	if o.InterfaceIP == nil {
		o.InterfaceIP = net.InterfaceAddrs
	}
	if o.MaxInFlight <= 0 {
		o.MaxInFlight = 64
	}
	return &handler{opts: o, slots: make(chan struct{}, o.MaxInFlight), tables: make(chan struct{}, maxTableRenders)}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w.Header())
	log := lg("http")

	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		log.Warn("busy: request refused", "client", clientIP(r, h.opts.TrustProxy), "max_in_flight", h.opts.MaxInFlight)
		w.Header().Set("Retry-After", "1")
		plainError(w, http.StatusServiceUnavailable)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		log.Debug("method not allowed", "method", logField(r.Method), "client", clientIP(r, h.opts.TrustProxy))
		w.Header().Set("Allow", "GET, HEAD")
		plainError(w, http.StatusMethodNotAllowed)
		return
	}
	// a GET has no body; one that sends a body is not read, and the connection is closed rather than drained
	if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		log.Debug("request with a body refused", "client", clientIP(r, h.opts.TrustProxy), "content_length", r.ContentLength)
		w.Header().Set("Connection", "close")
		plainError(w, http.StatusRequestEntityTooLarge)
		return
	}
	if len(r.RequestURI) > maxURI {
		log.Debug("request URI too long", "client", clientIP(r, h.opts.TrustProxy), "length", len(r.RequestURI))
		plainError(w, http.StatusRequestURITooLong)
		return
	}

	if r.URL.Path == healthPath {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
		return
	}

	info := h.collect(r)
	format, ok := negotiate(r)
	if !ok {
		plainError(w, http.StatusBadRequest)
		return
	}
	w.Header().Set("Vary", "Accept")
	var err error
	switch format {
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		err = renderHTML(w, info)
	case "json":
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		err = enc.Encode(info)
	case "raw":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		err = renderRaw(w, info)
	default:
		select { // blocks until a drawing slot is free or the client is gone
		case h.tables <- struct{}{}:
		case <-r.Context().Done():
			log.Debug("client gone while waiting to draw", "client", info.Request.ClientIP)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		err = renderTable(w, info)
		<-h.tables
	}
	if err != nil {
		log.Debug("write failed", "client", info.Request.ClientIP, "format", format, "err", err)
		return
	}
	log.Debug("served", "client", info.Request.ClientIP, "format", format, "headers", len(info.Request.Headers))
}

// collect builds the Info of a request; every client-controlled string is bounded.
func (h *handler) collect(r *http.Request) Info {
	host, err := h.opts.Hostname()
	if err != nil {
		lg("http").Warn("hostname unknown", "err", err)
		host = "unknown"
	}
	info := Info{
		Name:     h.opts.Name,
		Hostname: host,
		Version:  version,
		Time:     h.opts.Now(),
		Request: Request{
			Method:     r.Method,
			URI:        r.RequestURI,
			Proto:      r.Proto,
			Host:       bound(r.Host),
			RemoteAddr: r.RemoteAddr,
			ClientIP:   clientIP(r, h.opts.TrustProxy),
		},
	}
	if h.opts.ShowIPs {
		info.IPs = h.interfaceIPs()
	}

	names := make([]string, 0, len(r.Header))
	for n := range r.Header {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, v := range r.Header[n] {
			if len(info.Request.Headers) >= maxShownHeaders {
				info.Request.HeadersOmitted++
				continue
			}
			hd := Header{Name: bound(n)}
			if isSensitive(n) {
				hd.Value, hd.Redacted = "hidden, "+strconv.Itoa(len(v))+" bytes", true
			} else {
				hd.Value = bound(v)
			}
			info.Request.Headers = append(info.Request.Headers, hd)
		}
	}
	return info
}

func (h *handler) interfaceIPs() []string {
	addrs, err := h.opts.InterfaceIP()
	if err != nil {
		lg("http").Warn("interface addresses unknown", "err", err)
		return nil
	}
	var ips []string
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() {
			continue
		}
		ips = append(ips, ipn.IP.String())
	}
	return ips
}

// negotiate picks the format: ?format=html|text|raw|json first (?raw alone is short for ?format=raw), then the
// Accept header (browsers ask for text/html, curl sends */*). Anything else in ?format is an error.
func negotiate(r *http.Request) (string, bool) {
	q := r.URL.Query()
	if f := q.Get("format"); f != "" {
		switch f {
		case "html", "text", "raw", "json":
			return f, true
		}
		return "", false
	}
	if q.Has("raw") {
		return "raw", true
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	switch {
	case strings.Contains(accept, "text/html"):
		return "html", true
	case strings.Contains(accept, "application/json"):
		return "json", true
	}
	return "text", true
}

// bound cuts a client-controlled string to maxShownValue bytes (on a rune boundary).
func bound(s string) string { return boundTo(s, maxShownValue) }

// boundTo cuts s to n bytes (on a rune boundary) and says how long it was.
func boundTo(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return truncate(s, n) + "… (" + strconv.Itoa(len(s)) + " bytes)"
}

// decodeRune decodes the first rune of s; -1 for a byte that does not start valid UTF-8.
func decodeRune(s string) (rune, int) {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError && size <= 1 {
		return -1, 1
	}
	return r, size
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// safeText makes a client-controlled string harmless on a terminal: control characters (ANSI escapes, carriage
// returns), bidirectional overrides and invalid UTF-8 become visible escapes, so a header cannot rewrite the screen
// or hide text.
func safeText(s string) string {
	var b strings.Builder
	for i, w := 0, 0; i < len(s); i += w {
		r, size := utf8.DecodeRuneInString(s[i:])
		w = size
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			fmt.Fprintf(&b, `\x%02x`, r)
		case unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' || r == '\ufeff':
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// renderRaw writes the raw plain-text form (no colours, no borders: for scripts and logs); times in the server's
// local time zone.
func renderRaw(w http.ResponseWriter, in Info) error {
	var b strings.Builder
	row := func(k, v string) { fmt.Fprintf(&b, "%-12s %s\n", k+":", safeText(v)) }
	if in.Name != "" {
		row("Name", in.Name)
	}
	row("Hostname", in.Hostname)
	for _, ip := range in.IPs {
		row("IP", ip)
	}
	row("Version", in.Version)
	row("Time", in.Time.In(time.Local).Format("2006-01-02 15:04:05 MST"))
	b.WriteString("\n")
	row("Request", in.Request.Method+" "+in.Request.URI+" "+in.Request.Proto)
	row("Host", in.Request.Host)
	row("Client", in.Request.ClientIP)
	row("RemoteAddr", in.Request.RemoteAddr)
	b.WriteString("\nHeaders:\n")
	for _, h := range in.Request.Headers {
		v := h.Value
		if h.Redacted {
			v = "[" + v + "]"
		}
		fmt.Fprintf(&b, "  %s: %s\n", safeText(h.Name), safeText(v))
	}
	if in.Request.HeadersOmitted > 0 {
		fmt.Fprintf(&b, "  (%d more not shown)\n", in.Request.HeadersOmitted)
	}
	_, err := w.Write([]byte(b.String()))
	return err
}

// setSecurityHeaders: the page loads nothing from anywhere, cannot be framed, is not cached or indexed; the inline
// style and script are allowed by their hashes only (page.go).
func setSecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), "+
		"microphone=(), payment=(), usb=(), interest-cohort=()")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
}

func plainError(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	_, _ = fmt.Fprintf(w, "%d %s\n", code, http.StatusText(code))
}
