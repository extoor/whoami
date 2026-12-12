// whoami: a small, read-only HTTP service that shows who answered (host name, version) and what it saw of the request
// (method, URI, client, headers). A browser gets an HTML page, curl gets plain text, ?format=json gets JSON.
// Credentials and cookies are never shown. Meant to run behind a reverse proxy (Traefik) to test routing.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

const (
	maxHeaderBytes    = 16 << 10
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func env(name, def string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return def
}

func envBool(name string, def bool) bool {
	if v, ok := os.LookupEnv(name); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func envInt(name string, def int) int {
	if v, ok := os.LookupEnv(name); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("whoami", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", env("WHOAMI_LISTEN", ":8080"), "address to listen on ($WHOAMI_LISTEN)")
	name := fs.String("name", env("WHOAMI_NAME", ""), "label of this instance, shown first ($WHOAMI_NAME)")
	showIPs := fs.Bool("show-ips", envBool("WHOAMI_SHOW_IPS", false), "show the addresses of the network interfaces ($WHOAMI_SHOW_IPS)")
	trustProxy := fs.Bool("trust-proxy", envBool("WHOAMI_TRUST_PROXY", false),
		"client address from the last X-Forwarded-For entry; only behind a proxy that sets it ($WHOAMI_TRUST_PROXY)")
	maxInFlight := fs.Int("max-in-flight", envInt("WHOAMI_MAX_IN_FLIGHT", 64), "requests served at once, more get 503 ($WHOAMI_MAX_IN_FLIGHT)")
	logLevel := fs.String("log-level", env(EnvLogLevel, "info"), "debug, info, warn, error; per component: info,http=debug ($"+EnvLogLevel+")")
	logFormat := fs.String("log-format", env(EnvLogFormat, "text"), "text or json ($"+EnvLogFormat+")")
	accessLogOn := fs.Bool("access-log", envBool("WHOAMI_ACCESS_LOG", true), "access log on stdout ($WHOAMI_ACCESS_LOG)")
	accessLogFormat := fs.String("access-log-format", env("WHOAMI_ACCESS_LOG_FORMAT", "pretty"),
		"pretty (for people), combined (Apache) or json ($WHOAMI_ACCESS_LOG_FORMAT)")
	colorMode := fs.String("color", env("WHOAMI_COLOR", "auto"), "colours in the pretty access log: auto (terminal only), always, never ($WHOAMI_COLOR)")
	tlsCert := fs.String("tls-cert", env("WHOAMI_TLS_CERT", ""), "PEM certificate (chain): serve HTTPS only, TLS 1.3 ($WHOAMI_TLS_CERT)")
	tlsKey := fs.String("tls-key", env("WHOAMI_TLS_KEY", ""), "PEM private key of --tls-cert ($WHOAMI_TLS_KEY)")
	tlsClientCA := fs.String("tls-client-ca", env("WHOAMI_TLS_CLIENT_CA", ""),
		"PEM CA certificate(s): require a client certificate signed by them (mutual TLS) ($WHOAMI_TLS_CLIENT_CA)")
	healthListen := fs.String("health-listen", env("WHOAMI_HEALTH_LISTEN", "127.0.0.1:8081"),
		"with TLS: plain-HTTP address that serves only /healthz, for --healthcheck ($WHOAMI_HEALTH_LISTEN)")
	healthcheck := fs.Bool("healthcheck", false,
		"check GET /healthz of the running server (--listen, or --health-listen with TLS) and exit 0 or 1 (for HEALTHCHECK)")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %v\n", fs.Args())
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "whoami %s (commit %s, %s)\n", version, commit, date)
		return 0
	}
	useTLS := *tlsCert != "" || *tlsKey != "" || *tlsClientCA != ""
	if *healthcheck {
		if useTLS {
			return checkHealth(*healthListen, stderr)
		}
		return checkHealth(*listen, stderr)
	}

	spec, err := ParseLogSpec(*logLevel)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if err := SetupLogging(stderr, spec, *logFormat); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *maxInFlight < 1 || *maxInFlight > 10000 {
		lg("main").Error("bad --max-in-flight: want 1..10000", "value", *maxInFlight)
		return 2
	}
	if !validAccessLogFormat(*accessLogFormat) {
		lg("main").Error("bad --access-log-format: want pretty, combined or json", "value", *accessLogFormat)
		return 2
	}
	color, ok := useColor(*colorMode, stdout)
	if !ok {
		lg("main").Error("bad --color: want auto, always or never", "value", *colorMode)
		return 2
	}
	if len(*name) > 128 {
		lg("main").Error("bad --name: longer than 128 bytes", "length", len(*name))
		return 2
	}

	var h http.Handler = newHandler(Options{
		Name: *name, ShowIPs: *showIPs, TrustProxy: *trustProxy, MaxInFlight: *maxInFlight,
	})
	if *accessLogOn {
		h = accessLog(h, stdout, AccessLogConfig{Format: *accessLogFormat, Color: color, TrustProxy: *trustProxy})
	}
	srv := &http.Server{
		Addr:              *listen,
		Handler:           h,
		MaxHeaderBytes:    maxHeaderBytes,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		// errors of single connections (bad requests, timeouts of scanners): debug, not the stderr default
		ErrorLog: slog.NewLogLogger(lg("http").Handler(), slog.LevelDebug),
	}

	var health *http.Server
	if useTLS {
		cfg, err := tlsConfig(*tlsCert, *tlsKey, *tlsClientCA)
		if err != nil {
			lg("main").Error("bad TLS settings", "err", err)
			return 2
		}
		srv.TLSConfig = cfg
		health = &http.Server{
			Addr:              *healthListen,
			Handler:           healthOnly(),
			MaxHeaderBytes:    maxHeaderBytes,
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
			ErrorLog:          slog.NewLogLogger(lg("http").Handler(), slog.LevelDebug),
		}
	}

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		lg("main").Error("cannot listen", "addr", *listen, "err", err)
		return 1
	}
	var hln net.Listener
	if health != nil {
		if hln, err = net.Listen("tcp", *healthListen); err != nil {
			_ = ln.Close()
			lg("main").Error("cannot listen", "addr", *healthListen, "err", err)
			return 1
		}
	}
	lg("main").Info("listening", "addr", ln.Addr().String(), "version", version, "commit", commit,
		"name", *name, "show_ips", *showIPs, "trust_proxy", *trustProxy, "max_in_flight", *maxInFlight,
		"log_level", spec.String(), "access_log", *accessLogOn, "access_log_format", *accessLogFormat, "color", color,
		"tls", useTLS, "client_cert_required", *tlsClientCA != "")
	if hln != nil {
		lg("main").Info("health endpoint (plain HTTP, /healthz only)", "addr", hln.Addr().String())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 2)
	go func() {
		if useTLS {
			errc <- srv.ServeTLS(ln, "", "") // certificates from TLSConfig.GetCertificate
		} else {
			errc <- srv.Serve(ln)
		}
	}()
	if hln != nil {
		go func() { errc <- health.Serve(hln) }()
	}

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			lg("main").Error("server failed", "err", err)
			return 1
		}
	case <-ctx.Done():
		lg("main").Info("stopping", "timeout", shutdownTimeout)
		sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if health != nil {
			_ = health.Shutdown(sctx)
		}
		if err := srv.Shutdown(sctx); err != nil {
			lg("main").Warn("shutdown not clean", "err", err)
			return 1
		}
	}
	lg("main").Info("stopped")
	return 0
}

// healthOnly answers GET / HEAD /healthz with "ok" and everything else with 404 (the plain-HTTP health endpoint
// next to a TLS listener: it tells nothing about requests).
func healthOnly() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != healthPath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, "ok\n")
	})
}

// useColor: auto colours only a terminal, and never when $NO_COLOR is set (https://no-color.org).
func useColor(mode string, out io.Writer) (bool, bool) {
	switch mode {
	case "always":
		return true, true
	case "never":
		return false, true
	case "auto":
		if _, set := os.LookupEnv("NO_COLOR"); set {
			return false, true
		}
		f, ok := out.(*os.File)
		if !ok {
			return false, true
		}
		st, err := f.Stat()
		return err == nil && st.Mode()&os.ModeCharDevice != 0, true
	}
	return false, false
}

// checkHealth asks the server on listen for /healthz (on the loopback when listen has no host) and returns 0 if it
// answers 200 within 3 s. The image has no shell or curl; HEALTHCHECK runs the binary with --healthcheck.
func checkHealth(listen string, stderr io.Writer) int {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		fmt.Fprintln(stderr, "bad --listen:", err)
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := c.Get("http://" + net.JoinHostPort(host, port) + healthPath)
	if err != nil {
		fmt.Fprintln(stderr, "unhealthy:", err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(stderr, "unhealthy: status", resp.StatusCode)
		return 1
	}
	return 0
}
