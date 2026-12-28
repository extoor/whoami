**English** | [Українська](README.uk.md) | [Русский](README.ru.md)

# whoami

<p align="center">
  <a href="https://github.com/extoor/whoami/actions/workflows/ci.yml?query=branch%3Amain"><img src="https://github.com/extoor/whoami/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/extoor/whoami/actions/workflows/checks.yml?query=branch%3Amain"><img src="https://github.com/extoor/whoami/actions/workflows/checks.yml/badge.svg?branch=main" alt="Checks (gitleaks)"></a>
  <a href="https://github.com/extoor/whoami/actions/workflows/images.yml?query=branch%3Amain"><img src="https://github.com/extoor/whoami/actions/workflows/images.yml/badge.svg?branch=main" alt="Docker images"></a>
  <a href="https://github.com/extoor/whoami/actions/workflows/scan.yml"><img src="https://github.com/extoor/whoami/actions/workflows/scan.yml/badge.svg" alt="Image scan (trivy)"></a>
  <a href="https://github.com/extoor/whoami/actions/workflows/codeql.yml?query=branch%3Amain"><img src="https://github.com/extoor/whoami/actions/workflows/codeql.yml/badge.svg?branch=main" alt="CodeQL"></a>
  <br>
  <a href="https://github.com/extoor/whoami/releases/latest"><img src="https://img.shields.io/github/v/release/extoor/whoami?sort=semver" alt="Release"></a>
  <a href="https://github.com/extoor/whoami/pkgs/container/whoami"><img src="https://img.shields.io/badge/ghcr.io-extoor%2Fwhoami-2496ed?logo=docker&logoColor=white" alt="ghcr.io/extoor/whoami"></a>
  <img src="https://img.shields.io/badge/image-scratch%20%C2%B7%20amd64%20%C2%B7%20arm64%20%C2%B7%20armv7-2496ed?logo=docker&logoColor=white" alt="scratch, amd64, arm64, armv7">
  <img src="https://img.shields.io/badge/dependencies-0-brightgreen" alt="Dependencies: 0">
  <img src="https://img.shields.io/github/go-mod/go-version/extoor/whoami?logo=go" alt="Go">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

A small, read-only HTTP service that shows **who answered** (instance name, host name, version, time) and **what it
saw of the request** (method, URI, protocol, host, client address, headers). Put it behind a reverse proxy to test
routing, TLS, load balancing and the headers the proxy adds.

- **Browser** → a clean HTML page (light and dark theme, times in your time zone).
- **curl / console** → colour tables (Charm lipgloss; the 16 ANSI colours, so your terminal theme decides).
- **Scripts** → plain text as before: `?format=raw` or just `?raw`.
- **JSON** → `?format=json` or `Accept: application/json`.

Built to be safe to expose: credentials and cookies are never shown, the server only reads, and every response is
bounded. Standard library plus Charm lipgloss for the console tables, one static binary on an empty (`scratch`) image.

## Run

```sh
docker run -d --name whoami \
  --read-only --cap-drop ALL --security-opt no-new-privileges \
  --memory 32m --pids-limit 32 \
  -p 127.0.0.1:8080:8080 \
  ghcr.io/extoor/whoami:0.6.0

curl http://127.0.0.1:8080/
```

```text
Server
╭──────────┬─────────────────────────╮
│ Name     │ edge-1                  │
│ Hostname │ 3f2a9c1d7b4e            │
│ Version  │ 0.6.0                   │
│ Time     │ 2026-12-12 08:48:57 UTC │
╰──────────┴─────────────────────────╯

Request
╭────────────┬─────────────────────────╮
│ Request    │ GET /hello?x=1 HTTP/1.1 │
│ Host       │ whoami.example.org      │
│ Client     │ 192.0.2.10              │
│ RemoteAddr │ 172.20.0.3:53459        │
╰────────────┴─────────────────────────╯

Headers (4)
╭─────────────────┬───────────────────╮
│ Name            │ Value             │
├─────────────────┼───────────────────┤
│ Accept          │ */*               │
│ Authorization   │ [hidden, 8 bytes] │
│ User-Agent      │ curl/8.7.1        │
│ X-Forwarded-For │ 192.0.2.10        │
╰─────────────────┴───────────────────╯
Full values, plain text: ?format=raw · JSON: ?format=json · credentials and cookies are never shown
```

Plain text (`curl 'http://127.0.0.1:8080/?raw'`):

```text
Name:        edge-1
Hostname:    3f2a9c1d7b4e
Version:     0.6.0
Time:        2026-12-12 08:48:57 UTC

Request:     GET /hello?x=1 HTTP/1.1
Host:        whoami.example.org
Client:      192.0.2.10
RemoteAddr:  172.20.0.3:53459

Headers:
  Accept: */*
  Authorization: [hidden, 8 bytes]
  User-Agent: curl/8.7.1
  X-Forwarded-For: 192.0.2.10
```

Behind Traefik with docker compose:

```yaml
services:
  whoami:
    image: ghcr.io/extoor/whoami:0.6.0
    read_only: true
    cap_drop: [ALL]
    security_opt: [no-new-privileges:true]
    mem_limit: 32m
    pids_limit: 32
    environment:
      WHOAMI_NAME: edge-1
      WHOAMI_TRUST_PROXY: "true"     # the client address comes from Traefik's X-Forwarded-For
    labels:
      traefik.enable: "true"
      traefik.http.routers.whoami.rule: Host(`whoami.example.org`)
      traefik.http.routers.whoami.entrypoints: websecure
      traefik.http.routers.whoami.tls.certresolver: letsencrypt
      traefik.http.services.whoami.loadbalancer.server.port: "8080"
```

The image runs as UID 65532 and has a built-in health check (`/whoami --healthcheck`), so nothing else is needed.

Mutual TLS between Traefik and whoami (Traefik presents a client certificate, whoami serves HTTPS with its own):

```yaml
services:
  whoami:
    # … as above, plus:
    environment:
      WHOAMI_TLS_CERT: /certs/whoami.service.pem
      WHOAMI_TLS_KEY: /certs/whoami.service-key.pem
      WHOAMI_TLS_CLIENT_CA: /certs/rootCA.pem     # only clients with a certificate of this CA get an answer
    volumes:
      - ./certs:/certs:ro                        # readable by UID 65532
    labels:
      traefik.http.services.whoami.loadbalancer.server.scheme: https
      traefik.http.services.whoami.loadbalancer.serverstransport: whoami@file   # rootCAs + client certificate
      traefik.http.services.whoami.loadbalancer.healthcheck.path: /healthz
```

With TLS the health check of the image asks a second, plain-HTTP listener on `127.0.0.1:8081` that serves only
`/healthz`, so it needs no client certificate. A renewed certificate is picked up without a restart.

## Kubernetes (Helm, Argo CD)

The chart is in [deploy/helm/whoami](deploy/helm/whoami): Deployment (2 replicas spread over nodes, UID 65532,
read-only root FS, no capabilities, no service account token, seccomp `RuntimeDefault`, exec probes; rollouts and node drains without 502: `preStop` sleep, `maxUnavailable: 0`,
PodDisruptionBudget), Service,
NetworkPolicy (in: only the Traefik pods to 8080; out: nothing), and with `domain` set a cert-manager `Certificate`
and Traefik `IngressRoute`s (or a standard `Ingress`). Defaults and comments: [values.yaml](deploy/helm/whoami/values.yaml).

```bash
helm upgrade --install whoami deploy/helm/whoami -n whoami --create-namespace \
  --set domain=whoami.example.org --set certificate.issuer.name=letsencrypt
```

With Argo CD ([deploy/argocd](deploy/argocd)):

| File | What |
|---|---|
| [appproject.yaml](deploy/argocd/appproject.yaml) | AppProject `whoami`: only this repository, only the namespace `whoami`, only the kinds the chart renders |
| [application.yaml](deploy/argocd/application.yaml) | the Application (auto sync with prune and self-heal, namespace with Pod Security `restricted`); put the real values into a copy in `deploy/local/` (git-ignored) |
| [image-updater.yaml](deploy/argocd/image-updater.yaml) | Argo CD Image Updater: follows the digest of `latest`, writes `image.tag` through the Argo CD API, nothing to git |

```bash
kubectl apply -n argocd -f deploy/argocd/appproject.yaml
kubectl apply -n argocd -f deploy/argocd/application.yaml      # or your copy from deploy/local/
kubectl apply -n argocd -f deploy/argocd/image-updater.yaml
```

## Settings

Every flag has an environment variable; the flag wins.

| Flag | Variable | Default | Meaning |
|---|---|---|---|
| `--listen` | `WHOAMI_LISTEN` | `:8080` | address to listen on |
| `--name` | `WHOAMI_NAME` | — | label of this instance, shown first (up to 128 bytes) |
| `--show-ips` | `WHOAMI_SHOW_IPS` | `false` | show the addresses of the network interfaces (internal addresses: off by default) |
| `--trust-proxy` | `WHOAMI_TRUST_PROXY` | `false` | client address from the last `X-Forwarded-For` entry; only behind a proxy that sets it |
| `--max-in-flight` | `WHOAMI_MAX_IN_FLIGHT` | `64` | requests served at once (1–10000), more get `503` |
| `--access-log` | `WHOAMI_ACCESS_LOG` | `true` | access log on stdout |
| `--access-log-format` | `WHOAMI_ACCESS_LOG_FORMAT` | `pretty` | `pretty`, `combined` (Apache) or `json` |
| `--color` | `WHOAMI_COLOR` | `auto` | colours of the pretty access log: `auto` (terminal only, not with `NO_COLOR`), `always`, `never` |
| `--log-level` | `WHOAMI_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`; per component: `info,http=debug` (components `main`, `http`) |
| `--log-format` | `WHOAMI_LOG_FORMAT` | `text` | service log on stderr: `text` (key=value) or `json` |
| `--tls-cert` | `WHOAMI_TLS_CERT` | — | PEM certificate (chain): serve HTTPS only, TLS 1.3; reloaded when the file changes |
| `--tls-key` | `WHOAMI_TLS_KEY` | — | PEM private key of `--tls-cert` |
| `--tls-client-ca` | `WHOAMI_TLS_CLIENT_CA` | — | PEM CA certificate(s): require a client certificate signed by them (mutual TLS) |
| `--health-listen` | `WHOAMI_HEALTH_LISTEN` | `127.0.0.1:8081` | with TLS: plain-HTTP address that serves only `/healthz` (for `--healthcheck`) |
| `--healthcheck` | — | — | check `GET /healthz` of the running server (`--listen`, or `--health-listen` with TLS) and exit 0 / 1 |
| `--version` | — | — | print the version and exit |

## Endpoints

| Path | Answer |
|---|---|
| any path, `GET` / `HEAD` | the page: HTML for browsers, tables for consoles, JSON on request |
| `?format=html\|text\|raw\|json` | force a format (anything else: `400`); `text` = the console tables, `raw` = plain text |
| `?raw` | short for `?format=raw` |
| `/healthz` | `ok` (not in the access log) |

## Logs

The access log (stdout), `pretty`:

```text
2026-12-12 08:43:16 EET  200 GET     /                     261 B     97µs  192.0.2.10       curl/8.7.1
2026-12-12 08:43:16 EET  405 POST    /                      23 B     27µs  192.0.2.10       curl/8.7.1
```

`combined` gives the Apache Combined Log Format, `json` one object per line. The service log (stderr) uses
`log/slog`: start settings, shutdown, refused requests at `debug` / `warn`. Every value that comes from the client is
escaped, so a request cannot break or fake a log line.

## Security

What a client can and cannot do:

- **Read only.** `GET` and `HEAD`; every other method gets `405`. A request with a body gets `413` and the connection
  is closed without reading the body. No files are served: any path just shows the request.
- **No secrets on screen.** `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key` and every
  header whose name contains `auth`, `token`, `secret`, `passw`, `apikey`, `session`, `cookie` or `signature` show
  only their length.
- **Bounded work.** Headers up to 16 KiB (Go adds a 4 KiB margin; `431` above that), URI up to 2048 bytes (`414`), at most 100 headers and 1 KiB
  per value shown (256 bytes in the console tables, at most 4 tables drawn at once), `--max-in-flight` requests at once (`503`). Timeouts: 5 s for the request headers (slow clients),
  10 s read / write, 60 s idle keep-alive.
- **No injection.** The HTML page escapes every value (`html/template`); the console and plain-text output turn terminal control
  characters, bidirectional overrides and invalid UTF-8 into visible escapes; the logs escape quotes and controls.
- **Browser hardening.** `Content-Security-Policy` with `default-src 'none'` and hashes for the one inline style and
  script, `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, `X-Robots-Tag: noindex`, no CORS.
- **TLS.** With `--tls-cert` HTTPS only, TLS 1.3 only; with `--tls-client-ca` a client without a certificate of that
  CA gets no answer at all (the handshake fails). The plain health listener is on the loopback and answers `/healthz`
  only.
- **Less to leak.** Interface addresses only with `--show-ips`; `X-Forwarded-For` is ignored unless `--trust-proxy`.
- **Image.** `FROM scratch`: one static binary, no shell, no OS packages; UID 65532; works with a read-only root and no
  capabilities. Every image build is scanned with trivy and fails on any HIGH or CRITICAL finding before it is
  pushed, and the published image is rescanned daily (`scan.yml`, results in the Security tab); images carry an SBOM and a signed build provenance.
- **Supply chain.** No Go module dependencies; GitHub Actions pinned by commit SHA, base images by digest, updated by
  Dependabot; CI runs `go vet`, staticcheck, tests with the race detector, fuzzing, govulncheck, CodeQL and gitleaks
  over the whole history.

Verify an image or a release archive:

```sh
gh attestation verify oci://ghcr.io/extoor/whoami:0.6.0 -R extoor/whoami
gh attestation verify whoami_0.6.0_linux_amd64.tar.gz -R extoor/whoami
```

Found a vulnerability? Please open a private advisory: *Security → Report a vulnerability*.

## Build

Go 1.27 or newer; nothing else.

```sh
make build        # bin/whoami
make check        # gofmt, vet, staticcheck, tests (-race), govulncheck
make fuzz         # 30 s of fuzzing of the text escaping
```

Images are built only by GitHub Actions (`.github/workflows/images.yml`), for linux/amd64, linux/arm64 and linux/arm/v7. Tags:
`0.6.0`, `0.6`, `sha-…`, `latest` (main), `weekly-YYYYMMDD` (weekly rebuild).

## Versions

`VERSION` and [CHANGELOG.md](CHANGELOG.md): every change raises the version; a tag `vX.Y.Z` builds the release
binaries (GoReleaser, Linux and macOS, amd64 and arm64, Linux also armv7) and the versioned images.

## License

[MIT](LICENSE)
