package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func testHandler(o Options) http.Handler {
	o.Hostname = func() (string, error) { return "host-1", nil }
	o.Now = func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	o.InterfaceIP = func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			&net.IPNet{IP: net.ParseIP("10.0.0.5"), Mask: net.CIDRMask(24, 32)},
		}, nil
	}
	return newHandler(o)
}

func do(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestNegotiation(t *testing.T) {
	h := testHandler(Options{})
	cases := []struct {
		accept, query, ctype string
	}{
		{"text/html,application/xhtml+xml,*/*;q=0.8", "", "text/html; charset=utf-8"},
		{"*/*", "", "text/plain; charset=utf-8"},
		{"", "", "text/plain; charset=utf-8"},
		{"application/json", "", "application/json"},
		{"text/html", "?format=text", "text/plain; charset=utf-8"},
		{"*/*", "?format=json", "application/json"},
		{"*/*", "?format=html", "text/html; charset=utf-8"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/"+c.query, nil)
		if c.accept != "" {
			r.Header.Set("Accept", c.accept)
		}
		w := do(t, h, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != c.ctype {
			t.Errorf("Accept %q %s: %d %q, want %q", c.accept, c.query, w.Code, w.Header().Get("Content-Type"), c.ctype)
		}
		if w.Header().Get("Vary") != "Accept" {
			t.Errorf("no Vary: Accept")
		}
	}
	if w := do(t, h, httptest.NewRequest("GET", "/?format=xml", nil)); w.Code != 400 {
		t.Errorf("format=xml: %d, want 400", w.Code)
	}
}

func TestJSON(t *testing.T) {
	h := testHandler(Options{Name: "edge-1", ShowIPs: true})
	r := httptest.NewRequest("GET", "/a?b=c", nil)
	r.Header.Set("Accept", "application/json")
	r.Header.Set("X-Test", "1")
	w := do(t, h, r)
	var in Info
	if err := json.Unmarshal(w.Body.Bytes(), &in); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	if in.Name != "edge-1" || in.Hostname != "host-1" || in.Request.URI != "/a?b=c" || in.Request.Method != "GET" {
		t.Errorf("unexpected info: %+v", in)
	}
	if len(in.IPs) != 1 || in.IPs[0] != "10.0.0.5" {
		t.Errorf("IPs %v, want only 10.0.0.5 (no loopback)", in.IPs)
	}
}

func TestIPsHiddenByDefault(t *testing.T) {
	w := do(t, testHandler(Options{}), httptest.NewRequest("GET", "/?format=json", nil))
	if strings.Contains(w.Body.String(), "10.0.0.5") {
		t.Errorf("interface address shown without --show-ips")
	}
}

func TestSensitiveHeadersHidden(t *testing.T) {
	h := testHandler(Options{})
	secrets := map[string]string{
		"Authorization":             "Bearer s3cr3t-value-1",
		"Proxy-Authorization":       "Basic s3cr3t-value-2",
		"Cookie":                    "session=s3cr3t-value-3",
		"X-Api-Key":                 "s3cr3t-value-4",
		"X-Custom-Token":            "s3cr3t-value-5",
		"X-Forwarded-Authorization": "s3cr3t-value-6",
		"X-Client-Secret":           "s3cr3t-value-7",
		"X-Session-Id":              "s3cr3t-value-8",
	}
	for _, f := range []string{"text", "raw", "html", "json"} {
		r := httptest.NewRequest("GET", "/?format="+f, nil)
		for k, v := range secrets {
			r.Header.Set(k, v)
		}
		r.Header.Set("X-Visible", "plain-value")
		body := do(t, h, r).Body.String()
		if strings.Contains(body, "s3cr3t") {
			t.Errorf("%s: a secret value is shown", f)
		}
		if !strings.Contains(body, "plain-value") {
			t.Errorf("%s: an ordinary header is missing", f)
		}
		if !strings.Contains(body, "hidden, 20 bytes") {
			t.Errorf("%s: no length of a hidden header", f)
		}
	}
}

func TestHTMLEscapes(t *testing.T) {
	h := testHandler(Options{})
	r := httptest.NewRequest("GET", "/", nil)
	r.RequestURI = `/<script>alert(1)</script>?x="><img src=x onerror=alert(2)>`
	r.Header.Set("Accept", "text/html")
	r.Header.Set("X-Evil", `<script>alert(3)</script>`)
	r.Header.Set(`X-<b>`, "1")
	r.Host = `<i>host</i>`
	body := do(t, h, r).Body.String()
	for _, bad := range []string{"<script>alert", "<img src=x", "<b>", "<i>host"} {
		if strings.Contains(body, bad) {
			t.Errorf("unescaped %q in the page", bad)
		}
	}
	if n := strings.Count(body, "<script>"); n != 1 {
		t.Errorf("%d script elements, want only the page's own", n)
	}
}

func TestCSPMatchesPage(t *testing.T) {
	w := do(t, testHandler(Options{}), httptest.NewRequest("GET", "/?format=html", nil))
	csp := w.Header().Get("Content-Security-Policy")
	body := w.Body.String()
	for _, tag := range []string{"style", "script"} {
		m := regexp.MustCompile(`(?s)<` + tag + `>(.*?)</` + tag + `>`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("no <%s> in the page", tag)
		}
		sum := sha256.Sum256([]byte(m[1]))
		want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !strings.Contains(csp, tag+"-src "+want) {
			t.Errorf("CSP %q does not allow the page's <%s> (%s)", csp, tag, want)
		}
	}
	for _, d := range []string{"default-src 'none'", "frame-ancestors 'none'", "form-action 'none'", "base-uri 'none'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("CSP lacks %q", d)
		}
	}
	if strings.Contains(csp, "unsafe") {
		t.Errorf("CSP has unsafe-*: %q", csp)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h := testHandler(Options{})
	for _, r := range []*http.Request{
		httptest.NewRequest("GET", "/", nil),
		httptest.NewRequest("POST", "/", strings.NewReader("x")),
		httptest.NewRequest("GET", healthPath, nil),
	} {
		w := do(t, h, r)
		for k, v := range map[string]string{
			"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer",
			"Cache-Control": "no-store", "Cross-Origin-Resource-Policy": "same-origin",
		} {
			if got := w.Header().Get(k); got != v {
				t.Errorf("%s %s: %s = %q, want %q", r.Method, r.URL.Path, k, got, v)
			}
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("CORS header set")
		}
	}
}

func TestMethods(t *testing.T) {
	h := testHandler(Options{})
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH", "OPTIONS", "TRACE", "CONNECT", "PROPFIND"} {
		w := do(t, h, httptest.NewRequest(m, "/", nil))
		if w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: %d Allow=%q, want 405 GET, HEAD", m, w.Code, w.Header().Get("Allow"))
		}
	}
	if w := do(t, h, httptest.NewRequest("HEAD", "/", nil)); w.Code != 200 {
		t.Errorf("HEAD: %d", w.Code)
	}
}

func TestBodyRefused(t *testing.T) {
	r := httptest.NewRequest("GET", "/", strings.NewReader("payload"))
	w := do(t, testHandler(Options{}), r)
	if w.Code != 413 || w.Header().Get("Connection") != "close" {
		t.Errorf("GET with body: %d Connection=%q, want 413 close", w.Code, w.Header().Get("Connection"))
	}
}

func TestLongURI(t *testing.T) {
	w := do(t, testHandler(Options{}), httptest.NewRequest("GET", "/"+strings.Repeat("a", maxURI), nil))
	if w.Code != 414 {
		t.Errorf("long URI: %d, want 414", w.Code)
	}
}

func TestBoundedOutput(t *testing.T) {
	r := httptest.NewRequest("GET", "/?format=json", nil)
	for i := 0; i < 300; i++ {
		r.Header.Add("X-H"+strings.Repeat("x", i%7), strings.Repeat("v", 5000))
	}
	w := do(t, testHandler(Options{}), r)
	var in Info
	if err := json.Unmarshal(w.Body.Bytes(), &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Request.Headers) != maxShownHeaders || in.Request.HeadersOmitted != 200 {
		t.Errorf("headers shown %d omitted %d", len(in.Request.Headers), in.Request.HeadersOmitted)
	}
	for _, hd := range in.Request.Headers {
		if len(hd.Value) > maxShownValue+64 {
			t.Fatalf("value of %d bytes shown", len(hd.Value))
		}
	}
}

func TestBusy(t *testing.T) {
	hh := testHandler(Options{MaxInFlight: 1}).(*handler)
	hh.slots <- struct{}{} // one request in flight
	w := do(t, hh, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Errorf("busy: %d, want 503 with Retry-After", w.Code)
	}
	<-hh.slots
	if w := do(t, hh, httptest.NewRequest("GET", "/", nil)); w.Code != 200 {
		t.Errorf("after the slot is free: %d", w.Code)
	}
}

func TestTableWaitsForASlot(t *testing.T) {
	hh := testHandler(Options{}).(*handler)
	for range maxTableRenders {
		hh.tables <- struct{}{} // every drawing slot taken
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the client is gone
	w := do(t, hh, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
	if w.Body.Len() != 0 {
		t.Errorf("drew a table without a slot: %d bytes", w.Body.Len())
	}
	if w := do(t, hh, httptest.NewRequest("GET", "/?format=raw", nil)); w.Code != 200 || w.Body.Len() == 0 {
		t.Errorf("raw needs no drawing slot: %d", w.Code)
	}
	for range maxTableRenders {
		<-hh.tables
	}
	if w := do(t, hh, httptest.NewRequest("GET", "/", nil)); w.Body.Len() == 0 {
		t.Errorf("no table with free slots")
	}
}

func TestHealth(t *testing.T) {
	w := do(t, testHandler(Options{}), httptest.NewRequest("GET", healthPath, nil))
	if w.Code != 200 || w.Body.String() != "ok\n" {
		t.Errorf("healthz: %d %q", w.Code, w.Body.String())
	}
}

// sgr matches the colour / style sequences the table form draws itself (ESC [ … m); nothing else may be raw.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// vRuns: the pieces of the long test value in a table (other words have a lone v).
var vRuns = regexp.MustCompile(`v{8,}`)

func TestTextEscapesTerminalControls(t *testing.T) {
	for _, q := range []string{"?format=raw", "?format=text"} {
		r := httptest.NewRequest("GET", "/"+q, nil)
		r.Header.Set("X-Ansi", "\x1b[2J\x1b]0;pwned\x07red")
		r.Header["X-Bidi"] = []string{"abc\u202edcba"}
		r.Header["X-Bad"] = []string{"a\xffb\u0085c"}
		body := do(t, testHandler(Options{}), r).Body.String()
		if q == "?format=raw" && strings.ContainsRune(body, 0x1b) {
			t.Fatalf("%s: ESC in the raw output", q)
		}
		plain := sgr.ReplaceAllString(body, "")
		for _, c := range plain {
			if (unicode.IsControl(c) && c != '\n') || unicode.Is(unicode.Bidi_Control, c) || c == utf8.RuneError {
				t.Fatalf("%s: raw control character %U in the output", q, c)
			}
		}
		for _, want := range []string{`\x1b[2J`, `\u202e`, `\xff`, `\x85`} {
			if !strings.Contains(plain, want) {
				t.Errorf("%s: escape %s missing", q, want)
			}
		}
	}
}

func TestRawAndTableForms(t *testing.T) {
	h := testHandler(Options{Name: "edge-1"})
	get := func(target string) string {
		r := httptest.NewRequest("GET", target, nil)
		r.Header.Set("X-Long", strings.Repeat("v", 300))
		r.Header.Set("Authorization", "Bearer secret-value")
		w := do(t, h, r)
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("%s: %d %q", target, w.Code, w.Header().Get("Content-Type"))
		}
		return w.Body.String()
	}
	raw := get("/?format=raw")
	if short := get("/?raw"); strings.Replace(short, "GET /?raw ", "GET /?format=raw ", 1) != raw {
		t.Errorf("?raw differs from ?format=raw")
	}
	for _, want := range []string{"Name:        edge-1\n", "Headers:\n", "  X-Long: vvv", "  Authorization: [hidden, 19 bytes]"} {
		if !strings.Contains(raw, want) {
			t.Errorf("raw: %q missing", want)
		}
	}
	tbl := sgr.ReplaceAllString(get("/"), "")
	for _, want := range []string{"Server", "Request", "Headers (2)", "╭", "edge-1", "[hidden, 19 bytes]", "?format=raw"} {
		if !strings.Contains(tbl, want) {
			t.Errorf("table: %q missing", want)
		}
	}
	if strings.Contains(tbl, "secret-value") || strings.Contains(raw, "secret-value") {
		t.Errorf("credential shown")
	}
	// the 300-byte value is cut to maxTableValue and wraps: every line stays within the table width
	n := 0
	for _, line := range strings.Split(tbl, "\n") {
		if w := utf8.RuneCountInString(line); w > maxTableWidth {
			t.Errorf("line of %d runes > %d: %q", w, maxTableWidth, line)
		}
		for _, run := range vRuns.FindAllString(line, -1) {
			n += len(run)
		}
	}
	if n != maxTableValue || !strings.Contains(tbl, "(300 bytes)") {
		t.Errorf("long value: %d v shown, want %d and the full length", n, maxTableValue)
	}
	if !strings.Contains(raw, strings.Repeat("v", 300)) {
		t.Errorf("raw does not show the whole value")
	}
}

func FuzzSafeText(f *testing.F) {
	for _, s := range []string{"", "plain", "\x1b[31m", "a\u202eb", "\xff\xfe", "\u2028"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := safeText(s)
		if !utf8.ValidString(out) {
			t.Fatalf("invalid UTF-8 out of %q", s)
		}
		for _, c := range out {
			if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' || c == '\ufeff' {
				t.Fatalf("control %U left from %q", c, s)
			}
		}
	})
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.20.0.2:5555"
	r.Header.Add("X-Forwarded-For", "6.6.6.6, 7.7.7.7")
	r.Header.Add("X-Forwarded-For", "1.2.3.4")
	if got := clientIP(r, false); got != "172.20.0.2" {
		t.Errorf("without trust: %s", got)
	}
	if got := clientIP(r, true); got != "1.2.3.4" {
		t.Errorf("with trust: %s, want the last entry", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := clientIP(r, true); got != "172.20.0.2" {
		t.Errorf("bad XFF: %s, want the connection", got)
	}
}

func TestAccessLog(t *testing.T) {
	var out bytes.Buffer
	now := func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	h := accessLog(testHandler(Options{}), &out, AccessLogConfig{Format: "combined", Now: now})
	r := httptest.NewRequest("GET", "/x", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Set("User-Agent", "evil\"\n1.1.1.1 - - fake")
	do(t, h, r)
	do(t, h, httptest.NewRequest("GET", healthPath, nil))
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("%d lines, want 1 (healthz not logged, no injected line): %q", len(lines), out.String())
	}
	want := `192.0.2.1 - - [12/Dec/2026:10:00:00 +0000] "GET /x HTTP/1.1" 200 `
	if !strings.HasPrefix(lines[0], want) || !strings.HasSuffix(lines[0], `"-" "evil\"\x0a1.1.1.1 - - fake"`) {
		t.Errorf("line %q", lines[0])
	}
}

func TestAccessLogPrettyAndJSON(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	evil := "evil\"\n\x1b[31mFAKE \u202e"
	for _, f := range []string{"pretty", "json"} {
		for _, color := range []bool{false, true} {
			var out bytes.Buffer
			h := accessLog(testHandler(Options{}), &out, AccessLogConfig{Format: f, Color: color, Now: now})
			r := httptest.NewRequest("GET", "/p", nil)
			r.RemoteAddr = "192.0.2.1:1234"
			r.Header.Set("User-Agent", evil)
			do(t, h, r)
			line := out.String()
			if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") {
				t.Fatalf("%s: not one line: %q", f, line)
			}
			// the only escape sequences allowed are our own colours
			plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(line, "")
			if strings.ContainsAny(plain, "\x1b\u202e") {
				t.Errorf("%s color=%v: raw control from the client: %q", f, color, line)
			}
			if !color && strings.Contains(line, "\x1b") {
				t.Errorf("%s: colour without color", f)
			}
			if f == "json" {
				var m map[string]any
				if err := json.Unmarshal([]byte(line), &m); err != nil || m["status"] != float64(200) {
					t.Errorf("json line %q: %v", line, err)
				}
			}
			if f == "pretty" && (!strings.Contains(plain, " 200 GET") || !strings.Contains(plain, "192.0.2.1")) {
				t.Errorf("pretty line %q", plain)
			}
		}
	}
}

func TestParseLogSpec(t *testing.T) {
	s, err := ParseLogSpec("warn,http=debug")
	if err != nil || s.String() != "warn,http=debug" {
		t.Errorf("%v %v", s, err)
	}
	for _, bad := range []string{"loud", "info,info", "info,nope=debug"} {
		if _, err := ParseLogSpec(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRunFlags(t *testing.T) {
	var out, errb bytes.Buffer
	if rc := run([]string{"--version"}, &out, &errb); rc != 0 || !strings.HasPrefix(out.String(), "whoami ") {
		t.Errorf("--version: %d %q", rc, out.String())
	}
	for _, args := range [][]string{
		{"--log-level", "loud"}, {"--log-format", "xml"}, {"--max-in-flight", "0"}, {"extra"},
		{"--name", strings.Repeat("n", 129)}, {"--access-log-format", "xml"}, {"--color", "rainbow"},
	} {
		if rc := run(args, &out, &errb); rc != 2 {
			t.Errorf("%v: rc %d, want 2", args, rc)
		}
	}
}

func TestHealthcheckFlag(t *testing.T) {
	srv := httptest.NewServer(testHandler(Options{}))
	defer srv.Close()
	addr := strings.TrimPrefix(srv.URL, "http://")
	var out, errb bytes.Buffer
	if rc := run([]string{"--healthcheck", "--listen", addr}, &out, &errb); rc != 0 {
		t.Errorf("healthy server: rc %d %s", rc, errb.String())
	}
	if rc := run([]string{"--healthcheck", "--listen", "127.0.0.1:1"}, &out, &errb); rc != 1 {
		t.Errorf("no server: rc %d, want 1", rc)
	}
}
