# Changelog

All notable changes; versions follow [semver](https://semver.org). Every change raises `VERSION` and adds an entry.

## 0.6.0 (2026-12-28)

- Console output (curl, `?format=text`) drawn as colour tables with Charm lipgloss: Server, Request, Headers; the 16
  ANSI colours, so the client's terminal theme decides how they look. Long values wrap at 120 columns.
- The previous plain text stays as `?format=raw` (or just `?raw`) for scripts and logs; HTML and JSON unchanged.
- Bounded: a header value is cut to 256 bytes in the tables (raw and JSON keep 1 KiB), at most 4 tables are drawn
  at once (others wait, or give up when the client leaves). Largest page: 11.6 ms and 3.9 MB per table (full values
  would be 38 ms and 11 MB); an ordinary curl request 0.26 ms.
- Chart 0.6.0: appVersion 0.6.0 (no chart changes).
- First module dependency (lipgloss): the image build downloads modules checked against `go.sum`; CI allows exactly
  this one direct module and checks `go mod verify` and `go mod tidy -diff`.

## 0.5.0 (2026-12-14)

- Container image also for linux/arm/v7 (32-bit ARM hosts such as Turris Omnia): `GOARM` comes from the build
  platform's variant; the daily trivy scan covers it too. Release archives also for linux armv7
  (`whoami_<version>_linux_armv7.tar.gz`).
- Chart 0.5.0: appVersion 0.5.0 (no chart changes).

## 0.4.0 (2026-12-12)

- TLS: `--tls-cert` / `--tls-key` (`WHOAMI_TLS_CERT`, `WHOAMI_TLS_KEY`) serve HTTPS only, TLS 1.3 only; a renewed
  certificate is loaded again when its file changes (checked at most every 10 s), a broken renewal keeps the old one.
- Mutual TLS: `--tls-client-ca` (`WHOAMI_TLS_CLIENT_CA`) requires a client certificate signed by that CA, e.g. the one
  Traefik presents through a serversTransport. A client without it gets no answer (the handshake fails).
- With TLS, `/healthz` is also served over plain HTTP on `--health-listen` (`WHOAMI_HEALTH_LISTEN`, default
  `127.0.0.1:8081`, nothing else there), and `--healthcheck` asks that address, so the image's health check needs no
  client certificate. Without TLS nothing changes.
- Chart 0.4.0: appVersion 0.4.0 (no chart changes; in Kubernetes TLS ends at the ingress).

## 0.3.1 (2026-12-12)

- Chart: no 502 during a rollout or a node drain. A stopping pod keeps serving for `preStopSleepSeconds` (5 s,
  the kubelet's sleep action, Kubernetes 1.30+) while the ingress controller drops its endpoint; rolling updates with
  `maxUnavailable: 0`; a PodDisruptionBudget (`maxUnavailable: 1`). The Argo CD AppProject example allows
  PodDisruptionBudget. The program itself is unchanged.

## 0.3.0 (2026-12-12)

- Removed `--node` / `WHOAMI_NODE` (added in 0.2.0) and the chart's `settings.nodeFromDownwardAPI`: a public page
  should not tell which node or host it runs on. The page shows the pod / container name only; the "Server" block
  is now called "Instance". An old `WHOAMI_NODE` in the environment is ignored.

## 0.2.0 (2026-12-12)

- Fix: the HTML page showed the time in UTC instead of the browser's time zone. The script passed `dateStyle` /
  `timeStyle` together with `timeZoneName`, which `Intl.DateTimeFormat` rejects; it now lists the fields one by one.
  A test runs the page script under Node.js (skipped where `node` is missing).
- New `--node` / `WHOAMI_NODE`: the node or host the instance runs on, shown as Node (page, text, JSON `node`).
  In Kubernetes set it from `spec.nodeName`; the title then stays the pod name.
- Helm chart `deploy/helm/whoami` (Deployment, Service, NetworkPolicy, cert-manager Certificate, Traefik
  IngressRoutes or an Ingress; Pod Security `restricted`) and Argo CD examples in `deploy/argocd`: an AppProject that
  allows only this repository, the namespace `whoami` and the chart's kinds, the Application, and an Image Updater
  rule that follows the digest of `latest`. CI: `chart.yml` (helm lint, kubeconform); `checks.yml` also compares the
  chart's appVersion with `VERSION`.

## 0.1.0 (2026-12-12)

- First version: a read-only HTTP service that shows who answered (name, host name, version, time) and what it saw
  of the request (method, URI, protocol, host, client, headers).
- Three formats: an HTML page for browsers (light and dark theme, times in the browser's time zone), plain text for
  curl and other consoles, JSON (`?format=json` or `Accept: application/json`).
- Credentials and session data (`Authorization`, `Cookie`, tokens, keys, …) are never shown, only their length.
- Hardening: GET and HEAD only, no request body, limits on header size, URI length, shown headers and requests in
  flight, timeouts against slow clients, strict Content-Security-Policy with hashes and the usual security headers,
  terminal control characters escaped in the text output, interface addresses hidden unless `--show-ips`.
- Access log on stdout: `pretty` (default, aligned, time in the local zone, coloured on a terminal), `combined`
  (Apache) or `json`; service log with `log/slog`, level per component.
- Standard library only; container image `FROM scratch`, UID 65532, built for linux/amd64 and linux/arm64, scanned
  with trivy before it is pushed; the published image is rescanned daily (results in the Security tab).
