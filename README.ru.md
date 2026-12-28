[English](README.md) | [Українська](README.uk.md) | **Русский**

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

Небольшой HTTP-сервис только для чтения: показывает, **кто ответил** (имя экземпляра, имя хоста, версия, время), и
**что он увидел в запросе** (метод, URI, протокол, хост, адрес клиента, заголовки). Ставится за обратный прокси,
чтобы проверить маршрутизацию, TLS, балансировку и заголовки, которые добавляет прокси.

- **Браузер** → аккуратная HTML-страница (светлая и тёмная тема, время в вашем часовом поясе).
- **curl / консоль** → цветные таблицы (Charm lipgloss; 16 цветов ANSI, так что вид определяет тема вашего терминала).
- **Скрипты** → обычный текст, как раньше: `?format=raw` или просто `?raw`.
- **JSON** → `?format=json` или `Accept: application/json`.

Сделан так, чтобы его можно было открыть наружу: учётные данные и cookie не показываются никогда, сервер только
читает, каждый ответ ограничен по размеру. Стандартная библиотека и Charm lipgloss для таблиц в консоли, один статический бинарник на пустом образе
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

Обычный текст (`curl 'http://127.0.0.1:8080/?raw'`):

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

За Traefik в docker compose:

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
      WHOAMI_TRUST_PROXY: "true"     # адрес клиента берётся из X-Forwarded-For от Traefik
    labels:
      traefik.enable: "true"
      traefik.http.routers.whoami.rule: Host(`whoami.example.org`)
      traefik.http.routers.whoami.entrypoints: websecure
      traefik.http.routers.whoami.tls.certresolver: letsencrypt
      traefik.http.services.whoami.loadbalancer.server.port: "8080"
```

Образ работает под UID 65532, проверка здоровья встроена (`/whoami --healthcheck`), больше ничего не нужно.

Взаимный TLS между Traefik и whoami (Traefik предъявляет клиентский сертификат, whoami отвечает по HTTPS своим):

```yaml
services:
  whoami:
    # … как выше, плюс:
    environment:
      WHOAMI_TLS_CERT: /certs/whoami.service.pem
      WHOAMI_TLS_KEY: /certs/whoami.service-key.pem
      WHOAMI_TLS_CLIENT_CA: /certs/rootCA.pem     # отвечать только клиентам с сертификатом этого CA
    volumes:
      - ./certs:/certs:ro                        # читаемо для UID 65532
    labels:
      traefik.http.services.whoami.loadbalancer.server.scheme: https
      traefik.http.services.whoami.loadbalancer.serverstransport: whoami@file   # rootCAs + клиентский сертификат
      traefik.http.services.whoami.loadbalancer.healthcheck.path: /healthz
```

При TLS проверка здоровья образа обращается ко второму слушателю обычного HTTP на `127.0.0.1:8081`, который отдаёт
только `/healthz`, поэтому клиентский сертификат ей не нужен. Обновлённый сертификат подхватывается без перезапуска.

## Kubernetes (Helm, Argo CD)

Чарт лежит в [deploy/helm/whoami](deploy/helm/whoami): Deployment (2 реплики на разных узлах, UID 65532, корневая ФС
только для чтения, без capabilities, без токена service account, seccomp `RuntimeDefault`, exec-пробы; выкатка и drain узла без 502: `preStop` sleep, `maxUnavailable: 0`,
PodDisruptionBudget), Service,
NetworkPolicy (входящие: только поды Traefik на 8080; исходящих нет), а с заданным `domain` — `Certificate`
cert-manager и `IngressRoute` Traefik (или стандартный `Ingress`). Значения по умолчанию и комментарии:
[values.yaml](deploy/helm/whoami/values.yaml).

```bash
helm upgrade --install whoami deploy/helm/whoami -n whoami --create-namespace \
  --set domain=whoami.example.org --set certificate.issuer.name=letsencrypt
```

С Argo CD ([deploy/argocd](deploy/argocd)):

| Файл | Что |
|---|---|
| [appproject.yaml](deploy/argocd/appproject.yaml) | AppProject `whoami`: только этот репозиторий, только namespace `whoami`, только те виды объектов, которые рендерит чарт |
| [application.yaml](deploy/argocd/application.yaml) | Application (автосинхронизация с prune и self-heal, namespace с Pod Security `restricted`); реальные значения — в копию в `deploy/local/` (игнорируется git) |
| [image-updater.yaml](deploy/argocd/image-updater.yaml) | Argo CD Image Updater: следит за digest `latest`, пишет `image.tag` через API Argo CD, ничего в git |

```bash
kubectl apply -n argocd -f deploy/argocd/appproject.yaml
kubectl apply -n argocd -f deploy/argocd/application.yaml      # или ваша копия из deploy/local/
kubectl apply -n argocd -f deploy/argocd/image-updater.yaml
```

## Настройки

У каждого флага есть переменная окружения; флаг важнее.

| Флаг | Переменная | По умолчанию | Смысл |
|---|---|---|---|
| `--listen` | `WHOAMI_LISTEN` | `:8080` | адрес, на котором слушать |
| `--name` | `WHOAMI_NAME` | — | метка экземпляра, показывается первой (до 128 байт) |
| `--show-ips` | `WHOAMI_SHOW_IPS` | `false` | показывать адреса сетевых интерфейсов (внутренние адреса: по умолчанию выключено) |
| `--trust-proxy` | `WHOAMI_TRUST_PROXY` | `false` | адрес клиента из последней записи `X-Forwarded-For`; только за прокси, который её ставит |
| `--max-in-flight` | `WHOAMI_MAX_IN_FLIGHT` | `64` | запросов одновременно (1–10000), остальным `503` |
| `--access-log` | `WHOAMI_ACCESS_LOG` | `true` | access log в stdout |
| `--access-log-format` | `WHOAMI_ACCESS_LOG_FORMAT` | `pretty` | `pretty`, `combined` (Apache) или `json` |
| `--color` | `WHOAMI_COLOR` | `auto` | цвета в `pretty`: `auto` (только терминал, не при `NO_COLOR`), `always`, `never` |
| `--log-level` | `WHOAMI_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`; по компонентам: `info,http=debug` (компоненты `main`, `http`) |
| `--log-format` | `WHOAMI_LOG_FORMAT` | `text` | служебный лог в stderr: `text` (key=value) или `json` |
| `--tls-cert` | `WHOAMI_TLS_CERT` | — | сертификат PEM (цепочка): только HTTPS, TLS 1.3; перечитывается при изменении файла |
| `--tls-key` | `WHOAMI_TLS_KEY` | — | закрытый ключ PEM к `--tls-cert` |
| `--tls-client-ca` | `WHOAMI_TLS_CLIENT_CA` | — | сертификат(ы) CA в PEM: требовать клиентский сертификат, подписанный им (взаимный TLS) |
| `--health-listen` | `WHOAMI_HEALTH_LISTEN` | `127.0.0.1:8081` | при TLS: адрес обычного HTTP, отдающий только `/healthz` (для `--healthcheck`) |
| `--healthcheck` | — | — | проверить `GET /healthz` работающего сервера (`--listen`, при TLS `--health-listen`) и выйти с 0 / 1 |
| `--version` | — | — | вывести версию и выйти |

## Адреса

| Путь | Ответ |
|---|---|
| любой путь, `GET` / `HEAD` | страница: HTML для браузеров, таблицы для консоли, JSON по запросу |
| `?format=html\|text\|raw\|json` | выбрать формат принудительно (другое значение: `400`); `text` = таблицы для консоли, `raw` = обычный текст |
| `?raw` | коротко для `?format=raw` |
| `/healthz` | `ok` (не попадает в access log) |

## Логи

Access log (stdout), `pretty`:

```text
2026-12-12 08:43:16 EET  200 GET     /                     261 B     97µs  192.0.2.10       curl/8.7.1
2026-12-12 08:43:16 EET  405 POST    /                      23 B     27µs  192.0.2.10       curl/8.7.1
```

`combined` — формат Apache Combined, `json` — один объект на строку. Служебный лог (stderr) на `log/slog`:
настройки при старте, остановка, отклонённые запросы на уровнях `debug` / `warn`. Всё, что приходит от клиента,
экранируется, поэтому запрос не может сломать или подделать строку лога.

## Безопасность

Что клиент может и чего не может:

- **Только чтение.** `GET` и `HEAD`; любой другой метод — `405`. Запрос с телом получает `413`, соединение
  закрывается без чтения тела. Файлы не отдаются: любой путь просто показывает запрос.
- **Никаких секретов на экране.** У `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key` и у
  любого заголовка, в имени которого есть `auth`, `token`, `secret`, `passw`, `apikey`, `session`, `cookie` или
  `signature`, показывается только длина.
- **Ограниченная работа.** Заголовки до 16 КиБ (Go добавляет 4 КиБ запаса; больше — `431`), URI до 2048 байт
  (`414`), показывается не больше 100 заголовков и 1 КиБ на значение (в таблицах консоли 256 байт, одновременно рисуется не больше 4 таблиц), одновременно `--max-in-flight` запросов
  (`503`). Таймауты: 5 с на заголовки запроса (медленные клиенты), 10 с чтение / запись, 60 с простой keep-alive.
- **Без внедрения.** HTML-страница экранирует каждое значение (`html/template`); в таблицах и тексте управляющие символы
  терминала, двунаправленные переопределения и неверный UTF-8 становятся видимыми escape-последовательностями; логи
  экранируют кавычки и управляющие символы.
- **Защита в браузере.** `Content-Security-Policy` с `default-src 'none'` и хешами единственных inline-стиля и
  скрипта, `frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`, `Cache-Control: no-store`, `X-Robots-Tag: noindex`, без CORS.
- **TLS.** С `--tls-cert` только HTTPS и только TLS 1.3; с `--tls-client-ca` клиент без сертификата этого CA не
  получает ответа вовсе (рукопожатие не проходит). Слушатель обычного HTTP для проверки здоровья — на loopback и
  отвечает только на `/healthz`.
- **Меньше утечек.** Адреса интерфейсов только с `--show-ips`; `X-Forwarded-For` не учитывается без `--trust-proxy`.
- **Образ.** `FROM scratch`: один статический бинарник, без shell и пакетов ОС; UID 65532; работает с корнем только
  для чтения и без capabilities. Каждая сборка образа проверяется trivy и падает на любой находке HIGH или CRITICAL
  до публикации, а опубликованный образ сканируется заново каждый день (`scan.yml`, результаты во вкладке
  Security); у образов есть SBOM и подписанная provenance.
- **Цепочка поставок.** Ни одной зависимости Go-модулей; GitHub Actions закреплены по SHA коммита, базовые образы по
  дайджесту, обновляет Dependabot; CI запускает `go vet`, staticcheck, тесты с race detector, фаззинг, govulncheck,
  CodeQL и gitleaks по всей истории.

Проверить образ или архив релиза:

```sh
gh attestation verify oci://ghcr.io/extoor/whoami:0.6.0 -R extoor/whoami
gh attestation verify whoami_0.6.0_linux_amd64.tar.gz -R extoor/whoami
```

Нашли уязвимость? Сообщите приватно: *Security → Report a vulnerability*.

## Сборка

Go 1.27 или новее, больше ничего.

```sh
make build        # bin/whoami
make check        # gofmt, vet, staticcheck, тесты (-race), govulncheck
make fuzz         # 30 с фаззинга экранирования текста
```

Образы собирает только GitHub Actions (`.github/workflows/images.yml`), для linux/amd64, linux/arm64 и linux/arm/v7. Теги:
`0.6.0`, `0.6`, `sha-…`, `latest` (main), `weekly-YYYYMMDD` (еженедельная пересборка).

## Версии

`VERSION` и [CHANGELOG.md](CHANGELOG.md): каждое изменение поднимает версию; тег `vX.Y.Z` собирает бинарники релиза
(GoReleaser, Linux и macOS, amd64 и arm64, Linux также armv7) и образы с версией.

## Лицензия

[MIT](LICENSE)
