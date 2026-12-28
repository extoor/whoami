[English](README.md) | **Українська** | [Русский](README.ru.md)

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

Невеликий HTTP-сервіс лише для читання: показує, **хто відповів** (ім'я екземпляра, ім'я хоста, версія, час), і
**що він побачив у запиті** (метод, URI, протокол, хост, адреса клієнта, заголовки). Ставиться за зворотний проксі,
щоб перевірити маршрутизацію, TLS, балансування та заголовки, які додає проксі.

- **Браузер** → охайна HTML-сторінка (світла й темна тема, час у вашому часовому поясі).
- **curl / консоль** → кольорові таблиці (Charm lipgloss; 16 кольорів ANSI, тож вигляд визначає тема вашого терміналу).
- **Скрипти** → звичайний текст, як раніше: `?format=raw` або просто `?raw`.
- **JSON** → `?format=json` або `Accept: application/json`.

Зроблений так, щоб його можна було відкрити назовні: облікові дані та cookie не показуються ніколи, сервер лише
читає, кожна відповідь обмежена за розміром. Стандартна бібліотека та Charm lipgloss для таблиць у консолі, один статичний бінарник на порожньому образі
(`scratch`).

## Запуск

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

Звичайний текст (`curl 'http://127.0.0.1:8080/?raw'`):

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

За Traefik у docker compose:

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
      WHOAMI_TRUST_PROXY: "true"     # адреса клієнта береться з X-Forwarded-For від Traefik
    labels:
      traefik.enable: "true"
      traefik.http.routers.whoami.rule: Host(`whoami.example.org`)
      traefik.http.routers.whoami.entrypoints: websecure
      traefik.http.routers.whoami.tls.certresolver: letsencrypt
      traefik.http.services.whoami.loadbalancer.server.port: "8080"
```

Образ працює під UID 65532, перевірка здоров'я вбудована (`/whoami --healthcheck`), більше нічого не потрібно.

Взаємний TLS між Traefik і whoami (Traefik пред'являє клієнтський сертифікат, whoami відповідає по HTTPS своїм):

```yaml
services:
  whoami:
    # … як вище, плюс:
    environment:
      WHOAMI_TLS_CERT: /certs/whoami.service.pem
      WHOAMI_TLS_KEY: /certs/whoami.service-key.pem
      WHOAMI_TLS_CLIENT_CA: /certs/rootCA.pem     # відповідати лише клієнтам із сертифікатом цього CA
    volumes:
      - ./certs:/certs:ro                        # читається для UID 65532
    labels:
      traefik.http.services.whoami.loadbalancer.server.scheme: https
      traefik.http.services.whoami.loadbalancer.serverstransport: whoami@file   # rootCAs + клієнтський сертифікат
      traefik.http.services.whoami.loadbalancer.healthcheck.path: /healthz
```

З TLS перевірка здоров'я образу звертається до другого слухача звичайного HTTP на `127.0.0.1:8081`, який віддає лише
`/healthz`, тож клієнтський сертифікат їй не потрібен. Оновлений сертифікат підхоплюється без перезапуску.

## Kubernetes (Helm, Argo CD)

Чарт лежить у [deploy/helm/whoami](deploy/helm/whoami): Deployment (2 репліки на різних вузлах, UID 65532, коренева
ФС лише для читання, без capabilities, без токена service account, seccomp `RuntimeDefault`, exec-проби; викатка і drain вузла без 502: `preStop` sleep, `maxUnavailable: 0`,
PodDisruptionBudget), Service,
NetworkPolicy (вхідні: лише поди Traefik на 8080; вихідних немає), а з заданим `domain` — `Certificate` cert-manager
і `IngressRoute` Traefik (або стандартний `Ingress`). Значення за замовчуванням і коментарі:
[values.yaml](deploy/helm/whoami/values.yaml).

```bash
helm upgrade --install whoami deploy/helm/whoami -n whoami --create-namespace \
  --set domain=whoami.example.org --set certificate.issuer.name=letsencrypt
```

З Argo CD ([deploy/argocd](deploy/argocd)):

| Файл | Що |
|---|---|
| [appproject.yaml](deploy/argocd/appproject.yaml) | AppProject `whoami`: лише цей репозиторій, лише namespace `whoami`, лише ті види об'єктів, які рендерить чарт |
| [application.yaml](deploy/argocd/application.yaml) | Application (автосинхронізація з prune і self-heal, namespace з Pod Security `restricted`); реальні значення — у копію в `deploy/local/` (ігнорується git) |
| [image-updater.yaml](deploy/argocd/image-updater.yaml) | Argo CD Image Updater: стежить за digest `latest`, пише `image.tag` через API Argo CD, нічого в git |

```bash
kubectl apply -n argocd -f deploy/argocd/appproject.yaml
kubectl apply -n argocd -f deploy/argocd/application.yaml      # або ваша копія з deploy/local/
kubectl apply -n argocd -f deploy/argocd/image-updater.yaml
```

## Налаштування

Кожен прапорець має змінну оточення; прапорець важливіший.

| Прапорець | Змінна | За замовчуванням | Зміст |
|---|---|---|---|
| `--listen` | `WHOAMI_LISTEN` | `:8080` | адреса, на якій слухати |
| `--name` | `WHOAMI_NAME` | — | мітка екземпляра, показується першою (до 128 байт) |
| `--show-ips` | `WHOAMI_SHOW_IPS` | `false` | показувати адреси мережевих інтерфейсів (внутрішні адреси: за замовчуванням вимкнено) |
| `--trust-proxy` | `WHOAMI_TRUST_PROXY` | `false` | адреса клієнта з останнього запису `X-Forwarded-For`; лише за проксі, який його ставить |
| `--max-in-flight` | `WHOAMI_MAX_IN_FLIGHT` | `64` | запитів одночасно (1–10000), решті `503` |
| `--access-log` | `WHOAMI_ACCESS_LOG` | `true` | access log у stdout |
| `--access-log-format` | `WHOAMI_ACCESS_LOG_FORMAT` | `pretty` | `pretty`, `combined` (Apache) або `json` |
| `--color` | `WHOAMI_COLOR` | `auto` | кольори в `pretty`: `auto` (лише термінал, не з `NO_COLOR`), `always`, `never` |
| `--log-level` | `WHOAMI_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`; за компонентами: `info,http=debug` (компоненти `main`, `http`) |
| `--log-format` | `WHOAMI_LOG_FORMAT` | `text` | службовий лог у stderr: `text` (key=value) або `json` |
| `--tls-cert` | `WHOAMI_TLS_CERT` | — | сертифікат PEM (ланцюжок): лише HTTPS, TLS 1.3; перечитується, коли файл змінюється |
| `--tls-key` | `WHOAMI_TLS_KEY` | — | закритий ключ PEM до `--tls-cert` |
| `--tls-client-ca` | `WHOAMI_TLS_CLIENT_CA` | — | сертифікат(и) CA у PEM: вимагати клієнтський сертифікат, підписаний ним (взаємний TLS) |
| `--health-listen` | `WHOAMI_HEALTH_LISTEN` | `127.0.0.1:8081` | з TLS: адреса звичайного HTTP, що віддає лише `/healthz` (для `--healthcheck`) |
| `--healthcheck` | — | — | перевірити `GET /healthz` запущеного сервера (`--listen`, з TLS `--health-listen`) й вийти з 0 / 1 |
| `--version` | — | — | вивести версію й вийти |

## Адреси

| Шлях | Відповідь |
|---|---|
| будь-який шлях, `GET` / `HEAD` | сторінка: HTML для браузерів, таблиці для консолі, JSON на запит |
| `?format=html\|text\|raw\|json` | примусово вибрати формат (інше значення: `400`); `text` = таблиці для консолі, `raw` = звичайний текст |
| `?raw` | коротко для `?format=raw` |
| `/healthz` | `ok` (не потрапляє в access log) |

## Логи

Access log (stdout), `pretty`:

```text
2026-12-12 08:43:16 EET  200 GET     /                     261 B     97µs  192.0.2.10       curl/8.7.1
2026-12-12 08:43:16 EET  405 POST    /                      23 B     27µs  192.0.2.10       curl/8.7.1
```

`combined` — формат Apache Combined, `json` — один об'єкт на рядок. Службовий лог (stderr) на `log/slog`:
налаштування під час старту, зупинка, відхилені запити на рівнях `debug` / `warn`. Усе, що надходить від клієнта,
екранується, тож запит не може зламати чи підробити рядок логу.

## Безпека

Що клієнт може і чого не може:

- **Лише читання.** `GET` і `HEAD`; будь-який інший метод — `405`. Запит із тілом отримує `413`, з'єднання
  закривається без читання тіла. Файли не віддаються: будь-який шлях просто показує запит.
- **Жодних секретів на екрані.** Для `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key` і
  будь-якого заголовка, в імені якого є `auth`, `token`, `secret`, `passw`, `apikey`, `session`, `cookie` або
  `signature`, показується лише довжина.
- **Обмежена робота.** Заголовки до 16 КіБ (Go додає 4 КіБ запасу; більше — `431`), URI до 2048 байт (`414`),
  показується не більше 100 заголовків і 1 КіБ на значення (у таблицях консолі 256 байт, одночасно малюється не більше 4 таблиць), одночасно `--max-in-flight` запитів (`503`). Тайм-аути:
  5 с на заголовки запиту (повільні клієнти), 10 с читання / запис, 60 с простою keep-alive.
- **Без впровадження.** HTML-сторінка екранує кожне значення (`html/template`); у таблицях і тексті керівні символи терміналу,
  двонаправлені перевизначення й неправильний UTF-8 стають видимими escape-послідовностями; логи екранують лапки й
  керівні символи.
- **Захист у браузері.** `Content-Security-Policy` з `default-src 'none'` і хешами єдиних inline-стилю та скрипту,
  `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, `X-Robots-Tag: noindex`, без CORS.
- **TLS.** З `--tls-cert` лише HTTPS і лише TLS 1.3; з `--tls-client-ca` клієнт без сертифіката цього CA не
  отримує відповіді взагалі (рукостискання не проходить). Слухач звичайного HTTP для перевірки здоров'я — на loopback
  і відповідає лише на `/healthz`.
- **Менше витоків.** Адреси інтерфейсів лише з `--show-ips`; `X-Forwarded-For` не враховується без `--trust-proxy`.
- **Образ.** `FROM scratch`: один статичний бінарник, без shell і пакетів ОС; UID 65532; працює з коренем лише для
  читання й без capabilities. Кожна збірка образу перевіряється trivy й падає на будь-якій знахідці HIGH або
  CRITICAL до публікації, а опублікований образ сканується заново щодня (`scan.yml`, результати у вкладці Security);
  образи мають SBOM і підписану provenance.
- **Ланцюг постачання.** Жодної залежності Go-модулів; GitHub Actions закріплені за SHA коміту, базові образи за
  дайджестом, оновлює Dependabot; CI запускає `go vet`, staticcheck, тести з race detector, фазинг, govulncheck,
  CodeQL і gitleaks по всій історії.

Перевірити образ або архів релізу:

```sh
gh attestation verify oci://ghcr.io/extoor/whoami:0.6.0 -R extoor/whoami
gh attestation verify whoami_0.6.0_linux_amd64.tar.gz -R extoor/whoami
```

Знайшли вразливість? Повідомте приватно: *Security → Report a vulnerability*.

## Збірка

Go 1.27 або новіший, більше нічого.

```sh
make build        # bin/whoami
make check        # gofmt, vet, staticcheck, тести (-race), govulncheck
make fuzz         # 30 с фазингу екранування тексту
```

Образи збирає лише GitHub Actions (`.github/workflows/images.yml`), для linux/amd64, linux/arm64 і linux/arm/v7. Теги:
`0.6.0`, `0.6`, `sha-…`, `latest` (main), `weekly-YYYYMMDD` (щотижнева перезбірка).

## Версії

`VERSION` і [CHANGELOG.md](CHANGELOG.md): кожна зміна піднімає версію; тег `vX.Y.Z` збирає бінарники релізу
(GoReleaser, Linux і macOS, amd64 і arm64, Linux також armv7) та образи з версією.

## Ліцензія

[MIT](LICENSE)
