# Changelog

All notable changes; versions follow [semver](https://semver.org). Every change raises `VERSION` and adds an entry.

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
