package main

// The HTML page for browsers. Self-contained: inline style and one small script (times in the browser's time zone),
// both allowed by their SHA-256 in the Content-Security-Policy; nothing is loaded from anywhere, no forms, no frames.
// html/template escapes every value, so a header like <script> shows as text.

import (
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"io"
	"strings"
)

const pageCSS = `
:root{--bg:#f5f7fb;--card:#fff;--fg:#1d2433;--muted:#667085;--line:#e4e8f0;--accent:#3b5bdb;--pill:#eef2ff;--warn:#b54708;--warnbg:#fff4e5;
font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color-scheme:light dark}
@media (prefers-color-scheme:dark){:root{--bg:#0f141c;--card:#171e29;--fg:#e6eaf2;--muted:#98a2b3;--line:#263041;--accent:#8ea2ff;--pill:#1f2a44;--warn:#fdb022;--warnbg:#3a2a10}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);line-height:1.45}
main{max-width:980px;margin:0 auto;padding:32px 20px 48px}
header{display:flex;flex-wrap:wrap;align-items:center;gap:12px 16px;margin-bottom:24px}
.logo{width:44px;height:44px;border-radius:12px;background:linear-gradient(135deg,var(--accent),#22b8cf);display:grid;place-items:center;color:#fff;font-weight:700;font-size:20px}
h1{font-size:26px;margin:0;word-break:break-all}
.sub{color:var(--muted);font-size:14px}
.pill{display:inline-block;padding:2px 10px;border-radius:999px;background:var(--pill);color:var(--accent);font-size:12px;font-weight:600}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:16px;margin-bottom:16px}
section{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:18px 20px;box-shadow:0 1px 2px rgba(16,24,40,.04)}
h2{font-size:13px;text-transform:uppercase;letter-spacing:.06em;color:var(--muted);margin:0 0 12px}
dl{display:grid;grid-template-columns:max-content 1fr;gap:6px 16px;margin:0}
dt{color:var(--muted);font-size:14px}
dd{margin:0;font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:14px;word-break:break-all}
table{width:100%;border-collapse:collapse;font-size:14px}
th,td{text-align:left;padding:7px 10px;border-top:1px solid var(--line);vertical-align:top}
th{width:32%;font-weight:600;white-space:nowrap}
td{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;word-break:break-all}
tr:first-child th,tr:first-child td{border-top:0}
.hidden{color:var(--warn);background:var(--warnbg);border-radius:6px;padding:1px 6px;font-family:system-ui,sans-serif;font-size:12px}
footer{margin-top:20px;color:var(--muted);font-size:13px;text-align:center}
code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
`

const pageJS = `for(const t of document.querySelectorAll("time[datetime]")){const d=new Date(t.getAttribute("datetime"));if(!isNaN(d))t.textContent=new Intl.DateTimeFormat(undefined,{year:"numeric",month:"short",day:"numeric",hour:"2-digit",minute:"2-digit",second:"2-digit",timeZoneName:"short"}).format(d)}`

// favicon: a small SVG as a data: URL (allowed by img-src data:)
const favicon = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='8' fill='%233b5bdb'/%3E%3Ctext x='16' y='22' font-size='16' text-anchor='middle' fill='white' font-family='sans-serif' font-weight='700'%3E%3F%3C/text%3E%3C/svg%3E`

const pageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow">
<title>{{if .Name}}{{.Name}} · {{end}}{{.Hostname}} · whoami</title>
<link rel="icon" href="` + favicon + `">
<style>` + pageCSS + `</style>
</head>
<body>
<main>
<header>
  <div class="logo">?</div>
  <div>
    <h1>{{if .Name}}{{.Name}}{{else}}{{.Hostname}}{{end}}</h1>
    <div class="sub">{{if .Name}}{{.Hostname}} · {{end}}{{if .Node}}{{.Node}} · {{end}}whoami <span class="pill">{{.Version}}</span></div>
  </div>
</header>
<div class="grid">
  <section>
    <h2>Server</h2>
    <dl>
      {{if .Name}}<dt>Name</dt><dd>{{.Name}}</dd>{{end}}
      <dt>Hostname</dt><dd>{{.Hostname}}</dd>
      {{if .Node}}<dt>Node</dt><dd>{{.Node}}</dd>{{end}}
      {{range .IPs}}<dt>IP</dt><dd>{{.}}</dd>{{end}}
      <dt>Version</dt><dd>{{.Version}}</dd>
      <dt>Time</dt><dd><time datetime="{{.Time.UTC.Format "2006-01-02T15:04:05Z07:00"}}">{{.Time.UTC.Format "2006-01-02 15:04:05 UTC"}}</time></dd>
    </dl>
  </section>
  <section>
    <h2>Request</h2>
    <dl>
      <dt>Method</dt><dd>{{.Request.Method}}</dd>
      <dt>URI</dt><dd>{{.Request.URI}}</dd>
      <dt>Protocol</dt><dd>{{.Request.Proto}}</dd>
      <dt>Host</dt><dd>{{.Request.Host}}</dd>
      <dt>Client</dt><dd>{{.Request.ClientIP}}</dd>
      <dt>Remote</dt><dd>{{.Request.RemoteAddr}}</dd>
    </dl>
  </section>
</div>
<section>
  <h2>Headers · {{len .Request.Headers}}</h2>
  <table>
    {{range .Request.Headers}}<tr><th>{{.Name}}</th><td>{{if .Redacted}}<span class="hidden">{{.Value}}</span>{{else}}{{.Value}}{{end}}</td></tr>
    {{end}}{{if .Request.HeadersOmitted}}<tr><th>…</th><td>{{.Request.HeadersOmitted}} more not shown</td></tr>{{end}}
  </table>
</section>
<footer>Text: <code>curl &lt;this address&gt;</code> · JSON: <code>?format=json</code> · Credentials and cookies are never shown.</footer>
</main>
<script>` + pageJS + `</script>
</body>
</html>
`

var (
	pageTmpl              = template.Must(template.New("page").Parse(pageHTML))
	contentSecurityPolicy = "default-src 'none'; style-src " + cspHash(pageCSS) + "; script-src " + cspHash(pageJS) +
		"; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
)

func cspHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func renderHTML(w io.Writer, in Info) error {
	var b strings.Builder
	if err := pageTmpl.Execute(&b, in); err != nil {
		return err
	}
	_, err := io.WriteString(w, b.String())
	return err
}
