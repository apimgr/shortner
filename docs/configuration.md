# Configuration

## Files

`{config_dir}` is `/etc/apimgr/shortner` for a system installation,
`~/.config/apimgr/shortner` for a user installation, and `/config` in the
container. See [Installation](installation.md#filesystem-paths) for details.

| File | Purpose |
|------|---------|
| `{config_dir}/server.yml` | Base configuration, created on first run; any setting can be stored here |
| `{config_dir}/server.d/*.yml` | Optional drop-ins, merged in byte-wise filename order; only regular `.yml` and `.yaml` files count; hidden files, backups, other extensions and subdirectories are ignored |
| `{config_dir}/secrets.yml` | The single credentials file; credentials override values in other files |

The server does not create files in `server.d/`. Configuration files are
private (`0600`; directories `0700`).

## Precedence

For any setting, precedence from lowest to highest is:

```
built-in default  <  server.yml  <  server.d/*.yml  <  secrets.yml
                 <  every-start environment variables  <  command-line flags
```

Maps merge recursively; a scalar or list replaces the lower value. For
example, if `server.port` is `8080` in `server.yml`, `8081` in
`server.d/20-network.yml`, and `8082` in `server.d/90-override.yml`, the
effective value is `8082`.

Missing, `null`, empty, and invalid values fall through to the next lower
layer. Invalid values produce one warning naming the source file, line and
key. Empty is meaningful only for settings whose definitions explicitly
assign meaning to it (for example, an empty branding image selects the
embedded default); otherwise it is treated as missing. Environment or flag
overrides shadow file values, so shadowed invalid file values are not checked.

## Where Changes Are Saved

The server changes only the file that supplies a setting: a drop-in when it
defines the value, `server.yml` when it defines the value or only the built-in
default applies, and `secrets.yml` for credentials. It preserves other values
and comments, writes atomically with mode `0600`, and reports an error instead
of writing elsewhere when the supplying file is read-only. The server never
moves settings between files, except credentials, which are moved to
`secrets.yml`.

## Validation Never Blocks Startup

Invalid individual values are logged as warnings and replaced with their
defaults. A drop-in or secrets file that cannot be parsed is ignored and its
last valid configuration remains active; when no prior valid version exists,
the built-in defaults apply. Validation warnings identify the setting, winning
source file, and line number. Configuration errors never prevent startup.

A second class of warning is informational: the value is kept, but you are
told it may not do what you expect. For example, an HSTS `max_age_seconds`
below one year is accepted but flagged as ineligible for the HSTS preload
list.

## Hot Reload

Changes to `server.yml`, `server.d/`, `secrets.yml`, and
`{data_dir}/assets/` trigger a configuration reload. Invalid values use their
defaults; an unparseable file keeps the last valid configuration. Listener
address and port changes require a restart. `SIGHUP` is ignored.

## Modes and Debug

Mode and debug are two orthogonal settings.

| Setting | Values | Default |
|---------|--------|---------|
| Mode | `production`, `development`, `debug` | `production` |
| Debug | boolean | `false` |

Resolution order:

- **Mode**: `--mode` flag → `MODE` environment variable → `server.mode` →
  `production`.
- **Debug**: `--debug` flag → `DEBUG` environment variable → the
  `--mode debug` default → `false`.

`debug` is a distinct application mode, not an alias for development. It
defaults debug diagnostics on. An explicit `--debug` or non-empty `DEBUG`
still wins, so `MODE=debug DEBUG=false` keeps debug mode while disabling
debug endpoints.

The six mode/debug combinations are production, development, and debug, each
with debug diagnostics off or on.

Boolean values everywhere in the configuration — environment variables,
YAML, and flags — go through one shared parser, so `yes`, `on`, `1`,
`true`, `enabled`, and their negatives are all accepted consistently.

## Directory Overrides

Each directory can be overridden by flag or environment variable. Flags
win.

| Flag | Environment variable | Overrides |
|------|----------------------|-----------|
| `--config` | `CONFIG_DIR` | Configuration directory |
| `--data` | `DATA_DIR` | Data directory |
| `--cache` | `CACHE_DIR` | Cache directory |
| `--log` | `LOG_DIR` | Log directory |
| `--backup` | `BACKUP_DIR` | Backup directory |
| `--pid` | `PID_FILE` | PID file path |
| — | `DATABASE_DIR` | Database directory |

## Environment Variables

Every-start variables override files and are never saved. Directory variables
are also applied on every start; command-line flags take precedence.

| Variable | Effect |
|----------|--------|
| `NO_COLOR`, `TERM` | Terminal output policy |
| `DOMAIN`, `PORT`, `LISTEN`, `MODE`, `DEBUG`, `PID_FILE`, `TZ` | Host, listener, mode, debug, PID path and server display timezone |
| `CONFIG_DIR`, `DATA_DIR`, `LOG_DIR`, `DATABASE_DIR`, `BACKUP_DIR`, `CACHE_DIR` | Directory locations |

Init-only variables are read on the first run only. Later changes have no
effect; update the saved configuration instead.

| Variable | First-run setting |
|----------|-------------------|
| `APPLICATION_NAME`, `APPLICATION_TAGLINE` | `server.branding.title`, `server.branding.tagline` |
| `DATABASE_DRIVER`, `DATABASE_URL`, `CACHE_URL` | Initial database and cache connection |
| `I2P_ENABLED` | `server.i2p.enabled` |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_TLS`, `SMTP_PASSWORD`, `SMTP_FROM_NAME`, `SMTP_FROM_EMAIL` | Initial mail configuration; password is stored in `secrets.yml` |

No generic project-prefixed environment override exists. Command-scoped
backup password variables are documented under Backup and Restore.

## Upgrading

At startup, the server renames `yaml.d/` to `server.d/` once when the new
directory does not exist. If both exist, it uses `server.d/` and warns that
the legacy directory is ignored. Legacy configuration keys are renamed in
their existing file after a byte-for-byte `.bak` copy. Credentials are the
exception: they move to `secrets.yml` with a backup of the source file.

## Language

Internationalization is always enabled. Only `default_language` and
`available_languages` are configurable; fallback to English and the `lang`
cookie name and one-year lifetime are fixed.

```yaml
server:
  i18n:
    default_language: en
    available_languages: [en, es, fr, de, it, ar, ja, zh]
```

Language selection follows `?lang=`, the explicit `lang` cookie,
best supported `Accept-Language` match, then the configured default.
Unsupported selections fall back to `server.i18n.default_language` (English
unless configured otherwise). A supported `?lang=` choice
and an explicit selection in `/server/preferences` write the one-year
cookie; automatic detection does not. `/server/preferences/sync` can carry
theme, language, and application preference cookies to another device, but
never consent or credential cookies.

Human-readable dates use the selected locale's date/time layouts and the
server timezone from `TZ` (default `America/New_York`). Pages served over Tor
use UTC so the operator's local timezone is not exposed. Machine-readable API
timestamps remain RFC 3339.

## Core Server Settings

```yaml
server:
  address: "[::]"
  port: "8090"
  daemonize: false
  pidfile: true
  baseurl: "/"
  api_version: "v1"
```

`server.port` accepts one port or an HTTP,HTTPS pair such as `"80,443"`.
`server.baseurl` prefixes every route, including the API, server pages, static
assets, and generated links. Use lowercase letters, digits, `_`, and `-` in
each path segment; repeated and trailing slashes are normalized. The default
`/` serves from the root. A trusted reverse proxy can supply
`X-Forwarded-Prefix`, `X-Forwarded-Path`, or `X-Script-Name`; these take
precedence over the configured prefix. Changing `server.baseurl` reloads the
route prefix while requests already in progress finish normally.
The operator token is generated into `secrets.yml`, not `server.yml`.
`server.daemonize` is a startup-only setting for manual starts; `--daemon`
overrides it, and service-managed or container starts remain in the foreground.
`server.pidfile` defaults to `true` and controls the server's own PID-file
check and lifecycle outside containers. Containers and Windows skip PID files
regardless of this setting; `server.pidfile: false` also skips them on hosts.
In dual-port mode, the first listener redirects requests to the second with
`308 Permanent Redirect`, preserving the method, path, and query. ACME
HTTP-01 challenges and requests from loopback peers stay on HTTP for
validation and local health checks. Redirect hosts are limited to the
resolved FQDN and configured `DOMAIN` values; other `Host` values fall back
to the resolved FQDN. The startup banner prints both URLs. A single port of
`443` enables TLS automatically. With a single
non-443 port, set `server.ssl.enabled: true` to serve HTTPS on that port.
Manual certificate paths override automatic certificate selection and are
resolved relative to the configuration directory unless absolute:

```yaml
server:
  ssl:
    enabled: true
    cert: ssl/local/cert.pem
    key: ssl/local/key.pem
    min_version: "TLS1.2"
```

Configure both `cert` and `key` together. `min_version` accepts `TLS1.2` or
`TLS1.3` and defaults to `TLS1.2`.

The default address `[::]` listens on IPv4 and IPv6. If the kernel does not
support IPv6 sockets, Shortner falls back to `0.0.0.0` and logs one warning.
Setting `server.address` or `LISTEN` explicitly to `0.0.0.0` keeps the listener
IPv4-only; it is never widened to all interfaces or another address.

`api_version` must not contain `/`, `?`, or `#`; an invalid value falls
back to `v1`. It determines the API path prefix,
`https://csj.lol/api/v1` by default.

### Owner tokens

```yaml
server:
  tokens:
    max_linked: 25
    cookie_max_age: 1y
    idle_purge_days: 0
```

The primary owner token is issued when a new anonymous owner is created.
Linked tokens can be named and given an expiry from the owner-token page.
The primary-token cookie name is the fixed IDEA.md project variable
`shortner_owner_token_zgnygola`. It is HttpOnly, Secure, SameSite=Strict,
and its configured browser-cookie lifetime slides forward on valid owner-cookie
use. The primary token itself never expires. `idle_purge_days: 0` disables
idle purging; owners with links are never purged.

When `server.seo.og_image` is empty, Shortner uses its embedded default social
card. See [Artwork and Static Assets](assets.md) for the bundled asset
inventory.

### Database

```yaml
server:
  database:
    driver: "sqlite"
    url: "{data_dir}/db/server.db"
    cache:
      enabled: false
      path: "{data_dir}/db/cache.db"
      sync_interval: "30s"
      offline_mode: true
      max_age: "1h"
```

Supported drivers are `sqlite` (the default, stored at the configured local
path) and `libsql` (a remote SQLite-compatible database). For libSQL, set
`url` to a `libsql://`, `https://`, or private/loopback `http://` connection;
keep its authentication token in `secrets.yml` as
`server.database.token` or in the URL's `authToken` option. The remote schema
uses the `srv_` prefix for server tables and indexes. Both drivers use pure Go;
there is no CGO or system SQLite dependency.

The optional SQLite read replica is available only with remote libSQL and is
disabled by default. When enabled, it reads from a separate local SQLite file,
while all writes remain remote-first. Synchronization reconciles the known
server schema from remote to local; the remote copy wins and cache failures do
not turn a successful remote write into a failed request. `sync_interval` and
`max_age` accept Go duration values. `offline_mode` defaults to `true` when
enabled and permits read-only cache reads while the remote is unavailable. Set
it to `false` to require the remote database.
If the remote is unavailable at startup, the server remains available in
maintenance mode and retries the connection. A cache is never used unless it
has a successful snapshot and `offline_mode` is enabled; without one, only
health endpoints are available. Once the remote returns, the server completes
schema and secret initialization before accepting requests again. With
`offline_mode: true` and a usable snapshot, cached reads continue while all
writes and secret-dependent routes return `503`.
The same maintenance retry applies when the configured SQLite database cannot
be opened or initialized; the server serves its health endpoints while it
retries the configured database path.

### Database maintenance recovery

```yaml
server:
  maintenance:
    self_healing:
      retry_interval: "30s"
      max_attempts: 0
    cleanup:
      disk_threshold: 90
      log_retention_days: 7
    notify:
      on_enter: true
      on_exit: true
```

Self-healing always runs. `retry_interval` sets the reconnect cadence;
`max_attempts: 0` retries without a limit. A positive limit stops retries
after that many failed attempts and reports exhaustion in the health response.
Maintenance entry and recovery are written to the audit log. Notifications
follow the two `notify` switches and require configured email delivery.
When a checked filesystem reaches `disk_threshold`, the `disk_check` task
prunes rotated log archives older than `log_retention_days`, removes this
project's temporary directories older than 24 hours from the organization
temp root, and applies the configured backup retention policy. Active logs
and other projects' temporary directories are never removed by this cleanup.

### Limits and timeouts

```yaml
server:
  limits:
    max_body_size: "10MB"
    read_timeout: "30s"
    write_timeout: "30s"
    idle_timeout: "120s"
```

### Compression

```yaml
server:
  compression:
    enabled: true
    level: 5
    types:
      - "text/html"
      - "text/css"
      - "text/javascript"
      - "application/json"
      - "application/xml"
```

Level is clamped to 1–9.

### Trusted proxies

```yaml
server:
  trusted_proxies:
    additional: []
```

Private ranges are always trusted. Add public proxy addresses or CIDRs
here so forwarded client IPs are honored.

### Rate limiting

```yaml
server:
  rate_limit:
    read:
      requests: 120
      window: 60
    write:
      requests: 10
      window: 60
    health:
      requests: 120
      window: 60
    strict:
      requests: 10
      window: 900
    auth_failures:
      requests: 5
      window: 900
    global_burst: 240
```

Read, write, health, and global counters use weighted sliding windows.
Anonymous requests and failed authentication are keyed per client IP;
requests with a valid bearer token are keyed per token. `strict` limits
token issue, reveal, rotate, primary revoke, and restore actions to 10 per
owner per 15 minutes (or per IP without a valid owner). `auth_failures`
locks out an IP at five failed authentications in 15 minutes, including
requests that later present a valid token. Exceeding a limit returns
`429 Too Many Requests` with a `Retry-After` header. Counters are HMAC-keyed
and persisted in `server.db` in 30-second batches; Valkey/Redis can provide
shared counters. See
[API Reference](api.md#rate-limiting).

### Log configuration

Each named log inherits `custom`, `rotate`, and `keep` from `server.logs.defaults`.
Per-kind values override those defaults. The audit filename defaults to
`audit.log`; `server.logs.audit.filename` may select a single safe filename
(1–64 ASCII letters, digits, dots, underscores, or hyphens, starting with a
letter or digit). It cannot contain a path. The access log supports `apache`, `nginx`, and
`json` formats.

```yaml
server:
  logs:
    level: "" # empty follows mode: production info, development/debug debug
    defaults:
      custom: ""
      rotate: weekly,50MB
      keep: none
    access:
      format: apache
      rotate: monthly
    server:
      format: text
    error:
      format: text
    audit:
      enabled: true
      filename: audit.log
      format: json
      rotate: daily
      compress: false
    security:
      format: fail2ban
    debug:
      enabled: false
      format: text
    remote:
      loki:
        enabled: false
        forward_debug: false
        push_url: ""
        tenant_id: ""
        auth:
          type: none
          bearer_token: ""
          username: ""
          password: ""
        labels:
          service: shortner
          environment: ""
        batch_size: 1000
        flush_interval: 1s
        queue_capacity: 10000
      syslog:
        enabled: false
        forward_debug: false
        address: ""
        transport: udp
        app_name: shortner
        facility: user
        tls:
          verify_peer: true
          ca_file: ""
          client_cert_file: ""
          client_key_file: ""
```

Remote Loki and syslog delivery are disabled by default. Each enabled sink
uses a bounded asynchronous queue; local files remain canonical. Loki
credentials are stored in `secrets.yml`. Syslog TLS files are relative to
`{config_dir}/ssl/`, and the client key is secured as mode `0600`. Debug
events are forwarded only when that sink's `forward_debug` is explicitly
enabled; Loki and syslog are independent.
The read-only Loki delivery-status endpoint uses its own generated
`server.metrics.auth.tokens.loki` bearer token, also stored in `secrets.yml`.

### Cache

```yaml
server:
  cache:
    type: "memory"
    prefix: "shortner:"
    ttl: "1h"
```

Valid types are `memory`, `valkey`, `redis`, and `none`. Connection
settings (`url`, `host`, `port`, `username`, `password`, `db`, `tls`,
`pool_size`, `min_idle`, `timeout`) are also available.

!!! note
    Redis and Valkey share atomic rate-limit counters across server
    instances. Cache metrics report rate-limit hits and misses; item count and
    bytes are sampled for the in-process cache and for Redis/Valkey when a
    cache prefix is configured. Other application data paths do not currently
    use the cache.

### CORS and CSRF

```yaml
server:
  cors:
    allowed_origins:
      - "*"
    allow_credentials: false
    max_age: 600
  csrf:
    enabled: true
    token_length: 32
    cookie_name: "csrf_token"
    header_name: "X-CSRF-Token"
    secure: "auto"
    exempt_paths: []
```

CSRF uses a double-submit cookie on HTML form routes. It does not apply to
`GET`/`HEAD` or to token-authenticated API requests.

### TLS

```yaml
server:
  ssl:
    enabled: false
    cert: ""
    key: ""
    min_version: "TLS1.2"
    letsencrypt:
      enabled: false
      email: ""
      challenge: http-01
      staging: false
      domains: []
      dns_provider: ""
      dns_credentials: {}
```

HTTPS uses the first valid certificate found by the configured certificate
search order. If none is available, issuance occurs only when
`server.ssl.letsencrypt.enabled` is true. `domains` selects the names used for
certificate issuance; an empty list uses the resolved FQDN followed by every
`DOMAIN` value. `staging: true` uses the Let's Encrypt staging service and
stores its certificates separately from production certificates; staging
certificates are not publicly trusted and are never served in production mode.
`challenge` accepts `http-01`, `tls-alpn-01`, or `dns-01`; the DNS challenge
also requires `dns_provider` and its credentials.

Set `cert` and `key` together to use a manually managed certificate. Paths
inside `config_dir/ssl/` are preserved by backup; paths outside it are backed
up under `ssl-external/` and rewritten into `config_dir/ssl/` on restore.

For DNS-01, set `server.ssl.letsencrypt.dns_provider` to the lego provider
name and put a flat map of that provider's environment variable names under
`server.ssl.letsencrypt.dns_credentials`. Credential values are encrypted at
rest in `secrets.yml`. For example, Cloudflare accepts
`CF_DNS_API_TOKEN`; credentials are stored in `secrets.yml` and never
exposed by an API or view.
The complete provider list and each provider's variable names are maintained
by [lego](https://go-acme.github.io/lego/dns/). A configured DNS provider is
validated at startup and before certificate issuance. Failed validation
reports the variable name and does not fall back to HTTP-01 or TLS-ALPN-01.

## Branding, Contact, and Pages

```yaml
server:
  contact:
    general:
      email: ""
      webhooks:
        telegram: ""
        discord: ""
        slack: ""
        mattermost: ""
        pushover: ""
        gotify: ""
        generic: ""
    admin:
      email: ""
      webhooks: {}
    abuse:
      email: ""
      webhooks: {}
    antispam:
      honeypot: true
      min_fill_seconds: 3
      max_age_seconds: 43200
      review_min_seconds: 2
      review_max_seconds: 900
      per_ip: 5
      per_email: 3
      global: 60
      window: 1h
      max_links: 10
      reject_markup: true
      blocked_words: []
      blocked_email_domains: []
      strikes: 3
      ban_hours: 24
      duplicate_window_hours: 24
    security:
      email: ""
      webhooks: {}
    dpo:
      name: ""
      email: ""
      address: ""
```

`server.contact.admin.email` is the required recipient for operator email
notifications. If it is empty, startup warns and no operator email recipient
is selected; the general contact address is not used for admin events.

Webhook endpoint URLs can be set under each role's `webhooks` map. Built-in
adapters support Telegram, Discord, Slack, Mattermost, Pushover, Gotify, and
generic HTTPS JSON. The server generates a per-endpoint HMAC signing secret
and stores it with the webhook URL in `secrets.yml`. Configure the generated
secret on the receiving side. Security report webhooks receive metadata
summaries only, never the report body or reporter contact details.

Branding, SEO, and the default visitor theme use the same configuration
sources as every other setting. Put them in `server.yml` or an optional
`server.d/` drop-in:

```yaml
server:
  branding:
    title: "Shortner"
    tagline: ""
    description: ""
    favicon: ""
    logo: ""
    content:
      about:
        format: md
        body:
          default: "Run by the Example team."
      header:
        format: html
        body: ""
      privacy:
        format: md
        body: ""
      footer:
        format: html
        body: ""
      terms:
        format: md
        body: ""
  seo:
    keywords: []
    author: ""
    og_image: ""
    twitter_handle: ""
    title_separator: " - "
    meta_tags: {}
    canonical: ""
    noindex: false
    opengraph:
      enabled: true
      type: website
      site_name: ""
    twitter:
      enabled: true
      card: summary_large_image
      creator: ""
    verification:
      google: ""
      bing: ""
      yandex: ""
      baidu: ""
      pinterest: ""
      facebook: ""
      custom: []
web:
  ui:
    theme: dark
    accent: ""
```

Image values may be HTTPS URLs, `data:` URIs (up to 256 KiB), or file names
in `{data_dir}/assets/`. Local files must use `.svg`, `.png`, `.ico`,
`.webp`, or `.jpg` and be no larger than 256 KiB. An empty value uses the
embedded default.

Page content supports `md`, `html`, or `txt`; header and footer content use
HTML only. Language maps select the request language, then `default`.
Configured content is sanitized before rendering. `web.ui.accent` accepts a
six-digit hex color; the server adjusts lightness separately for dark and
light themes to meet the contrast rule.

The sitemap is always generated dynamically at `/sitemap.xml`. It contains
the public homepage, list page, public API documentation pages, and unexpired
short-link redirect and stats URLs that `web.robots.allow` permits and
`web.robots.deny` does not. Other `/server/*` pages, API endpoints, and
management routes are excluded. When its URL count exceeds `max_urls`, the
root file becomes a sitemap index and refers to numbered sitemap pages. The
protocol maximum of 50,000 URLs per sitemap page is always enforced.
`include_images` currently has no effect because this product does not
associate image assets with links.

Public HTML pages emit route-specific robots directives, canonical URLs,
Open Graph and Twitter metadata, and JSON-LD. The embedded Shortner artwork is
the default Open Graph image when `server.seo.og_image` is empty. SEO
verification values are validated before rendering; invalid entries are
omitted with a startup warning. `canonical` overrides the request origin,
`noindex` adds the `X-Robots-Tag` header across responses, and disabled Open
Graph or Twitter settings omit their tag groups. Same-origin image paths are
expanded to request-specific absolute URLs. Remote branding images are fetched
over HTTPS with DNS, redirect, content-type, and size checks, then served from a
daily cache on the same origin. Logo, favicon, and OpenGraph variants are
resized locally, so Tor and I2P visitors do not contact third-party image
services.

Logo variants preserve their aspect ratio at 200px and 50px widths. Favicon
variants (16, 32, 48, 180, 192, and 512 square pixels) fit inside a transparent
square without cropping. The 1200×630 OpenGraph variant covers the full frame
and is center-cropped.

Atom 1.0 and RSS 2.0 feeds are always available at `/feed.xml` and
`/rss.xml`. Both contain the same newest public, unexpired links.
`feed.max_items` is clamped to 1–200 during validation; `feed.title`
defaults to the site name.

The `admin` address is internal only and is never rendered on a page. The
`security` address feeds `/.well-known/security.txt`; when empty it
resolves to `security@` at the detected FQDN. The `dpo` block drives the
`/server/dpo` page, which is only routed when compliance settings or a DPO
name require it.

The help page content is configured under `server.pages:`. About, privacy, terms,
header, and footer extensions are configured as
`server.branding.content.*` and sanitized before
rendering. The terms entry replaces the built-in page; about and privacy
extend their built-in content.

Help `content` may be one Markdown string for every language or a map keyed by
language code. The request language is selected first, then the map's `default`
entry, then its first entry.

```yaml
server:
  pages:
    help:
      content:
        default: ""
        es: ""
      mcp: ""
    contact:
      enabled: true
      captcha: "simple"
      captcha_site_key: ""
      success_message: "Thank you for your message. We'll respond soon."
```

The CAPTCHA secret key belongs in `secrets.yml` at
`server.pages.contact.captcha_secret_key`, not in a shared configuration file.

The `simple` CAPTCHA creates a localized arithmetic challenge that works
without JavaScript and over Tor or I2P. `recaptcha` and `hcaptcha` require both
keys; submissions fail closed if the selected provider cannot be verified.
Overlay requests always use the simple challenge. The antispam settings reload
when `server.yml` changes. Rate counters, strike counts and active bans stay
in memory. Tor and I2P submissions do not share a per-IP counter or strike
ban. Rejected submissions are logged with only the reason and client IP.

## Privacy and Consent

```yaml
server:
  privacy:
    hash_report_ips: true
    data:
      sold: false
      stored_on_server: true
      sharing:
        - condition: analytics
          when: Tracking configured and user consents
          data: Anonymized page views, browser type, and country
        - condition: email
          when: SMTP configured for sending emails
          data: Email address and message content
        - condition: user_initiated
          when: User explicitly shares content
          data: Whatever the user chooses to share
    consent:
      message: "We use essential cookies..."
      buttons:
        decline: "Decline"
        accept: "Accept"
    cookies:
      essential:
        enabled: true
      preferences:
        enabled: true
      analytics:
        enabled: false
    retention:
      export_available: true
      deletion_available: true
    third_party:
      services: []
```

Setting `data.sold: true` routes the `/server/ccpa` page and swaps in the
alternate consent message.

`hash_report_ips` defaults to `true` and hashes IP addresses in browser-report
audit events with a daily rotating salt. Set it to `false` to record the raw
address in those events.

## Analytics Tracking

Analytics is disabled when `server.tracking.type` is empty or `none`. Supported
providers are `google`, `matomo`, `piwik`, `owa`, `fathom`, `plausible`,
`umami`, `simple`, and `cloudflare`. `matomo`, `piwik`, `owa`, and `umami`
require a valid URL; `fathom` and `plausible` accept an optional valid URL for self-hosting.
The configured analytics description and provider appear on the privacy page.
Tracking scripts load only after analytics consent and never on Tor or I2P
requests. Provider hosts are added to CSP without relaxing its baseline.

```yaml
server:
  tracking:
    type: plausible
    id: example.com
    url: ""
```

The `server.privacy.cookies.analytics.enabled` setting controls whether the
analytics category is offered; visitor consent controls whether tracking runs.

## Compliance

```yaml
server:
  compliance:
    enabled: false
    gdpr: false
    ccpa: false
    hipaa: false
    soc2: false
    pci_dss: false
    iso27001: false
    fedramp: false
    lgpd: false
    pipeda: false
    appi: false
    pdpa: false
```

Enabling compliance forces backup encryption — an unencrypted backup is
refused while it is on.

## Scheduler

```yaml
server:
  scheduler:
    timezone: "America/New_York"
    catch_up_window: "1h"
    tasks:
      token_cleanup:
        schedule: "@every 15m"
        enabled: true
```

The scheduler is internal. External cron and systemd timers are never
used. Schedules accept cron expressions or `@every`/`@hourly` notation,
and the timezone is any IANA name. A task whose scheduled run was missed
while the process was down is executed on startup if the miss falls inside
`catch_up_window`.

All sixteen core built-in tasks required by AI.md are registered; Tor and
I2P health tasks are added when those networks are enabled:

| Task | Default schedule | Status |
|------|------------------|--------|
| `token_cleanup` | every 15 minutes | Active |
| `security_cleanup` | daily at 03:30 | Active — removes expired closed security reports |
| `keyserver_retry` | every 15 minutes | Active — retries pending PGP keyserver publications |
| `log_rotation` | daily at 00:00 UTC | Active; this task always uses UTC regardless of `server.scheduler.timezone` |
| `healthcheck_self` | every 5 minutes | Active |
| `health_refresh` | every 30 seconds | Active — refreshes the cached health probes and registered dataset checks |
| `disk_check` | every 5 minutes | Active |
| `database_check` | every minute | Active — probes both database handles and triggers the database outage notification |
| `ssl_renewal` | daily at 03:00 | Active — checks the renewal window and sends alerts |
| `geoip_update` | weekly, Sunday at 03:00 | Active |
| `public_ip_refresh` | on startup and every 12 hours | Active — refreshes interface-derived public addresses used for URL display |
| `backup_daily` | daily at 02:00 | Active |
| `backup_hourly` | hourly | Disabled by default |
| `update_check` | daily at 06:00 | Active |
| `blocklist_update` | daily at 04:00 | Active — refreshes the built-in and configured IP/domain feeds; retries failures after one hour |
| `cve_update` | daily at 05:00 | Active — downloads the NVD feed and optionally the Trivy OCI database |
| `tor_health` | every 10 minutes | Active when Tor is installed |
| `i2p_health` | every 10 minutes | Active when I2P is enabled |

If the process exits while a task is running, its stored state becomes
`interrupted`; the next start retries it immediately without counting a
failure or changing the previous error. Tasks that cannot do real work skip with a logged reason rather than
pretending to succeed. NVD data is stored under `data.security_dir/cve/`;
`data.cve.api_key` is kept in `secrets.yml`, and Trivy updates are opt-in via
`data.trivy.enabled`. See [CLI Reference](cli.md#scheduler) for management
commands.

Each NVD page request, including reading its response body, has a five-minute
timeout. The configured scheduler task deadline bounds the complete update.
Health reports `cve_nvd` and, when Trivy is enabled, `trivy_db`; a dataset with
no valid copy reports `error`, while a failed or stale update with a usable
last-known-good copy reports `degraded` without stopping the server.

## GeoIP

```yaml
server:
  geoip:
    deny_countries: []
    allow_countries: []
    unknown_behavior: allow
    tor_behavior: allow
    presets: {}
    content_restrictions: {}
```

GeoIP is always active. The ASN, Country, and City databases are stored under
`{data_dir}/security/geoip` and downloaded from the `latest` sapics/ip-location-db GitHub release
assets on first run in the background. The server validates each MMDB's type,
metadata, and a known public-address lookup before atomic replacement; it does
not use the upstream `.sha256` files. Failed updates keep the last good file
and mark the affected dataset degraded. If no valid file exists, GeoIP remains
unavailable and does not prevent server startup. The MMDB `build_epoch`
identifies each database build. Each database has its own
`{database}.last_updated` freshness marker; City IPv4 (`city_ipv4`) and City
IPv6 (`city_ipv6`) are checked and updated independently. The health endpoint
reports `geoip_city_ipv4` and `geoip_city_ipv6` separately. The built-in
`geoip_update` task refreshes them weekly.
`deny_countries` and `allow_countries` take ISO 3166-1 alpha-2 codes.
`unknown_behavior` and `tor_behavior` default to `allow`; `presets` contains
operator-authored reusable country lists and never applies them automatically.
`content_restrictions` maps country codes or `UNKNOWN`/`TOR` to immutable IDs
such as `link:123`; it filters matching public link data, including redirects,
analytics, and API/GraphQL reads. GeoIP also populates country and region in
click analytics. See
[Integrations](integrations.md#geoip).

## Metrics

```yaml
server:
  metrics:
    enabled: true
    root:
      enabled: true
    auth:
      allow_unauthenticated: false
      tokens:
        prometheus: ""
        grafana: ""
    include_system: true
    include_runtime: true
```

Each metrics service is gated by its own `mtr_` bearer token. Missing
tokens are generated and written to `secrets.yml` on first run.
`allow_unauthenticated` is an escape
hatch for a firewalled deployment and should stay off otherwise. See
[Integrations](integrations.md#metrics).

## Backup

```yaml
server:
  backup:
    encryption:
      enabled: false
      hint: ""
    retention:
      max_backups: 1
      keep_weekly: 0
      keep_monthly: 0
      keep_yearly: 0
      max_total_size: "10%"
    disk_threshold: 90
  restore:
    max_archive_size: "1G"
    max_expanded_size: "4G"
    max_files: 10000
    max_file_size: "512M"
    max_ratio: 100
```

`encryption.enabled` is set automatically when a password is configured —
do not toggle it by hand. The password is only ever supplied through an
interactive prompt; there is no password flag, so it cannot leak into
shell history or a process listing. `hint` is a non-secret reminder.

Retention categories are exclusive: January 1 backups are yearly, other
first-of-month backups are monthly, Sundays are weekly, and all others are
daily. The newest backups within each category fill that category's retention
limit; an older backup that exceeds its category limit is deleted rather than
reclassified into another category. A backup is skipped when disk usage
exceeds `disk_threshold` percent. See [CLI Reference](cli.md#backup-and-restore).

The daily and hourly incremental archives each occupy one rolling slot and
protect the full archive named by their own `base_backup` manifest entry. The
two incrementals may therefore protect different full archives. Both rolling
files and both bases count toward `max_total_size`; pruning removes the oldest
unprotected full archives first. If the protected restore sets alone exceed
the target, they remain intact and the server logs
`backup.cap_exceeded_protected_restore_set`.

The restore limits apply before extraction and while streaming archive content.
The compressed archive, combined expanded contents (including an incremental's
base), file count, single-file size, and expansion ratio are all bounded.
Backups always contain `server.yml`, the local database, and `secrets.yml` when
present; the backup copy blanks `server.token`. Drop-ins, templates, themes,
HTML, and assets are included when present. Referenced cache TLS files and
manual server certificates outside `ssl/` are included automatically; the
`--include-ssl` flag includes the full `ssl/` directory.

## Updates

```yaml
server:
  update:
    branch: "stable"
    auto_install: false
    defer_days: 0
    cli_min_version: ""
```

Valid branches are `stable`, `beta`, and `devel`. With `auto_install`
off — the default — the `update_check` task only notifies. `defer_days`
(0–365) makes the scheduled check ignore releases younger than that many
days; an explicit `shortner --update` bypasses the defer window.
The `devel` channel ignores `defer_days`; its nightly release is newer only
when its `published_at` is more than one hour after the running release's
publication time, or the binary's embedded build epoch when release metadata
is unavailable.
With automatic installation enabled, only a Unix server started as root
stages an update as its service user and exits with status 75 so a supported
supervisor restarts it. Root then fetches the release checksum again before
replacing the binary. User-mode servers and Windows services notify operators
with a manual update command instead. OpenRC and SysV installations apply a
staged update on the next start or explicit service restart.
`cli_min_version` is returned by
`https://csj.lol/api/autodiscover` and is empty by default, so no minimum CLI
version is enforced.

Client binary publishing options live in `server.yml` or a `server.d/` drop-in:

```yaml
cli:
  binary_download:
    dir: "{data_dir}/cli"
    require_auth: false
```

The default directory is `{data_dir}/cli`. The files in it are operator
provisioned; the server verifies their SHA-256 values before advertising
them. Downloads are public unless `require_auth` is enabled.

## Security

```yaml
server:
  security:
    encryption_key: ""
    reports:
      retention_days: 365
    allowlist: []
    blocked_ips: []
    blocklists:
      enabled: true
      extra_sources: []
    abuse_detection:
      enabled: true
      request_flood:
        multiplier: 10
        block_duration: "1h"
      auto_block_ip: true
      auto_alert: true
```

`encryption_key` is generated on first run and is used to seal sensitive
records at rest. Closed security reports are removed after `retention_days`
by the daily `security_cleanup` task; open reports and researcher thanks
entries are retained. `allowlist` entries bypass blocking; `blocked_ips` are
permanent, config-file-only blocks. Entries with an invalid or dangerously
broad CIDR (an IPv4 prefix shorter than `/8`, or an IPv6 prefix shorter
than `/16`) are dropped with a warning. See [Security](security.md).

Allowlist and permanent block entries accept `cidr` and an optional
`description`; an omitted or empty description is stored as `(no description)`.

`blocklists` always includes the built-in `firehol_level1` IP feed. Add
operator feeds under `extra_sources`; each requires a unique lowercase
`id`, a `type` of `ip` or `domain`, an HTTPS `url`, an optional `format`
(`auto`, `plain`, `cidr`, or `hosts`; default `auto`), and an optional
`enabled` flag (default true). `hosts` is valid only for IP sources and reads
the first field as an address, ignoring hostnames. Files are stored under
`{data_dir}/security/blocklists/`, validated before atomic replacement, and
kept at their last good copy when an update fails, and the check reports
degraded while serving that copy. Feeds older than 72 hours are also degraded
in health output. IP feeds exclude private, trusted,
loopback, link-local, and CGNAT ranges. Domain feeds match submitted URL and
email servers plus the request Origin (or Referer when Origin is absent).

## Notifications

```yaml
server:
  notifications:
    webui:
      position: "top-right"
      duration: 3
      warning_duration: 5
    email:
      enabled: false
      smtp:
        host: ""
        port: 587
        username: ""
        password: ""
        tls: "auto"
      from:
        name: ""
        email: ""
      reply_to: ""
      events:
        startup: false
        shutdown: false
        backup_complete: false
        backup_failed: true
        ssl_expiring: true
        ssl_renewed: false
        ssl_renewal_failed: true
        security_alert: true
        scheduler_error: true
        update_available: false
        update_installed: true
        update_failed: true
        update_staged: true
        maintenance_recovered: false
    disk_low:
      enabled: true
      threshold_percent: 85
      check_interval: 5m
      repeat: 24h
    database_error:
      enabled: true
      failures: 3
      check_interval: 1m
      repeat: 24h
```

`disk_low` checks the filesystems containing the data, log, and backup
directories every five minutes. It logs and emails when a volume first
crosses the threshold, repeats at most once per configured interval, and
logs recovery after usage falls five percentage points below the threshold.

`database_error` probes both read and write handles every minute. Three
consecutive failures produce a warning and an email when SMTP is available;
the alert repeats at most once per 24 hours while the outage continues.
Recovery is logged and resets the failure and repeat state. Probe errors are
redacted before logging or emailing.

There is no global email enabled setting. Runtime availability becomes true
only after the configured or detected SMTP endpoint passes its handshake;
autodetected values remain in memory and are not written to configuration.
A send can still fail after the check, and the caller receives that error.
If SMTP is unavailable, messages are not queued, persisted, retried, or
logged as "would have sent". See
[Integrations](integrations.md#email-and-smtp).

The Web UI renders form feedback in server-generated pages and uses toast
feedback for clipboard actions. Core forms submit without JavaScript;
JavaScript enhances validation and presentation.

## Web Headers and Content Security Policy

```yaml
web:
  hsts:
    enabled: true
    max_age_seconds: 63072000
    include_subdomains: true
    preload: true
  headers:
    coop: "unsafe-none"
    coep: "unsafe-none"
    corp: "cross-origin"
    origin_agent_cluster: true
    cross_domain_policies: "none"
    dns_prefetch_control: ""
    honor_sec_gpc: true
    honor_dnt: false
    sec_fetch_validation: true
    server_timing_in_debug_only: true
    clear_site_data:
      on_token_revocation: true
      on_consent_withdrawal: true
      execution_contexts: false
    nel:
      enabled: true
      max_age_seconds: 2592000
      include_subdomains: true
      sample_rate: 1.0
  csp:
    enabled: true
    mode: "enforce"
    reports_enabled: true
    reports_sample_rate: 1.0
  reports:
    rate_limit_per_minute: 60
    rate_limit_per_ip_burst: 10
```

Browser report intake applies both per-IP weighted limits at once: 60
reports per minute and 10 per 10 seconds. Every attempt counts toward both;
accepted reports receive `204` and rate-limited requests receive `429` with
`Retry-After`.

The CSP is assembled from a secure baseline. Each of the fourteen
directives has both an `_extra` key, which appends sources to the
baseline, and an `_override` key, which replaces the directive outright —
for example `script_src_extra` and `script_src_override`. Prefer `_extra`.

In development mode the CSP downgrades to report-only unless `mode` was
set explicitly.

The `Permissions-Policy` header is always emitted from the project's fixed
feature policy; it has no `server.yml` setting. `web.robots` controls the generated `robots.txt`.
`web.announcements.enabled` and `web.announcements.messages` control
server-rendered site banners. Messages with an active RFC 3339 `start` and
`end` window appear in configuration order; visitors can dismiss entries
marked `dismissible: true` without JavaScript. A whitespace-only
`server.branding.content.footer.body` removes the custom branding block;
the built-in application footer remains visible.

```yaml
web:
  announcements:
    enabled: true
    messages:
      - id: maintenance-2026-11
        type: warning
        title: Scheduled maintenance
        message: Service will be unavailable during the maintenance window.
        start: "2026-11-20T02:00:00Z"
        end: "2026-11-20T04:00:00Z"
        dismissible: true
```

Supported types are `info`, `warning`, `error`, and `success`. Dismissal is
stored in the `dismissed_announcements` browser cookie keyed by the message
ID; changing an ID shows the notice again.

## Well-Known and Discovery

```yaml
web:
  llms:
    enabled: true
    include_endpoints: true
    include_schemas: false
    custom_sections: []
  well_known:
    webfinger:
      enabled: false
    openid_configuration:
      enabled: false
    assetlinks:
      enabled: false
    apple_app_site_association:
      enabled: false
    mta_sts:
      enabled: false
  security:
    report_url: "https://github.com/apimgr/shortner/security/advisories/new"
    expires: ""
    keyservers:
      - "https://keys.openpgp.org"
    publish_pgp_key: true
    preferred_languages: "en"
    policy: ""
    thanks: []
```

Each `custom_sections` item has `title` and `content` fields. Titles are
1–80 characters, content is Markdown up to 4096 characters, and links may
use HTTPS or relative paths. HTML is escaped; invalid entries are skipped.

Public key publishing uses the keyserver-specific upload protocol. Failed
submissions retain per-server retry state in the data directory; the built-in
`keyserver_retry` task retries temporary failures every 15 minutes with
exponential backoff. Permanent client errors are kept for operator review
instead of being retried indefinitely.

The `/.well-known/` namespace is allowlist-only. Anything not explicitly
enabled returns `404` — never a redirect and never a generic handler. See
[Security](security.md#the-well-known-namespace).

## Reference: Settings That Fall Back on Invalid Input

A representative selection of the validation rules:

| Setting | Replaced with |
|---------|---------------|
| `server.port` | `8090` |
| `server.limits.*` | The documented default duration or size |
| `server.compression.level` outside 1–9 | `5` |
| `server.rate_limit.*` at or below zero | The class default |
| `server.cache.type` not in the valid set | `memory` |
| `server.api_version` containing `/`, `?`, `#` | `v1` |
| `server.security.allowlist[*]` invalid or too broad | Entry removed |
| `server.security.reports.retention_days` at or below zero | `365` |
| `server.backup.retention.max_backups` below 1 | `1` |
| `server.backup.disk_threshold` outside 1–100 | `90` |
| `server.update.branch` not `stable`/`beta`/`devel` | `stable` |
| `server.update.defer_days` outside 0–365 | `0` |
| `web.headers.coop` / `coep` / `corp` invalid | The documented default |
| `web.csp.mode` not `enforce`/`report-only` | `enforce` |
| Any sample rate outside 0.0–1.0 | `1.0` |
| `server.notifications.email.smtp.port` outside 1–65535 | `587` |
| `server.notifications.email.smtp.tls` invalid | `auto` |
| A malformed From or Reply-To address | Empty, and the header is omitted |
