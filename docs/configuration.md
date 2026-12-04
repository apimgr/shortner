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

The server does not create files in `server.d/`. It reads regular `.yml` and
`.yaml` drop-ins in byte-wise filename order; hidden files, backup copies,
other extensions, and subdirectories are ignored. Configuration files are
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
key. Empty strings, lists, and maps are treated as missing unless a setting
defines an empty value explicitly. For this project, empty `server.token`,
`server.security.encryption_key`, generated metrics tokens, and configured
webhook secrets request first-start generation; empty `server.branding.logo`,
`server.branding.favicon`, and `server.seo.og_image` select embedded assets;
empty `web.ui.accent` selects the built-in color; an empty
`server.branding.content.footer.body` removes that custom branding block;
empty `server.logs.audit.group` means no group; empty
`server.ssl.letsencrypt.domains` uses the resolved FQDN and `DOMAIN` values;
empty `server.update.cli_min_version` means no minimum; empty
`server.seo.opengraph.site_name` uses `server.branding.title`; empty
`web.security.policy` uses the built-in safe-harbor text. Empty GeoIP allow and
deny lists mean no country restriction, and empty GeoIP restriction maps add
none. Contact antispam rule values of `0` or empty disable that rule. Lists
and maps otherwise follow their setting-specific merge rules.
Environment or flag
overrides shadow file values, so shadowed invalid file values are not checked.

## Missing, Empty and Invalid Values

Invalid individual values are logged as warnings and replaced with their
defaults. A drop-in or secrets file that cannot be parsed is ignored and its
last valid configuration remains active; when no prior valid version exists,
the built-in defaults apply. Validation warnings identify the setting, winning
source file, and line number. Configuration errors never prevent startup.

A second class of warning is informational: the value is kept, but you are
told it may not do what you expect. For example, an HSTS `max_age_seconds`
below one year is accepted but flagged as ineligible for the HSTS preload
list.

## Where Changes Are Saved

The server changes only the file that supplies a setting: a drop-in when it
defines the value, `server.yml` when it defines the value or only the built-in
default applies, and `secrets.yml` for credentials. It preserves other values
and comments, writes atomically with mode `0600`, and reports an error instead
of writing elsewhere when the supplying file is read-only. The server never
moves settings between files, except credentials, which are moved to
`secrets.yml`.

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

| Command-scoped variable | Used by | Effect |
|-------------------------|---------|--------|
| `SHORTNER_OUTPUT_COLOR` | Server and client terminal output | Sets `output.color` for this process |
| `SHORTNER_OUTPUT_EMOJI` | Server and client terminal output | Sets `output.emoji` for this process; `true` or `false` may override `NO_COLOR`, never `TERM=dumb` |
| `SHORTNER_BACKUP_PASSWORD` | Restore and backup test commands | Supplies the encrypted archive password; never logged |
| `SHORTNER_BACKUP_PASSWORD_NEW` | Encrypted restore | Supplies the new password for future scheduled backups; stored encrypted in `secrets.yml`, never logged |

## Upgrading

At startup, the server renames `yaml.d/` to `server.d/` once when the new
directory does not exist. If both exist, it uses `server.d/` and warns that
the legacy directory is ignored. Legacy configuration keys are renamed in
their existing file after a byte-for-byte `.bak` copy. Credentials are the
exception: they move to `secrets.yml` with a backup of the source file.

## Reference

### Hot Reload

Changes to `server.yml`, `server.d/`, `secrets.yml`, and
`{data_dir}/assets/` trigger a configuration reload. Invalid values use their
defaults; an unparseable file keeps the last valid configuration. Listener
address and port changes require a restart. `SIGHUP` is ignored.

### Modes and Debug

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

### Directory Overrides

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

### Language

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

### Core Server Settings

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
When `server.listen` binds a specific non-loopback IP, the server also binds
the same HTTP port on `127.0.0.1` for `/server/healthz` and authenticated Tor
control routes. That listener returns 404 for every other path. Wildcard
and loopback binds already cover the internal control channel.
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
      path: "{data_dir}/db/cache.db"
      sync_interval: "30s"
      max_age: "1h"
```

Supported drivers are `sqlite` (the default, stored at the configured local
path) and `libsql` (a remote SQLite-compatible database). For libSQL, set
`url` to a `libsql://`, `https://`, or private/loopback `http://` connection;
keep its authentication token in `secrets.yml` as
`server.database.token` or in the URL's `authToken` option. The remote schema
uses the `srv_` prefix for server tables and indexes. Both drivers use pure Go;
there is no CGO or system SQLite dependency.

With remote libSQL, the server creates a local SQLite mirror at
`{data_dir}/db/cache.db` by default, with `0700` directory and `0600` file
permissions. `sync_interval` defaults to `30s`; `max_age` defaults to `1h`.
The mirror includes every standard application table except rate-limit
counters. During a remote outage, reads and writes use the local mirror;
writes are journaled durably and replayed in order after reconnection.
Conflicts keep the remote row and emit an audit event with table, row key, and
timestamps only. Full reconciliation replaces each local table in its own
transaction; writes receive `503` with `Retry-After: 5` during that maintenance.
SQLite as the primary driver has no mirror.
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

Use `valkey://` or `redis://` for TCP connections, with `valkeys://` and
`rediss://` enabling TLS. A local Valkey socket uses `unix:///run/valkey/
valkey.sock?db=0`; it does not use TLS and can carry a password as
`unix://:{password}@/run/valkey/valkey.sock`.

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

### Branding, Contact, and Pages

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

### Privacy and Consent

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

### Analytics Tracking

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

### Compliance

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

### Scheduler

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

### GeoIP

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

### Metrics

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

### Backup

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
do not toggle it by hand. The scheduled-backup password is stored encrypted
under `server.backup.encryption_password` in `secrets.yml`; the archive copy
does not contain it. `hint` is a non-secret reminder. Encrypted restores need
the archive password and a separate new scheduled-backup password. The CLI
prompts for both; `SHORTNER_BACKUP_PASSWORD` and
`SHORTNER_BACKUP_PASSWORD_NEW` support non-interactive use. An empty new
password stops restore before any live files change.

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

### Updates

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

### Security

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

### Notifications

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

### Web Headers and Content Security Policy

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

### Well-Known and Discovery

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

### Invalid-value fallback examples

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

### Changed configuration key catalogue

The setting guides above describe the remaining server, web, data, client,
and project-specific keys. This table records keys affected by the recent
configuration changes.

| Key | Type | Default | Restart | Meaning |
|-----|------|---------|---------|---------|
| `output.color` | string | `auto` | No | Terminal color policy for the running binary. |
| `output.emoji` | boolean, optional | unset | No | Terminal emoji preference; explicit values may override `NO_COLOR`, never `TERM=dumb`. |
| `server.database.cache.path` | string | `{data_dir}/db/cache.db` | Yes | Local SQLite mirror file path for a remote database. |
| `server.database.cache.sync_interval` | duration | `30s` | No | Interval between remote mirror reconciliations. |
| `server.database.cache.max_age` | duration | `1h` | No | Maximum accepted age for the last completed mirror snapshot. |
| `server.healthz.root.enabled` | boolean | `false` | No | Enables the direct `/healthz` alias. |

### Complete configuration key catalogue

The server configuration model exposes the following static YAML leaf keys. Dynamic map entries (including scheduler task IDs, locale codes, and custom metadata names) are described by their containing map setting. `Subsystem` means the owning Tor or I2P process restarts after reload; `Yes` means a server restart is required.

| Key | Type | Default | Restart | Meaning |
|-----|------|---------|---------|---------|
| `cli.binary_download.dir` | string | empty | No | Controls Cli binary download dir. |
| `cli.binary_download.require_auth` | boolean | false | No | Controls Cli binary download require auth. |
| `data.cve.api_key` | string | empty | No | Controls Data cve api key. |
| `data.cve.filter_by_cpe` | boolean | false | No | Controls Data cve filter by cpe. |
| `data.cve.source` | string | `https://services.nvd.nist.gov/rest/json/cves/2.0` | No | Controls Data cve source. |
| `data.security_dir` | string | empty | No | Controls Data security dir. |
| `data.trivy.enabled` | boolean | false | No | Controls Data trivy enabled. |
| `data.trivy.source` | string | `ghcr.io/aquasecurity/trivy-db:2` | No | Controls Data trivy source. |
| `output.color` | string | `auto` | No | Controls Output color. |
| `output.emoji` | boolean | false | No | Controls Output emoji. |
| `server.address` | string | `[::]` | Yes | Controls Server address. |
| `server.api_version` | string | `v1` | No | APIVersion is the version segment of /api/{api_version}/ routes |
| `server.backup.disk_threshold` | integer | 90 | No | DiskThreshold is the disk-usage percentage above which the backup_daily task refuses to create a backup, per AI.md PART 21 "Backup Creation Flow" s… |
| `server.backup.encryption.enabled` | boolean | false | No | Controls Server backup encryption enabled. |
| `server.backup.encryption.hint` | string | empty | No | Controls Server backup encryption hint. |
| `server.backup.encryption_password` | string | empty | No | Controls Server backup encryption password. |
| `server.backup.retention.keep_monthly` | integer | 0 | No | Controls Server backup retention keep monthly. |
| `server.backup.retention.keep_weekly` | integer | 0 | No | Controls Server backup retention keep weekly. |
| `server.backup.retention.keep_yearly` | integer | 0 | No | Controls Server backup retention keep yearly. |
| `server.backup.retention.max_backups` | integer | 1 | No | Controls Server backup retention max backups. |
| `server.backup.retention.max_total_size` | string | `10%` | No | MaxTotalSize is a percent of the backup volume ("10%") or an absolute size ("50G"); any falsey value disables the cap. |
| `server.baseurl` | string | `/` | No | Controls Server baseurl. |
| `server.branding.content.about.format` | string | empty | No | Controls Server branding content about format. |
| `server.branding.content.footer.format` | string | empty | No | Controls Server branding content footer format. |
| `server.branding.content.header.format` | string | empty | No | Controls Server branding content header format. |
| `server.branding.content.privacy.format` | string | empty | No | Controls Server branding content privacy format. |
| `server.branding.content.terms.format` | string | empty | No | Controls Server branding content terms format. |
| `server.branding.description` | string | empty | No | Controls Server branding description. |
| `server.branding.favicon` | string | embedded default | No | Controls Server branding favicon. |
| `server.branding.logo` | string | embedded default | No | Controls Server branding logo. |
| `server.branding.tagline` | string | empty | No | Controls Server branding tagline. |
| `server.branding.title` | string | empty | No | Controls Server branding title. |
| `server.cache.db` | integer | 0 | No | Controls Server cache db. |
| `server.cache.host` | string | `localhost` | No | Controls Server cache host. |
| `server.cache.min_idle` | integer | 2 | No | Controls Server cache min idle. |
| `server.cache.password` | string | empty | No | Controls Server cache password. |
| `server.cache.pool_size` | integer | 10 | No | Controls Server cache pool size. |
| `server.cache.port` | integer | 6379 | No | Controls Server cache port. |
| `server.cache.prefix` | string | `shortner:` | No | Controls Server cache prefix. |
| `server.cache.timeout` | string | `5s` | No | Controls Server cache timeout. |
| `server.cache.tls` | boolean | false | No | Controls Server cache tls. |
| `server.cache.tls_ca` | string | empty | No | Controls Server cache tls ca. |
| `server.cache.tls_cert` | string | empty | No | Controls Server cache tls cert. |
| `server.cache.tls_key` | string | empty | No | Controls Server cache tls key. |
| `server.cache.tls_skip_verify` | boolean | false | No | Controls Server cache tls skip verify. |
| `server.cache.ttl` | string | `1h` | No | Controls Server cache ttl. |
| `server.cache.type` | string | `memory` | No | Controls Server cache type. |
| `server.cache.url` | string | empty | No | Controls Server cache url. |
| `server.cache.username` | string | empty | No | Controls Server cache username. |
| `server.compliance.appi` | boolean | false | No | Controls Server compliance appi. |
| `server.compliance.ccpa` | boolean | false | No | Controls Server compliance ccpa. |
| `server.compliance.enabled` | boolean | false | No | Controls Server compliance enabled. |
| `server.compliance.fedramp` | boolean | false | No | Controls Server compliance fedramp. |
| `server.compliance.gdpr` | boolean | false | No | Controls Server compliance gdpr. |
| `server.compliance.hipaa` | boolean | false | No | Controls Server compliance hipaa. |
| `server.compliance.iso27001` | boolean | false | No | Controls Server compliance iso27001. |
| `server.compliance.lgpd` | boolean | false | No | Controls Server compliance lgpd. |
| `server.compliance.pci_dss` | boolean | false | No | Controls Server compliance pci dss. |
| `server.compliance.pdpa` | boolean | false | No | Controls Server compliance pdpa. |
| `server.compliance.pipeda` | boolean | false | No | Controls Server compliance pipeda. |
| `server.compliance.soc2` | boolean | false | No | Controls Server compliance soc2. |
| `server.compression.enabled` | boolean | true | No | Controls Server compression enabled. |
| `server.compression.level` | integer | 5 | No | Controls Server compression level. |
| `server.compression.types` | list of string | [] | No | Controls Server compression types. |
| `server.contact.abuse.email` | string | empty | No | Controls Server contact abuse email. |
| `server.contact.abuse.webhooks` | map | {} | No | Controls Server contact abuse webhooks. |
| `server.contact.admin.email` | string | empty | No | Controls Server contact admin email. |
| `server.contact.admin.webhooks` | map | {} | No | Controls Server contact admin webhooks. |
| `server.contact.antispam.ban_hours` | integer | 24 | No | Controls Server contact antispam ban hours. |
| `server.contact.antispam.blocked_email_domains` | list of string | [] | No | Controls Server contact antispam blocked email domains. |
| `server.contact.antispam.blocked_words` | list of string | [] | No | Controls Server contact antispam blocked words. |
| `server.contact.antispam.duplicate_window_hours` | integer | 24 | No | Controls Server contact antispam duplicate window hours. |
| `server.contact.antispam.global` | integer | 60 | No | Controls Server contact antispam global. |
| `server.contact.antispam.honeypot` | boolean | true | No | Controls Server contact antispam honeypot. |
| `server.contact.antispam.max_age_seconds` | integer | 43200 | No | Controls Server contact antispam max age seconds. |
| `server.contact.antispam.max_links` | integer | 10 | No | Controls Server contact antispam max links. |
| `server.contact.antispam.min_fill_seconds` | integer | 3 | No | Controls Server contact antispam min fill seconds. |
| `server.contact.antispam.per_email` | integer | 3 | No | Controls Server contact antispam per email. |
| `server.contact.antispam.per_ip` | integer | 5 | No | Controls Server contact antispam per ip. |
| `server.contact.antispam.reject_markup` | boolean | true | No | Controls Server contact antispam reject markup. |
| `server.contact.antispam.review_max_seconds` | integer | 900 | No | Controls Server contact antispam review max seconds. |
| `server.contact.antispam.review_min_seconds` | integer | 2 | No | Controls Server contact antispam review min seconds. |
| `server.contact.antispam.strikes` | integer | 3 | No | Controls Server contact antispam strikes. |
| `server.contact.antispam.window` | string | `1h` | No | Controls Server contact antispam window. |
| `server.contact.dpo.address` | string | empty | No | Controls Server contact dpo address. |
| `server.contact.dpo.email` | string | empty | No | Controls Server contact dpo email. |
| `server.contact.dpo.name` | string | empty | No | Controls Server contact dpo name. |
| `server.contact.general.email` | string | empty | No | Controls Server contact general email. |
| `server.contact.general.webhooks` | map | {} | No | Controls Server contact general webhooks. |
| `server.contact.security.email` | string | empty | No | Controls Server contact security email. |
| `server.contact.security.webhooks` | map | {} | No | Controls Server contact security webhooks. |
| `server.cors.allow_credentials` | boolean | false | No | Controls Server cors allow credentials. |
| `server.cors.allowed_origins` | list of string | [] | No | Controls Server cors allowed origins. |
| `server.cors.max_age` | integer | 600 | No | Controls Server cors max age. |
| `server.csrf.cookie_name` | string | `csrf_token` | No | Controls Server csrf cookie name. |
| `server.csrf.enabled` | boolean | true | No | Controls Server csrf enabled. |
| `server.csrf.exempt_paths` | list of string | [] | No | Controls Server csrf exempt paths. |
| `server.csrf.header_name` | string | `X-CSRF-Token` | No | Controls Server csrf header name. |
| `server.csrf.secure` | string | `auto` | No | Secure is "auto" (Secure when the request is HTTPS), "true", or "false". |
| `server.csrf.token_length` | integer | 32 | No | Controls Server csrf token length. |
| `server.daemonize` | boolean | false | Yes | Controls Server daemonize. |
| `server.database.cache.max_age` | string | `1h` | Yes | Controls Server database cache max age. |
| `server.database.cache.path` | string | empty | Yes | Controls Server database cache path. |
| `server.database.cache.sync_interval` | string | `30s` | Yes | Controls Server database cache sync interval. |
| `server.database.driver` | string | `sqlite` | Yes | Driver is "sqlite" (default, pure Go modernc.org/sqlite) or "libsql". |
| `server.database.token` | string | empty | Yes | Controls Server database token. |
| `server.database.url` | string | `{data_dir}/db/server.db` (local SQLite) | Yes | Controls Server database url. |
| `server.geoip.allow_countries` | list of string | [] | No | Controls Server geoip allow countries. |
| `server.geoip.content_restrictions` | map | {} | No | Controls Server geoip content restrictions. |
| `server.geoip.deny_countries` | list of string | [] | No | Controls Server geoip deny countries. |
| `server.geoip.presets` | map | {} | No | Controls Server geoip presets. |
| `server.geoip.tor_behavior` | string | `allow` | No | Controls Server geoip tor behavior. |
| `server.geoip.unknown_behavior` | string | `allow` | No | Controls Server geoip unknown behavior. |
| `server.healthz.root.enabled` | boolean | false | No | Controls Server healthz root enabled. |
| `server.i18n.abuse_detection.auto_alert` | boolean | false | No | AutoAlert writes the detection to the audit log so the configured alert transports can pick it up. |
| `server.i18n.abuse_detection.auto_block_ip` | boolean | false | No | AutoBlockIP adds a temporary block when a flood is detected. |
| `server.i18n.abuse_detection.enabled` | boolean | false | No | Controls Server i18n abuse detection enabled. |
| `server.i18n.abuse_detection.request_flood.block_duration` | string | empty | No | Controls Server i18n abuse detection request flood block duration. |
| `server.i18n.abuse_detection.request_flood.multiplier` | integer | 0 | No | Controls Server i18n abuse detection request flood multiplier. |
| `server.i18n.allow` | list of string | [] | No | Controls Server i18n allow. |
| `server.i18n.allowlist` | list of AllowlistEntry | [] | No | Allowlist entries bypass blocklists, rate limiting, GeoIP country blocking, and auto-blocking — never CSRF, path security, or TLS. |
| `server.i18n.apple_app_site_association.enabled` | boolean | false | No | Controls Server i18n apple app site association enabled. |
| `server.i18n.assetlinks.enabled` | boolean | false | No | Controls Server i18n assetlinks enabled. |
| `server.i18n.auto_alert` | boolean | false | No | AutoAlert writes the detection to the audit log so the configured alert transports can pick it up. |
| `server.i18n.auto_block_ip` | boolean | false | No | AutoBlockIP adds a temporary block when a flood is detected. |
| `server.i18n.available_languages` | list of string | configured | No | AvailableLanguages is the subset of embedded locales the language selector offers |
| `server.i18n.backup_complete` | boolean | false | No | Controls Server i18n backup complete. |
| `server.i18n.backup_failed` | boolean | false | No | Controls Server i18n backup failed. |
| `server.i18n.bandwidth_burst` | string | empty | No | BandwidthBurst is the burst allowance ("2 MB") passed to torrc. |
| `server.i18n.bandwidth_rate` | string | empty | No | BandwidthRate is the sustained rate ("1 MB") passed to torrc. |
| `server.i18n.base_uri_extra` | string | empty | No | Controls Server i18n base uri extra. |
| `server.i18n.base_uri_override` | string | empty | No | Controls Server i18n base uri override. |
| `server.i18n.binary` | string | empty | No | Binary is an explicit path to the `tor` executable |
| `server.i18n.block_duration` | string | empty | No | Controls Server i18n block duration. |
| `server.i18n.blocked_ips` | list of BlockedIPEntry | [] | No | BlockedIPs are permanent, config-file-only blocks |
| `server.i18n.blocklists.enabled` | boolean | false | No | Controls Server i18n blocklists enabled. |
| `server.i18n.blocklists.extra_sources` | list of BlocklistSource | [] | No | Controls Server i18n blocklists extra sources. |
| `server.i18n.bootstrap_timeout` | integer | 0 | No | BootstrapTimeout is how long to wait for Tor to reach the network, in seconds (30-600), before giving up on this start attempt. |
| `server.i18n.check_interval` | string | empty | No | Controls Server i18n check interval. |
| `server.i18n.cidr` | string | empty | No | Controls Server i18n cidr. |
| `server.i18n.circuit_timeout` | integer | 0 | No | CircuitTimeout is the per-circuit build timeout in seconds (10-300). |
| `server.i18n.clear_site_data.execution_contexts` | boolean | false | No | ExecutionContexts is opt-in only — it breaks SPA back-navigation. |
| `server.i18n.clear_site_data.on_consent_withdrawal` | boolean | false | No | Controls Server i18n clear site data on consent withdrawal. |
| `server.i18n.clear_site_data.on_token_revocation` | boolean | false | No | Controls Server i18n clear site data on token revocation. |
| `server.i18n.close_circuit_on_stream_limit` | boolean | false | No | CloseCircuitOnStreamLimit closes a circuit that exceeds the stream cap rather than silently queueing. |
| `server.i18n.coep` | string | empty | No | Controls Server i18n coep. |
| `server.i18n.connect_src_extra` | string | empty | No | Controls Server i18n connect src extra. |
| `server.i18n.connect_src_override` | string | empty | No | Controls Server i18n connect src override. |
| `server.i18n.contact_email` | string | empty | No | ContactEmail is the operator address published in the Tor variant of security.txt (AI.md PART 12 "Tor Privacy Rules") |
| `server.i18n.content` | string | empty | No | Controls Server i18n content. |
| `server.i18n.coop` | string | empty | No | Controls Server i18n coop. |
| `server.i18n.corp` | string | empty | No | Controls Server i18n corp. |
| `server.i18n.credit` | string | empty | No | Controls Server i18n credit. |
| `server.i18n.cross_domain_policies` | string | empty | No | Controls Server i18n cross domain policies. |
| `server.i18n.custom_sections` | LLMCustomSections | built-in | No | Controls Server i18n custom sections. |
| `server.i18n.database_error.check_interval` | string | empty | No | Controls Server i18n database error check interval. |
| `server.i18n.database_error.enabled` | boolean | false | No | Controls Server i18n database error enabled. |
| `server.i18n.database_error.failures` | integer | 0 | No | Controls Server i18n database error failures. |
| `server.i18n.database_error.repeat` | string | empty | No | Controls Server i18n database error repeat. |
| `server.i18n.date` | string | empty | No | Controls Server i18n date. |
| `server.i18n.default_language` | string | `en` | No | DefaultLanguage is used when a request expresses no preference, and is also the config-file source of the CLI's own output language. |
| `server.i18n.default_src_extra` | string | empty | No | Controls Server i18n default src extra. |
| `server.i18n.default_src_override` | string | empty | No | Controls Server i18n default src override. |
| `server.i18n.deny` | list of string | [] | No | Controls Server i18n deny. |
| `server.i18n.description` | string | empty | No | Controls Server i18n description. |
| `server.i18n.disk_low` | boolean | false | No | Controls Server i18n disk low. |
| `server.i18n.disk_low.check_interval` | string | empty | No | Controls Server i18n disk low check interval. |
| `server.i18n.disk_low.enabled` | boolean | false | No | Controls Server i18n disk low enabled. |
| `server.i18n.disk_low.repeat` | string | empty | No | Controls Server i18n disk low repeat. |
| `server.i18n.disk_low.threshold_percent` | number | 0 | No | Controls Server i18n disk low threshold percent. |
| `server.i18n.dns_prefetch_control` | string | empty | No | Controls Server i18n dns prefetch control. |
| `server.i18n.duration` | integer | 0 | No | Duration is the auto-dismiss time in seconds (0 = manual dismiss). |
| `server.i18n.email` | string | empty | No | Controls Server i18n email. |
| `server.i18n.email.events.backup_complete` | boolean | false | No | Controls Server i18n email events backup complete. |
| `server.i18n.email.events.backup_failed` | boolean | false | No | Controls Server i18n email events backup failed. |
| `server.i18n.email.events.disk_low` | boolean | false | No | Controls Server i18n email events disk low. |
| `server.i18n.email.events.maintenance_recovered` | boolean | false | No | Controls Server i18n email events maintenance recovered. |
| `server.i18n.email.events.scheduler_error` | boolean | false | No | Controls Server i18n email events scheduler error. |
| `server.i18n.email.events.security_alert` | boolean | false | No | Controls Server i18n email events security alert. |
| `server.i18n.email.events.shutdown` | boolean | false | No | Controls Server i18n email events shutdown. |
| `server.i18n.email.events.ssl_expiring` | boolean | false | No | Controls Server i18n email events ssl expiring. |
| `server.i18n.email.events.ssl_renewal_failed` | boolean | false | No | Controls Server i18n email events ssl renewal failed. |
| `server.i18n.email.events.ssl_renewed` | boolean | false | No | Controls Server i18n email events ssl renewed. |
| `server.i18n.email.events.startup` | boolean | false | No | Controls Server i18n email events startup. |
| `server.i18n.email.events.update_available` | boolean | false | No | Controls Server i18n email events update available. |
| `server.i18n.email.events.update_failed` | boolean | false | No | Controls Server i18n email events update failed. |
| `server.i18n.email.events.update_installed` | boolean | false | No | Controls Server i18n email events update installed. |
| `server.i18n.email.events.update_staged` | boolean | false | No | Controls Server i18n email events update staged. |
| `server.i18n.email.from.email` | string | empty | No | Controls Server i18n email from email. |
| `server.i18n.email.from.name` | string | empty | No | Controls Server i18n email from name. |
| `server.i18n.email.reply_to` | string | empty | No | ReplyTo backs the `{notification_reply_to}` template variable and the Reply-To header, per AI.md PART 17 "Default Sender" |
| `server.i18n.email.smtp.host` | string | empty | No | Controls Server i18n email smtp host. |
| `server.i18n.email.smtp.password` | string | empty | No | Controls Server i18n email smtp password. |
| `server.i18n.email.smtp.port` | integer | 0 | No | Controls Server i18n email smtp port. |
| `server.i18n.email.smtp.tls` | string | empty | No | TLS is one of auto, starttls, tls, none. |
| `server.i18n.email.smtp.username` | string | empty | No | Controls Server i18n email smtp username. |
| `server.i18n.enabled` | boolean | false | No | Controls Server i18n enabled. |
| `server.i18n.encryption_key` | string | empty | No | EncryptionKey is the canonical at-rest AES-256-GCM key, base64 (standard encoding) of 32 random bytes |
| `server.i18n.encryption_key_version` | integer | 0 | No | Controls Server i18n encryption key version. |
| `server.i18n.events.backup_complete` | boolean | false | No | Controls Server i18n events backup complete. |
| `server.i18n.events.backup_failed` | boolean | false | No | Controls Server i18n events backup failed. |
| `server.i18n.events.disk_low` | boolean | false | No | Controls Server i18n events disk low. |
| `server.i18n.events.maintenance_recovered` | boolean | false | No | Controls Server i18n events maintenance recovered. |
| `server.i18n.events.scheduler_error` | boolean | false | No | Controls Server i18n events scheduler error. |
| `server.i18n.events.security_alert` | boolean | false | No | Controls Server i18n events security alert. |
| `server.i18n.events.shutdown` | boolean | false | No | Controls Server i18n events shutdown. |
| `server.i18n.events.ssl_expiring` | boolean | false | No | Controls Server i18n events ssl expiring. |
| `server.i18n.events.ssl_renewal_failed` | boolean | false | No | Controls Server i18n events ssl renewal failed. |
| `server.i18n.events.ssl_renewed` | boolean | false | No | Controls Server i18n events ssl renewed. |
| `server.i18n.events.startup` | boolean | false | No | Controls Server i18n events startup. |
| `server.i18n.events.update_available` | boolean | false | No | Controls Server i18n events update available. |
| `server.i18n.events.update_failed` | boolean | false | No | Controls Server i18n events update failed. |
| `server.i18n.events.update_installed` | boolean | false | No | Controls Server i18n events update installed. |
| `server.i18n.events.update_staged` | boolean | false | No | Controls Server i18n events update staged. |
| `server.i18n.execution_contexts` | boolean | false | No | ExecutionContexts is opt-in only — it breaks SPA back-navigation. |
| `server.i18n.expires` | string | empty | No | Expires is the RFC 9116 Expires value |
| `server.i18n.expose` | boolean | false | No | Controls Server i18n expose. |
| `server.i18n.extra_sources` | list of BlocklistSource | [] | No | Controls Server i18n extra sources. |
| `server.i18n.failures` | integer | 0 | No | Controls Server i18n failures. |
| `server.i18n.font_src_extra` | string | empty | No | Controls Server i18n font src extra. |
| `server.i18n.font_src_override` | string | empty | No | Controls Server i18n font src override. |
| `server.i18n.form_action_extra` | string | empty | No | Controls Server i18n form action extra. |
| `server.i18n.form_action_override` | string | empty | No | Controls Server i18n form action override. |
| `server.i18n.format` | string | empty | No | Controls Server i18n format. |
| `server.i18n.frame_ancestors_extra` | string | empty | No | Controls Server i18n frame ancestors extra. |
| `server.i18n.frame_ancestors_override` | string | empty | No | Controls Server i18n frame ancestors override. |
| `server.i18n.frame_src_extra` | string | empty | No | Controls Server i18n frame src extra. |
| `server.i18n.frame_src_override` | string | empty | No | Controls Server i18n frame src override. |
| `server.i18n.from.email` | string | empty | No | Controls Server i18n from email. |
| `server.i18n.from.name` | string | empty | No | Controls Server i18n from name. |
| `server.i18n.honor_dnt` | boolean | false | No | Controls Server i18n honor dnt. |
| `server.i18n.honor_sec_gpc` | boolean | false | No | Controls Server i18n honor sec gpc. |
| `server.i18n.host` | string | empty | No | Controls Server i18n host. |
| `server.i18n.id` | string | empty | No | Controls Server i18n id. |
| `server.i18n.img_src_extra` | string | empty | No | Controls Server i18n img src extra. |
| `server.i18n.img_src_override` | string | empty | No | Controls Server i18n img src override. |
| `server.i18n.inbound_length` | integer | 0 | No | InboundLength is the inbound tunnel hop count (0-7). |
| `server.i18n.inbound_quantity` | integer | 0 | No | InboundQuantity is the number of parallel inbound tunnels (1-16). |
| `server.i18n.include_endpoints` | boolean | false | No | Controls Server i18n include endpoints. |
| `server.i18n.include_schemas` | boolean | false | No | Controls Server i18n include schemas. |
| `server.i18n.include_subdomains` | boolean | false | No | Controls Server i18n include subdomains. |
| `server.i18n.keyservers` | list of string | [] | No | Keyservers receive the project's PGP public key on generate/rotate. |
| `server.i18n.maintenance_recovered` | boolean | false | No | Controls Server i18n maintenance recovered. |
| `server.i18n.manifest_src_extra` | string | empty | No | Controls Server i18n manifest src extra. |
| `server.i18n.manifest_src_override` | string | empty | No | Controls Server i18n manifest src override. |
| `server.i18n.max_age_seconds` | integer | 0 | No | Controls Server i18n max age seconds. |
| `server.i18n.max_circuits` | integer | 0 | No | MaxCircuits caps concurrent circuits (1-128). |
| `server.i18n.max_monthly_bandwidth` | string | empty | No | MaxMonthlyBandwidth is the accounting cap ("100 GB") |
| `server.i18n.max_streams_per_circuit` | integer | 0 | No | MaxStreamsPerCircuit caps streams multiplexed onto one circuit (10-500). |
| `server.i18n.media_src_extra` | string | empty | No | Controls Server i18n media src extra. |
| `server.i18n.media_src_override` | string | empty | No | Controls Server i18n media src override. |
| `server.i18n.mode` | string | empty | No | Mode is enforce / report-only. |
| `server.i18n.mta_sts.enabled` | boolean | false | No | Controls Server i18n mta sts enabled. |
| `server.i18n.multiplier` | integer | 0 | No | Controls Server i18n multiplier. |
| `server.i18n.name` | string | empty | No | Controls Server i18n name. |
| `server.i18n.nel.enabled` | boolean | false | No | Controls Server i18n nel enabled. |
| `server.i18n.nel.include_subdomains` | boolean | false | No | Controls Server i18n nel include subdomains. |
| `server.i18n.nel.max_age_seconds` | integer | 0 | No | Controls Server i18n nel max age seconds. |
| `server.i18n.nel.sample_rate` | number | 0 | No | Controls Server i18n nel sample rate. |
| `server.i18n.num_intro_points` | integer | 0 | No | NumIntroPoints is the number of introduction points for the v3 hidden service descriptor (3-10). |
| `server.i18n.object_src_extra` | string | empty | No | Controls Server i18n object src extra. |
| `server.i18n.object_src_override` | string | empty | No | Controls Server i18n object src override. |
| `server.i18n.on_consent_withdrawal` | boolean | false | No | Controls Server i18n on consent withdrawal. |
| `server.i18n.on_token_revocation` | boolean | false | No | Controls Server i18n on token revocation. |
| `server.i18n.openid_configuration.enabled` | boolean | false | No | Controls Server i18n openid configuration enabled. |
| `server.i18n.origin_agent_cluster` | boolean | false | No | Controls Server i18n origin agent cluster. |
| `server.i18n.outbound_length` | integer | 0 | No | OutboundLength is the outbound tunnel hop count (0-7). |
| `server.i18n.outbound_quantity` | integer | 0 | No | OutboundQuantity is the number of parallel outbound tunnels (1-16). |
| `server.i18n.password` | string | empty | No | Controls Server i18n password. |
| `server.i18n.policy` | string | empty | No | Policy is the disclosure-policy body rendered at /server/security/policy |
| `server.i18n.port` | integer | 0 | No | Controls Server i18n port. |
| `server.i18n.position` | string | empty | No | Position is one of top-right, top-left, bottom-right, bottom-left. |
| `server.i18n.preferred_languages` | string | empty | No | PreferredLanguages is the RFC 9116 Preferred-Languages value. |
| `server.i18n.preload` | boolean | false | No | Controls Server i18n preload. |
| `server.i18n.publish_pgp_key` | boolean | false | No | PublishPGPKey controls whether security.txt advertises the `Encryption:` line and whether /.well-known/pgp-key.asc serves. |
| `server.i18n.rate_limit_per_ip_burst` | integer | 0 | No | Controls Server i18n rate limit per ip burst. |
| `server.i18n.rate_limit_per_minute` | integer | 0 | No | Controls Server i18n rate limit per minute. |
| `server.i18n.repeat` | string | empty | No | Controls Server i18n repeat. |
| `server.i18n.reply_to` | string | empty | No | ReplyTo backs the `{notification_reply_to}` template variable and the Reply-To header, per AI.md PART 17 "Default Sender" |
| `server.i18n.report_url` | string | empty | No | ReportURL is the primary reporting channel: the repository's private vulnerability reporting form |
| `server.i18n.reports.retention_days` | integer | 0 | No | Controls Server i18n reports retention days. |
| `server.i18n.reports_enabled` | boolean | false | No | Controls Server i18n reports enabled. |
| `server.i18n.reports_sample_rate` | number | 0 | No | Controls Server i18n reports sample rate. |
| `server.i18n.request_flood.block_duration` | string | empty | No | Controls Server i18n request flood block duration. |
| `server.i18n.request_flood.multiplier` | integer | 0 | No | Controls Server i18n request flood multiplier. |
| `server.i18n.retention_days` | integer | 0 | No | Controls Server i18n retention days. |
| `server.i18n.safe_logging` | boolean | false | No | SafeLogging keeps sensitive strings out of Tor's own log |
| `server.i18n.sam_address` | string | empty | No | SAMAddress is the SAMv3 bridge endpoint used by the external-router provider (Model B). |
| `server.i18n.sample_rate` | number | 0 | No | Controls Server i18n sample rate. |
| `server.i18n.scheduler_error` | boolean | false | No | Controls Server i18n scheduler error. |
| `server.i18n.script_src_extra` | string | empty | No | Controls Server i18n script src extra. |
| `server.i18n.script_src_override` | string | empty | No | Controls Server i18n script src override. |
| `server.i18n.sec_fetch_validation` | boolean | false | No | Controls Server i18n sec fetch validation. |
| `server.i18n.security_alert` | boolean | false | No | Controls Server i18n security alert. |
| `server.i18n.server_timing_in_debug_only` | boolean | false | No | Controls Server i18n server timing in debug only. |
| `server.i18n.severity` | string | empty | No | Controls Server i18n severity. |
| `server.i18n.shutdown` | boolean | false | No | Controls Server i18n shutdown. |
| `server.i18n.signature_type` | integer | 0 | No | SignatureType is the destination key signature type (7 = EdDSA-SHA512-Ed25519). |
| `server.i18n.smtp.host` | string | empty | No | Controls Server i18n smtp host. |
| `server.i18n.smtp.password` | string | empty | No | Controls Server i18n smtp password. |
| `server.i18n.smtp.port` | integer | 0 | No | Controls Server i18n smtp port. |
| `server.i18n.smtp.tls` | string | empty | No | TLS is one of auto, starttls, tls, none. |
| `server.i18n.smtp.username` | string | empty | No | Controls Server i18n smtp username. |
| `server.i18n.ssl_expiring` | boolean | false | No | Controls Server i18n ssl expiring. |
| `server.i18n.ssl_renewal_failed` | boolean | false | No | Controls Server i18n ssl renewal failed. |
| `server.i18n.ssl_renewed` | boolean | false | No | Controls Server i18n ssl renewed. |
| `server.i18n.startup` | boolean | false | No | Controls Server i18n startup. |
| `server.i18n.startup_timeout` | integer | 0 | No | StartupTimeout bounds Tor's control-port startup wait, in seconds (10-300). |
| `server.i18n.style_src_extra` | string | empty | No | Controls Server i18n style src extra. |
| `server.i18n.style_src_override` | string | empty | No | Controls Server i18n style src override. |
| `server.i18n.thanks` | list of SecurityThanks | [] | No | Thanks lists researchers who opted into credit, rendered at /server/security/thanks. |
| `server.i18n.threshold_percent` | number | 0 | No | Controls Server i18n threshold percent. |
| `server.i18n.title` | string | empty | No | Controls Server i18n title. |
| `server.i18n.tls` | string | empty | No | TLS is one of auto, starttls, tls, none. |
| `server.i18n.type` | string | empty | No | Controls Server i18n type. |
| `server.i18n.unsupported_behavior` | integer | 0 | No | UnsupportedBehavior is fixed at 404 by the Well-Known Namespace Contract ("Unknown entries never redirect"); the key exists so the rendered server.… |
| `server.i18n.update_available` | boolean | false | No | Controls Server i18n update available. |
| `server.i18n.update_failed` | boolean | false | No | Controls Server i18n update failed. |
| `server.i18n.update_installed` | boolean | false | No | Controls Server i18n update installed. |
| `server.i18n.update_staged` | boolean | false | No | Controls Server i18n update staged. |
| `server.i18n.url` | string | empty | No | Controls Server i18n url. |
| `server.i18n.use_network` | boolean | false | No | UseNetwork makes the server build an outbound SOCKS dialer through its own Tor instance |
| `server.i18n.username` | string | empty | No | Controls Server i18n username. |
| `server.i18n.virtual_port` | integer | 0 | No | VirtualPort is the port the .onion address is published on |
| `server.i18n.warning_duration` | integer | 0 | No | Controls Server i18n warning duration. |
| `server.i18n.webfinger.enabled` | boolean | false | No | Controls Server i18n webfinger enabled. |
| `server.i18n.webui.duration` | integer | 0 | No | Duration is the auto-dismiss time in seconds (0 = manual dismiss). |
| `server.i18n.webui.position` | string | empty | No | Position is one of top-right, top-left, bottom-right, bottom-left. |
| `server.i18n.webui.warning_duration` | integer | 0 | No | Controls Server i18n webui warning duration. |
| `server.i18n.worker_src_extra` | string | empty | No | Controls Server i18n worker src extra. |
| `server.i18n.worker_src_override` | string | empty | No | Controls Server i18n worker src override. |
| `server.i18n.year` | integer | 0 | No | Controls Server i18n year. |
| `server.i2p.binary` | string | `` | Subsystem | Binary is an explicit path to `i2pd` |
| `server.i2p.bootstrap_timeout` | integer | 300 | Subsystem | BootstrapTimeout is how long to wait for the eepsite destination to become ready, in seconds (30-600). |
| `server.i2p.enabled` | boolean | false | Subsystem | Enabled is the opt-in switch |
| `server.i2p.expose` | boolean | false | Subsystem | Controls Server i2p expose. |
| `server.i2p.inbound_length` | integer | 3 | Subsystem | InboundLength is the inbound tunnel hop count (0-7). |
| `server.i2p.inbound_quantity` | integer | 5 | Subsystem | InboundQuantity is the number of parallel inbound tunnels (1-16). |
| `server.i2p.outbound_length` | integer | 3 | Subsystem | OutboundLength is the outbound tunnel hop count (0-7). |
| `server.i2p.outbound_quantity` | integer | 5 | Subsystem | OutboundQuantity is the number of parallel outbound tunnels (1-16). |
| `server.i2p.sam_address` | string | `127.0.0.1:7656` | Subsystem | SAMAddress is the SAMv3 bridge endpoint used by the external-router provider (Model B). |
| `server.i2p.signature_type` | integer | 7 | Subsystem | SignatureType is the destination key signature type (7 = EdDSA-SHA512-Ed25519). |
| `server.i2p.virtual_port` | integer | 80 | Subsystem | VirtualPort is the port the .b32.i2p address is published on. |
| `server.limits.idle_timeout` | string | `120s` | No | Controls Server limits idle timeout. |
| `server.limits.max_active_requests` | integer | configured | No | Controls Server limits max active requests. |
| `server.limits.max_body_size` | string | `10MB` | No | Controls Server limits max body size. |
| `server.limits.read_timeout` | string | `30s` | No | Controls Server limits read timeout. |
| `server.limits.write_timeout` | string | `30s` | No | Controls Server limits write timeout. |
| `server.logs.access.compress` | boolean | false | No | Controls Server logs access compress. |
| `server.logs.access.custom` | string | empty | No | Controls Server logs access custom. |
| `server.logs.access.enabled` | boolean | false | No | Controls Server logs access enabled. |
| `server.logs.access.filename` | string | empty | No | Controls Server logs access filename. |
| `server.logs.access.format` | string | `apache` | No | Controls Server logs access format. |
| `server.logs.access.group` | string | empty | No | Controls Server logs access group. |
| `server.logs.access.keep` | string | empty | No | Controls Server logs access keep. |
| `server.logs.access.rotate` | string | `monthly` | No | Controls Server logs access rotate. |
| `server.logs.audit.compress` | boolean | false | No | Controls Server logs audit compress. |
| `server.logs.audit.custom` | string | empty | No | Controls Server logs audit custom. |
| `server.logs.audit.enabled` | boolean | configured | No | Controls Server logs audit enabled. |
| `server.logs.audit.filename` | string | empty | No | Controls Server logs audit filename. |
| `server.logs.audit.format` | string | `json` | No | Controls Server logs audit format. |
| `server.logs.audit.group` | string | empty | No | Controls Server logs audit group. |
| `server.logs.audit.keep` | string | empty | No | Controls Server logs audit keep. |
| `server.logs.audit.rotate` | string | `daily` | No | Controls Server logs audit rotate. |
| `server.logs.debug.compress` | boolean | false | No | Controls Server logs debug compress. |
| `server.logs.debug.custom` | string | empty | No | Controls Server logs debug custom. |
| `server.logs.debug.enabled` | boolean | configured | No | Controls Server logs debug enabled. |
| `server.logs.debug.filename` | string | empty | No | Controls Server logs debug filename. |
| `server.logs.debug.format` | string | `text` | No | Controls Server logs debug format. |
| `server.logs.debug.group` | string | empty | No | Controls Server logs debug group. |
| `server.logs.debug.keep` | string | empty | No | Controls Server logs debug keep. |
| `server.logs.debug.rotate` | string | empty | No | Controls Server logs debug rotate. |
| `server.logs.defaults.custom` | string | empty | No | Controls Server logs defaults custom. |
| `server.logs.defaults.keep` | string | `none` | No | Controls Server logs defaults keep. |
| `server.logs.defaults.rotate` | string | `weekly,50MB` | No | Controls Server logs defaults rotate. |
| `server.logs.error.compress` | boolean | false | No | Controls Server logs error compress. |
| `server.logs.error.custom` | string | empty | No | Controls Server logs error custom. |
| `server.logs.error.enabled` | boolean | false | No | Controls Server logs error enabled. |
| `server.logs.error.filename` | string | empty | No | Controls Server logs error filename. |
| `server.logs.error.format` | string | `text` | No | Controls Server logs error format. |
| `server.logs.error.group` | string | empty | No | Controls Server logs error group. |
| `server.logs.error.keep` | string | empty | No | Controls Server logs error keep. |
| `server.logs.error.rotate` | string | empty | No | Controls Server logs error rotate. |
| `server.logs.level` | string | `` | No | Controls Server logs level. |
| `server.logs.remote.loki.auth.bearer_token` | string | empty | No | Controls Server logs remote loki auth bearer token. |
| `server.logs.remote.loki.auth.password` | string | empty | No | Controls Server logs remote loki auth password. |
| `server.logs.remote.loki.auth.type` | string | `none` | No | Controls Server logs remote loki auth type. |
| `server.logs.remote.loki.auth.username` | string | empty | No | Controls Server logs remote loki auth username. |
| `server.logs.remote.loki.batch_size` | integer | 1000 | No | Controls Server logs remote loki batch size. |
| `server.logs.remote.loki.enabled` | boolean | false | No | Controls Server logs remote loki enabled. |
| `server.logs.remote.loki.flush_interval` | string | `1s` | No | Controls Server logs remote loki flush interval. |
| `server.logs.remote.loki.forward_debug` | boolean | false | No | Controls Server logs remote loki forward debug. |
| `server.logs.remote.loki.labels.environment` | string | empty | No | Controls Server logs remote loki labels environment. |
| `server.logs.remote.loki.labels.service` | string | configured | No | Controls Server logs remote loki labels service. |
| `server.logs.remote.loki.push_url` | string | empty | No | Controls Server logs remote loki push url. |
| `server.logs.remote.loki.queue_capacity` | integer | 10000 | No | Controls Server logs remote loki queue capacity. |
| `server.logs.remote.loki.tenant_id` | string | empty | No | Controls Server logs remote loki tenant id. |
| `server.logs.remote.syslog.address` | string | empty | No | Controls Server logs remote syslog address. |
| `server.logs.remote.syslog.app_name` | string | configured | No | Controls Server logs remote syslog app name. |
| `server.logs.remote.syslog.enabled` | boolean | false | No | Controls Server logs remote syslog enabled. |
| `server.logs.remote.syslog.facility` | string | `user` | No | Controls Server logs remote syslog facility. |
| `server.logs.remote.syslog.forward_debug` | boolean | false | No | Controls Server logs remote syslog forward debug. |
| `server.logs.remote.syslog.tls.ca_file` | string | empty | No | Controls Server logs remote syslog tls ca file. |
| `server.logs.remote.syslog.tls.client_cert_file` | string | empty | No | Controls Server logs remote syslog tls client cert file. |
| `server.logs.remote.syslog.tls.client_key_file` | string | empty | No | Controls Server logs remote syslog tls client key file. |
| `server.logs.remote.syslog.tls.verify_peer` | boolean | configured | No | Controls Server logs remote syslog tls verify peer. |
| `server.logs.remote.syslog.transport` | string | `udp` | No | Controls Server logs remote syslog transport. |
| `server.logs.security.compress` | boolean | false | No | Controls Server logs security compress. |
| `server.logs.security.custom` | string | empty | No | Controls Server logs security custom. |
| `server.logs.security.enabled` | boolean | false | No | Controls Server logs security enabled. |
| `server.logs.security.filename` | string | empty | No | Controls Server logs security filename. |
| `server.logs.security.format` | string | `fail2ban` | No | Controls Server logs security format. |
| `server.logs.security.group` | string | empty | No | Controls Server logs security group. |
| `server.logs.security.keep` | string | empty | No | Controls Server logs security keep. |
| `server.logs.security.rotate` | string | empty | No | Controls Server logs security rotate. |
| `server.logs.server.compress` | boolean | false | No | Controls Server logs server compress. |
| `server.logs.server.custom` | string | empty | No | Controls Server logs server custom. |
| `server.logs.server.enabled` | boolean | false | No | Controls Server logs server enabled. |
| `server.logs.server.filename` | string | empty | No | Controls Server logs server filename. |
| `server.logs.server.format` | string | `text` | No | Controls Server logs server format. |
| `server.logs.server.group` | string | empty | No | Controls Server logs server group. |
| `server.logs.server.keep` | string | empty | No | Controls Server logs server keep. |
| `server.logs.server.rotate` | string | empty | No | Controls Server logs server rotate. |
| `server.maintenance.cleanup.disk_threshold` | integer | 90 | No | Controls Server maintenance cleanup disk threshold. |
| `server.maintenance.cleanup.log_retention_days` | integer | 7 | No | Controls Server maintenance cleanup log retention days. |
| `server.maintenance.notify.on_enter` | boolean | true | No | Controls Server maintenance notify on enter. |
| `server.maintenance.notify.on_exit` | boolean | true | No | Controls Server maintenance notify on exit. |
| `server.maintenance.self_healing.max_attempts` | integer | 0 | No | Controls Server maintenance self healing max attempts. |
| `server.maintenance.self_healing.retry_interval` | string | `30s` | No | Controls Server maintenance self healing retry interval. |
| `server.metrics.auth.allow_unauthenticated` | boolean | false | No | Controls Server metrics auth allow unauthenticated. |
| `server.metrics.auth.tokens.grafana` | string | generated at first start | No | Controls Server metrics auth tokens grafana. |
| `server.metrics.auth.tokens.loki` | string | generated at first start | No | Controls Server metrics auth tokens loki. |
| `server.metrics.auth.tokens.prometheus` | string | generated at first start | No | Controls Server metrics auth tokens prometheus. |
| `server.metrics.duration_buckets` | list of number | [] | No | Controls Server metrics duration buckets. |
| `server.metrics.enabled` | boolean | true | No | Controls Server metrics enabled. |
| `server.metrics.include_runtime` | boolean | true | No | IncludeRuntime toggles the go_* Go-runtime metrics. |
| `server.metrics.include_system` | boolean | true | No | IncludeSystem toggles the gopsutil-backed system_* metrics (CPU, memory, disk). |
| `server.metrics.root.enabled` | boolean | true | No | Controls Server metrics root enabled. |
| `server.metrics.size_buckets` | list of number | [] | No | Controls Server metrics size buckets. |
| `server.mode` | string | `production` | No | Mode is the persisted operational mode, overridden by MODE and --mode. |
| `server.notifications.database_error.check_interval` | string | `1m` | No | Controls Server notifications database error check interval. |
| `server.notifications.database_error.enabled` | boolean | true | No | Controls Server notifications database error enabled. |
| `server.notifications.database_error.failures` | integer | 3 | No | Controls Server notifications database error failures. |
| `server.notifications.database_error.repeat` | string | `24h` | No | Controls Server notifications database error repeat. |
| `server.notifications.disk_low.check_interval` | string | `5m` | No | Controls Server notifications disk low check interval. |
| `server.notifications.disk_low.enabled` | boolean | true | No | Controls Server notifications disk low enabled. |
| `server.notifications.disk_low.repeat` | string | `24h` | No | Controls Server notifications disk low repeat. |
| `server.notifications.disk_low.threshold_percent` | number | 85 | No | Controls Server notifications disk low threshold percent. |
| `server.notifications.email.events.backup_complete` | boolean | false | No | Controls Server notifications email events backup complete. |
| `server.notifications.email.events.backup_failed` | boolean | true | No | Controls Server notifications email events backup failed. |
| `server.notifications.email.events.disk_low` | boolean | false | No | Controls Server notifications email events disk low. |
| `server.notifications.email.events.maintenance_recovered` | boolean | false | No | Controls Server notifications email events maintenance recovered. |
| `server.notifications.email.events.scheduler_error` | boolean | true | No | Controls Server notifications email events scheduler error. |
| `server.notifications.email.events.security_alert` | boolean | true | No | Controls Server notifications email events security alert. |
| `server.notifications.email.events.shutdown` | boolean | false | No | Controls Server notifications email events shutdown. |
| `server.notifications.email.events.ssl_expiring` | boolean | true | No | Controls Server notifications email events ssl expiring. |
| `server.notifications.email.events.ssl_renewal_failed` | boolean | true | No | Controls Server notifications email events ssl renewal failed. |
| `server.notifications.email.events.ssl_renewed` | boolean | false | No | Controls Server notifications email events ssl renewed. |
| `server.notifications.email.events.startup` | boolean | false | No | Controls Server notifications email events startup. |
| `server.notifications.email.events.update_available` | boolean | false | No | Controls Server notifications email events update available. |
| `server.notifications.email.events.update_failed` | boolean | true | No | Controls Server notifications email events update failed. |
| `server.notifications.email.events.update_installed` | boolean | true | No | Controls Server notifications email events update installed. |
| `server.notifications.email.events.update_staged` | boolean | true | No | Controls Server notifications email events update staged. |
| `server.notifications.email.from.email` | string | empty | No | Controls Server notifications email from email. |
| `server.notifications.email.from.name` | string | empty | No | Controls Server notifications email from name. |
| `server.notifications.email.reply_to` | string | empty | No | ReplyTo backs the `{notification_reply_to}` template variable and the Reply-To header, per AI.md PART 17 "Default Sender" |
| `server.notifications.email.smtp.host` | string | `` | No | Controls Server notifications email smtp host. |
| `server.notifications.email.smtp.password` | string | empty | No | Controls Server notifications email smtp password. |
| `server.notifications.email.smtp.port` | integer | 587 | No | Controls Server notifications email smtp port. |
| `server.notifications.email.smtp.tls` | string | configured | No | TLS is one of auto, starttls, tls, none. |
| `server.notifications.email.smtp.username` | string | empty | No | Controls Server notifications email smtp username. |
| `server.notifications.webui.duration` | integer | 3 | No | Duration is the auto-dismiss time in seconds (0 = manual dismiss). |
| `server.notifications.webui.position` | string | `top-right` | No | Position is one of top-right, top-left, bottom-right, bottom-left. |
| `server.notifications.webui.warning_duration` | integer | 5 | No | Controls Server notifications webui warning duration. |
| `server.pages.contact.captcha` | string | `simple` | No | Controls Server pages contact captcha. |
| `server.pages.contact.captcha_secret_key` | string | `` | No | Controls Server pages contact captcha secret key. |
| `server.pages.contact.captcha_site_key` | string | `` | No | Controls Server pages contact captcha site key. |
| `server.pages.contact.enabled` | boolean | true | No | Controls Server pages contact enabled. |
| `server.pages.contact.success_message` | string | `Thank you for your message. We'll respond soon.` | No | Controls Server pages contact success message. |
| `server.pages.help.mcp` | string | configured | No | Controls Server pages help mcp. |
| `server.pidfile` | boolean | true | Yes | Controls Server pidfile. |
| `server.port` | string | `8090` | Yes | Controls Server port. |
| `server.privacy.consent.buttons.accept` | string | `Accept` | No | Controls Server privacy consent buttons accept. |
| `server.privacy.consent.buttons.decline` | string | `Decline` | No | Controls Server privacy consent buttons decline. |
| `server.privacy.consent.message` | string | `In accordance with the EU GDPR law this message is being displayed. We use cookies for essential site functionality and, with your consent, for preferences and analytics. Your data is stored on our servers and is never sold.` | No | Controls Server privacy consent message. |
| `server.privacy.consent.message_if_sold` | string | `In accordance with the EU GDPR law this message is being displayed. We use cookies for essential site functionality and, with your consent, for preferences and analytics. Your data may be shared with or sold to third parties as described in our Privacy Policy.` | No | Controls Server privacy consent message if sold. |
| `server.privacy.consent.policy.text` | string | `Privacy Policy` | No | Controls Server privacy consent policy text. |
| `server.privacy.consent.policy.url` | string | `/server/privacy` | No | Controls Server privacy consent policy url. |
| `server.privacy.consent.policy.version` | string | `1` | No | Controls Server privacy consent policy version. |
| `server.privacy.consent.preferences_text` | string | `Manage Preferences` | No | Controls Server privacy consent preferences text. |
| `server.privacy.consent.show_preferences` | boolean | true | No | Controls Server privacy consent show preferences. |
| `server.privacy.consent.show_until_acknowledged` | boolean | true | No | Controls Server privacy consent show until acknowledged. |
| `server.privacy.cookies.analytics.description` | string | `Help us understand how visitors use our site to improve the experience.` | No | Controls Server privacy cookies analytics description. |
| `server.privacy.cookies.analytics.description_suffix_not_sold` | string | `Analytics data is anonymized and never sold.` | No | Controls Server privacy cookies analytics description suffix not sold. |
| `server.privacy.cookies.analytics.description_suffix_sold` | string | `Analytics data may be shared with third parties.` | No | Controls Server privacy cookies analytics description suffix sold. |
| `server.privacy.cookies.analytics.enabled` | boolean | true | No | Controls Server privacy cookies analytics enabled. |
| `server.privacy.cookies.essential.description` | string | `Required for the site to function. Includes the owner cookie, security tokens (CSRF) and the consent cookie itself. The theme and language preferences are NOT essential: they are the separate consent-controlled category below. These cookies are strictly necessary and cannot be disabled.` | No | Controls Server privacy cookies essential description. |
| `server.privacy.cookies.essential.description_suffix_not_sold` | string | empty | No | Controls Server privacy cookies essential description suffix not sold. |
| `server.privacy.cookies.essential.description_suffix_sold` | string | empty | No | Controls Server privacy cookies essential description suffix sold. |
| `server.privacy.cookies.essential.enabled` | boolean | true | No | Controls Server privacy cookies essential enabled. |
| `server.privacy.cookies.preferences.description` | string | `Remember your settings such as theme (dark/light), language, and UI preferences. Without it nothing is saved and the defaults apply on each visit.` | No | Controls Server privacy cookies preferences description. |
| `server.privacy.cookies.preferences.description_suffix_not_sold` | string | empty | No | Controls Server privacy cookies preferences description suffix not sold. |
| `server.privacy.cookies.preferences.description_suffix_sold` | string | empty | No | Controls Server privacy cookies preferences description suffix sold. |
| `server.privacy.cookies.preferences.enabled` | boolean | true | No | Controls Server privacy cookies preferences enabled. |
| `server.privacy.data.sharing` | list of PrivacyDataShare | [] | No | Controls Server privacy data sharing. |
| `server.privacy.data.sold` | boolean | false | No | Controls Server privacy data sold. |
| `server.privacy.data.stored_on_server` | boolean | true | No | Controls Server privacy data stored on server. |
| `server.privacy.hash_report_ips` | boolean | true | No | Controls Server privacy hash report ips. |
| `server.privacy.retention.deletion_available` | boolean | true | No | Controls Server privacy retention deletion available. |
| `server.privacy.retention.export_available` | boolean | true | No | Controls Server privacy retention export available. |
| `server.privacy.third_party.services` | list of PrivacyThirdPartyService | [] | No | Controls Server privacy third party services. |
| `server.rate_limit.auth_failures.requests` | integer | 5 | No | Controls Server rate limit auth failures requests. |
| `server.rate_limit.auth_failures.window` | integer | 900 | No | Controls Server rate limit auth failures window. |
| `server.rate_limit.global_burst` | integer | 240 | No | Controls Server rate limit global burst. |
| `server.rate_limit.health.requests` | integer | 120 | No | Controls Server rate limit health requests. |
| `server.rate_limit.health.window` | integer | 60 | No | Controls Server rate limit health window. |
| `server.rate_limit.read.requests` | integer | 120 | No | Controls Server rate limit read requests. |
| `server.rate_limit.read.window` | integer | 60 | No | Controls Server rate limit read window. |
| `server.rate_limit.strict.requests` | integer | 10 | No | Controls Server rate limit strict requests. |
| `server.rate_limit.strict.window` | integer | 900 | No | Controls Server rate limit strict window. |
| `server.rate_limit.write.requests` | integer | 10 | No | Controls Server rate limit write requests. |
| `server.rate_limit.write.window` | integer | 60 | No | Controls Server rate limit write window. |
| `server.restore.max_archive_size` | string | `1G` | No | Controls Server restore max archive size. |
| `server.restore.max_expanded_size` | string | `4G` | No | Controls Server restore max expanded size. |
| `server.restore.max_file_size` | string | `512M` | No | Controls Server restore max file size. |
| `server.restore.max_files` | integer | 10000 | No | Controls Server restore max files. |
| `server.restore.max_ratio` | integer | 100 | No | Controls Server restore max ratio. |
| `server.scheduler.catch_up_window` | string | `1h` | No | Controls Server scheduler catch up window. |
| `server.scheduler.tasks` | map | {} | No | Controls Server scheduler tasks. |
| `server.scheduler.timezone` | string | `America/New_York` | No | Controls Server scheduler timezone. |
| `server.security.abuse_detection.auto_alert` | boolean | true | No | AutoAlert writes the detection to the audit log so the configured alert transports can pick it up. |
| `server.security.abuse_detection.auto_block_ip` | boolean | true | No | AutoBlockIP adds a temporary block when a flood is detected. |
| `server.security.abuse_detection.enabled` | boolean | true | No | Controls Server security abuse detection enabled. |
| `server.security.abuse_detection.request_flood.block_duration` | string | `1h` | No | Controls Server security abuse detection request flood block duration. |
| `server.security.abuse_detection.request_flood.multiplier` | integer | 10 | No | Controls Server security abuse detection request flood multiplier. |
| `server.security.allowlist` | list of AllowlistEntry | [] | No | Allowlist entries bypass blocklists, rate limiting, GeoIP country blocking, and auto-blocking — never CSRF, path security, or TLS. |
| `server.security.blocked_ips` | list of BlockedIPEntry | [] | No | BlockedIPs are permanent, config-file-only blocks |
| `server.security.blocklists.enabled` | boolean | true | No | Controls Server security blocklists enabled. |
| `server.security.blocklists.extra_sources` | list of BlocklistSource | [] | No | Controls Server security blocklists extra sources. |
| `server.security.encryption_key` | string | generated at first start | No | EncryptionKey is the canonical at-rest AES-256-GCM key, base64 (standard encoding) of 32 random bytes |
| `server.security.encryption_key_version` | integer | 0 | No | Controls Server security encryption key version. |
| `server.security.reports.retention_days` | integer | 365 | No | Controls Server security reports retention days. |
| `server.seo.author` | string | empty | No | Controls Server seo author. |
| `server.seo.canonical` | string | empty | No | Controls Server seo canonical. |
| `server.seo.feed.max_items` | integer | 50 | No | Controls Server seo feed max items. |
| `server.seo.feed.title` | string | empty | No | Controls Server seo feed title. |
| `server.seo.keywords` | list of string | [] | No | Controls Server seo keywords. |
| `server.seo.meta_tags` | map | {} | No | Controls Server seo meta tags. |
| `server.seo.noindex` | boolean | false | No | Controls Server seo noindex. |
| `server.seo.og_image` | string | embedded default | No | Controls Server seo og image. |
| `server.seo.opengraph.enabled` | boolean | true | No | Controls Server seo opengraph enabled. |
| `server.seo.opengraph.site_name` | string | empty | No | Controls Server seo opengraph site name. |
| `server.seo.opengraph.type` | string | `website` | No | Controls Server seo opengraph type. |
| `server.seo.sitemap.include_images` | boolean | false | No | Controls Server seo sitemap include images. |
| `server.seo.sitemap.max_urls` | integer | 50000 | No | Controls Server seo sitemap max urls. |
| `server.seo.title_separator` | string | ` - ` | No | Controls Server seo title separator. |
| `server.seo.twitter.card` | string | `summary_large_image` | No | Controls Server seo twitter card. |
| `server.seo.twitter.creator` | string | empty | No | Controls Server seo twitter creator. |
| `server.seo.twitter.enabled` | boolean | true | No | Controls Server seo twitter enabled. |
| `server.seo.twitter_handle` | string | empty | No | Controls Server seo twitter handle. |
| `server.seo.verification.baidu` | string | empty | No | Controls Server seo verification baidu. |
| `server.seo.verification.bing` | string | empty | No | Controls Server seo verification bing. |
| `server.seo.verification.custom` | list of SEOCustomMetaTag | [] | No | Controls Server seo verification custom. |
| `server.seo.verification.facebook` | string | empty | No | Controls Server seo verification facebook. |
| `server.seo.verification.google` | string | empty | No | Controls Server seo verification google. |
| `server.seo.verification.pinterest` | string | empty | No | Controls Server seo verification pinterest. |
| `server.seo.verification.yandex` | string | empty | No | Controls Server seo verification yandex. |
| `server.ssl.cert` | string | empty | Yes | Controls Server ssl cert. |
| `server.ssl.enabled` | boolean | false | Yes | Enabled turns on HTTPS/ACME certificate handling for the resolved FQDN |
| `server.ssl.key` | string | empty | Yes | Controls Server ssl key. |
| `server.ssl.letsencrypt.challenge` | string | `http-01` | No | Controls Server ssl letsencrypt challenge. |
| `server.ssl.letsencrypt.dns_credentials` | map | {} | No | DNSCredentials maps lego environment variable names to encrypted values. |
| `server.ssl.letsencrypt.dns_provider` | string | empty | No | DNSProvider is a lego provider name, such as cloudflare or route53. |
| `server.ssl.letsencrypt.domains` | list of string | resolved FQDN + DOMAIN values | No | Controls Server ssl letsencrypt domains. |
| `server.ssl.letsencrypt.email` | string | empty | No | Controls Server ssl letsencrypt email. |
| `server.ssl.letsencrypt.enabled` | boolean | false | No | Controls Server ssl letsencrypt enabled. |
| `server.ssl.letsencrypt.staging` | boolean | false | No | Controls Server ssl letsencrypt staging. |
| `server.ssl.min_version` | string | `TLS1.2` | Yes | Controls Server ssl min version. |
| `server.token` | string | generated at first start | No | Token is the global operator token (adm_ prefix) |
| `server.tokens.cookie_max_age` | string | `1y` | No | Controls Server tokens cookie max age. |
| `server.tokens.idle_purge_days` | integer | 0 | No | Controls Server tokens idle purge days. |
| `server.tokens.max_linked` | integer | 25 | No | Controls Server tokens max linked. |
| `server.tor.bandwidth_burst` | string | `2 MB` | Subsystem | BandwidthBurst is the burst allowance ("2 MB") passed to torrc. |
| `server.tor.bandwidth_rate` | string | `1 MB` | Subsystem | BandwidthRate is the sustained rate ("1 MB") passed to torrc. |
| `server.tor.binary` | string | `` | Subsystem | Binary is an explicit path to the `tor` executable |
| `server.tor.bootstrap_timeout` | integer | 180 | Subsystem | BootstrapTimeout is how long to wait for Tor to reach the network, in seconds (30-600), before giving up on this start attempt. |
| `server.tor.circuit_timeout` | integer | 60 | Subsystem | CircuitTimeout is the per-circuit build timeout in seconds (10-300). |
| `server.tor.close_circuit_on_stream_limit` | boolean | true | Subsystem | CloseCircuitOnStreamLimit closes a circuit that exceeds the stream cap rather than silently queueing. |
| `server.tor.contact_email` | string | `` | Subsystem | ContactEmail is the operator address published in the Tor variant of security.txt (AI.md PART 12 "Tor Privacy Rules") |
| `server.tor.expose` | boolean | false | Subsystem | Controls Server tor expose. |
| `server.tor.max_circuits` | integer | 32 | Subsystem | MaxCircuits caps concurrent circuits (1-128). |
| `server.tor.max_monthly_bandwidth` | string | `100 GB` | Subsystem | MaxMonthlyBandwidth is the accounting cap ("100 GB") |
| `server.tor.max_streams_per_circuit` | integer | 100 | Subsystem | MaxStreamsPerCircuit caps streams multiplexed onto one circuit (10-500). |
| `server.tor.num_intro_points` | integer | 3 | Subsystem | NumIntroPoints is the number of introduction points for the v3 hidden service descriptor (3-10). |
| `server.tor.safe_logging` | boolean | true | Subsystem | SafeLogging keeps sensitive strings out of Tor's own log |
| `server.tor.startup_timeout` | integer | 60 | Subsystem | StartupTimeout bounds Tor's control-port startup wait, in seconds (10-300). |
| `server.tor.use_network` | boolean | false | Subsystem | UseNetwork makes the server build an outbound SOCKS dialer through its own Tor instance |
| `server.tor.virtual_port` | integer | 80 | Subsystem | VirtualPort is the port the .onion address is published on |
| `server.tracking.id` | string | empty | No | Controls Server tracking id. |
| `server.tracking.type` | string | empty | No | Controls Server tracking type. |
| `server.tracking.url` | string | empty | No | Controls Server tracking url. |
| `server.trusted_proxies.additional` | list of string | [] | No | Controls Server trusted proxies additional. |
| `server.update.auto_install` | boolean | false | No | AutoInstall lets the update_check task run the full `--update yes` flow |
| `server.update.branch` | string | empty | No | Branch is the release channel: stable / beta / devel. |
| `server.update.cli_min_version` | string | unset (no minimum) | No | CLIMinVersion is the minimum accepted CLI version returned by autodiscover. |
| `server.update.defer_days` | integer | 0 | No | DeferDays (0-365) is the age a release must reach before the update_check task considers it |
| `web.accent` | string | empty | No | Controls Web accent. |
| `web.access.compress` | boolean | false | No | Controls Web access compress. |
| `web.access.custom` | string | empty | No | Controls Web access custom. |
| `web.access.enabled` | boolean | false | No | Controls Web access enabled. |
| `web.access.filename` | string | empty | No | Controls Web access filename. |
| `web.access.format` | string | empty | No | Controls Web access format. |
| `web.access.group` | string | empty | No | Controls Web access group. |
| `web.access.keep` | string | empty | No | Controls Web access keep. |
| `web.access.rotate` | string | empty | No | Controls Web access rotate. |
| `web.additional` | list of string | [] | No | Controls Web additional. |
| `web.address` | string | empty | No | Controls Web address. |
| `web.announcements.enabled` | boolean | false | No | Controls Web announcements enabled. |
| `web.announcements.messages` | list of Announcement | [] | No | Controls Web announcements messages. |
| `web.app_name` | string | empty | No | Controls Web app name. |
| `web.audit.compress` | boolean | false | No | Controls Web audit compress. |
| `web.audit.custom` | string | empty | No | Controls Web audit custom. |
| `web.audit.enabled` | boolean | false | No | Controls Web audit enabled. |
| `web.audit.filename` | string | empty | No | Controls Web audit filename. |
| `web.audit.format` | string | empty | No | Controls Web audit format. |
| `web.audit.group` | string | empty | No | Controls Web audit group. |
| `web.audit.keep` | string | empty | No | Controls Web audit keep. |
| `web.audit.rotate` | string | empty | No | Controls Web audit rotate. |
| `web.auth.bearer_token` | string | empty | No | Controls Web auth bearer token. |
| `web.auth.password` | string | empty | No | Controls Web auth password. |
| `web.auth.type` | string | empty | No | Controls Web auth type. |
| `web.auth.username` | string | empty | No | Controls Web auth username. |
| `web.auth_failures.requests` | integer | 0 | No | Controls Web auth failures requests. |
| `web.auth_failures.window` | integer | 0 | No | Controls Web auth failures window. |
| `web.available_languages` | list of string | [] | No | AvailableLanguages is the subset of embedded locales the language selector offers |
| `web.baseurl` | string | empty | No | Controls Web baseurl. |
| `web.batch_size` | integer | 0 | No | Controls Web batch size. |
| `web.bearer_token` | string | empty | No | Controls Web bearer token. |
| `web.ca_file` | string | empty | No | Controls Web ca file. |
| `web.cache.max_age` | string | empty | No | Controls Web cache max age. |
| `web.cache.path` | string | empty | No | Controls Web cache path. |
| `web.cache.sync_interval` | string | empty | No | Controls Web cache sync interval. |
| `web.captcha` | string | empty | No | Controls Web captcha. |
| `web.captcha_secret_key` | string | empty | No | Controls Web captcha secret key. |
| `web.captcha_site_key` | string | empty | No | Controls Web captcha site key. |
| `web.cert` | string | empty | No | Controls Web cert. |
| `web.challenge` | string | empty | No | Controls Web challenge. |
| `web.client_cert_file` | string | empty | No | Controls Web client cert file. |
| `web.client_key_file` | string | empty | No | Controls Web client key file. |
| `web.compress` | boolean | false | No | Controls Web compress. |
| `web.contact.captcha` | string | empty | No | Controls Web contact captcha. |
| `web.contact.captcha_secret_key` | string | empty | No | Controls Web contact captcha secret key. |
| `web.contact.captcha_site_key` | string | empty | No | Controls Web contact captcha site key. |
| `web.contact.enabled` | boolean | false | No | Controls Web contact enabled. |
| `web.contact.success_message` | string | empty | No | Controls Web contact success message. |
| `web.csp.allow` | list of string | [] | No | Controls Web csp allow. |
| `web.csp.apple_app_site_association.enabled` | boolean | false | No | Controls Web csp apple app site association enabled. |
| `web.csp.assetlinks.enabled` | boolean | false | No | Controls Web csp assetlinks enabled. |
| `web.csp.base_uri_extra` | string | empty | No | Controls Web csp base uri extra. |
| `web.csp.base_uri_override` | string | empty | No | Controls Web csp base uri override. |
| `web.csp.connect_src_extra` | string | empty | No | Controls Web csp connect src extra. |
| `web.csp.connect_src_override` | string | empty | No | Controls Web csp connect src override. |
| `web.csp.content` | string | empty | No | Controls Web csp content. |
| `web.csp.credit` | string | empty | No | Controls Web csp credit. |
| `web.csp.custom_sections` | LLMCustomSections | built-in | No | Controls Web csp custom sections. |
| `web.csp.date` | string | empty | No | Controls Web csp date. |
| `web.csp.default_src_extra` | string | empty | No | Controls Web csp default src extra. |
| `web.csp.default_src_override` | string | empty | No | Controls Web csp default src override. |
| `web.csp.deny` | list of string | [] | No | Controls Web csp deny. |
| `web.csp.enabled` | boolean | true | No | Controls Web csp enabled. |
| `web.csp.expires` | string | empty | No | Expires is the RFC 9116 Expires value |
| `web.csp.font_src_extra` | string | empty | No | Controls Web csp font src extra. |
| `web.csp.font_src_override` | string | empty | No | Controls Web csp font src override. |
| `web.csp.form_action_extra` | string | empty | No | Controls Web csp form action extra. |
| `web.csp.form_action_override` | string | empty | No | Controls Web csp form action override. |
| `web.csp.frame_ancestors_extra` | string | empty | No | Controls Web csp frame ancestors extra. |
| `web.csp.frame_ancestors_override` | string | empty | No | Controls Web csp frame ancestors override. |
| `web.csp.frame_src_extra` | string | empty | No | Controls Web csp frame src extra. |
| `web.csp.frame_src_override` | string | empty | No | Controls Web csp frame src override. |
| `web.csp.img_src_extra` | string | empty | No | Controls Web csp img src extra. |
| `web.csp.img_src_override` | string | empty | No | Controls Web csp img src override. |
| `web.csp.include_endpoints` | boolean | false | No | Controls Web csp include endpoints. |
| `web.csp.include_schemas` | boolean | false | No | Controls Web csp include schemas. |
| `web.csp.keyservers` | list of string | [] | No | Keyservers receive the project's PGP public key on generate/rotate. |
| `web.csp.manifest_src_extra` | string | empty | No | Controls Web csp manifest src extra. |
| `web.csp.manifest_src_override` | string | empty | No | Controls Web csp manifest src override. |
| `web.csp.media_src_extra` | string | empty | No | Controls Web csp media src extra. |
| `web.csp.media_src_override` | string | empty | No | Controls Web csp media src override. |
| `web.csp.mode` | string | `enforce` | No | Mode is enforce / report-only. |
| `web.csp.mta_sts.enabled` | boolean | false | No | Controls Web csp mta sts enabled. |
| `web.csp.name` | string | empty | No | Controls Web csp name. |
| `web.csp.object_src_extra` | string | empty | No | Controls Web csp object src extra. |
| `web.csp.object_src_override` | string | empty | No | Controls Web csp object src override. |
| `web.csp.openid_configuration.enabled` | boolean | false | No | Controls Web csp openid configuration enabled. |
| `web.csp.policy` | string | empty | No | Policy is the disclosure-policy body rendered at /server/security/policy |
| `web.csp.preferred_languages` | string | empty | No | PreferredLanguages is the RFC 9116 Preferred-Languages value. |
| `web.csp.publish_pgp_key` | boolean | false | No | PublishPGPKey controls whether security.txt advertises the `Encryption:` line and whether /.well-known/pgp-key.asc serves. |
| `web.csp.report_url` | string | empty | No | ReportURL is the primary reporting channel: the repository's private vulnerability reporting form |
| `web.csp.reports_enabled` | boolean | true | No | Controls Web csp reports enabled. |
| `web.csp.reports_sample_rate` | number | 1.0 | No | Controls Web csp reports sample rate. |
| `web.csp.script_src_extra` | string | empty | No | Controls Web csp script src extra. |
| `web.csp.script_src_override` | string | empty | No | Controls Web csp script src override. |
| `web.csp.severity` | string | empty | No | Controls Web csp severity. |
| `web.csp.style_src_extra` | string | empty | No | Controls Web csp style src extra. |
| `web.csp.style_src_override` | string | empty | No | Controls Web csp style src override. |
| `web.csp.thanks` | list of SecurityThanks | [] | No | Thanks lists researchers who opted into credit, rendered at /server/security/thanks. |
| `web.csp.title` | string | empty | No | Controls Web csp title. |
| `web.csp.unsupported_behavior` | integer | 0 | No | UnsupportedBehavior is fixed at 404 by the Well-Known Namespace Contract ("Unknown entries never redirect"); the key exists so the rendered server.… |
| `web.csp.webfinger.enabled` | boolean | false | No | Controls Web csp webfinger enabled. |
| `web.csp.worker_src_extra` | string | empty | No | Controls Web csp worker src extra. |
| `web.csp.worker_src_override` | string | empty | No | Controls Web csp worker src override. |
| `web.csp.year` | integer | 0 | No | Controls Web csp year. |
| `web.custom` | string | empty | No | Controls Web custom. |
| `web.daemonize` | boolean | false | No | Controls Web daemonize. |
| `web.db` | integer | 0 | No | Controls Web db. |
| `web.debug.compress` | boolean | false | No | Controls Web debug compress. |
| `web.debug.custom` | string | empty | No | Controls Web debug custom. |
| `web.debug.enabled` | boolean | false | No | Controls Web debug enabled. |
| `web.debug.filename` | string | empty | No | Controls Web debug filename. |
| `web.debug.format` | string | empty | No | Controls Web debug format. |
| `web.debug.group` | string | empty | No | Controls Web debug group. |
| `web.debug.keep` | string | empty | No | Controls Web debug keep. |
| `web.debug.rotate` | string | empty | No | Controls Web debug rotate. |
| `web.default_language` | string | empty | No | Controls Web default language. |
| `web.defaults.custom` | string | empty | No | Controls Web defaults custom. |
| `web.defaults.keep` | string | empty | No | Controls Web defaults keep. |
| `web.defaults.rotate` | string | empty | No | Controls Web defaults rotate. |
| `web.dismissible` | boolean | false | No | Controls Web dismissible. |
| `web.dns_credentials` | map | {} | No | DNSCredentials maps lego environment variable names to encrypted values. |
| `web.dns_provider` | string | empty | No | DNSProvider is a lego provider name, such as cloudflare or route53. |
| `web.domains` | list of string | [] | No | Controls Web domains. |
| `web.driver` | string | empty | No | Driver is "sqlite" (default, pure Go modernc.org/sqlite) or "libsql". |
| `web.email` | string | empty | No | Controls Web email. |
| `web.enabled` | boolean | false | No | Controls Web enabled. |
| `web.end` | string | empty | No | Controls Web end. |
| `web.environment` | string | empty | No | Controls Web environment. |
| `web.error.compress` | boolean | false | No | Controls Web error compress. |
| `web.error.custom` | string | empty | No | Controls Web error custom. |
| `web.error.enabled` | boolean | false | No | Controls Web error enabled. |
| `web.error.filename` | string | empty | No | Controls Web error filename. |
| `web.error.format` | string | empty | No | Controls Web error format. |
| `web.error.group` | string | empty | No | Controls Web error group. |
| `web.error.keep` | string | empty | No | Controls Web error keep. |
| `web.error.rotate` | string | empty | No | Controls Web error rotate. |
| `web.facility` | string | empty | No | Controls Web facility. |
| `web.filename` | string | empty | No | Controls Web filename. |
| `web.flush_interval` | string | empty | No | Controls Web flush interval. |
| `web.format` | string | empty | No | Controls Web format. |
| `web.forward_debug` | boolean | false | No | Controls Web forward debug. |
| `web.global_burst` | integer | 0 | No | Controls Web global burst. |
| `web.group` | string | empty | No | Controls Web group. |
| `web.headers.clear_site_data.execution_contexts` | boolean | false | No | ExecutionContexts is opt-in only — it breaks SPA back-navigation. |
| `web.headers.clear_site_data.on_consent_withdrawal` | boolean | true | No | Controls Web headers clear site data on consent withdrawal. |
| `web.headers.clear_site_data.on_token_revocation` | boolean | true | No | Controls Web headers clear site data on token revocation. |
| `web.headers.coep` | string | `unsafe-none` | No | Controls Web headers coep. |
| `web.headers.coop` | string | `unsafe-none` | No | Controls Web headers coop. |
| `web.headers.corp` | string | `cross-origin` | No | Controls Web headers corp. |
| `web.headers.cross_domain_policies` | string | `none` | No | Controls Web headers cross domain policies. |
| `web.headers.dns_prefetch_control` | string | `` | No | Controls Web headers dns prefetch control. |
| `web.headers.honor_dnt` | boolean | false | No | Controls Web headers honor dnt. |
| `web.headers.honor_sec_gpc` | boolean | true | No | Controls Web headers honor sec gpc. |
| `web.headers.nel.enabled` | boolean | true | No | Controls Web headers nel enabled. |
| `web.headers.nel.include_subdomains` | boolean | true | No | Controls Web headers nel include subdomains. |
| `web.headers.nel.max_age_seconds` | integer | 2592000 | No | Controls Web headers nel max age seconds. |
| `web.headers.nel.sample_rate` | number | 1.0 | No | Controls Web headers nel sample rate. |
| `web.headers.origin_agent_cluster` | boolean | true | No | Controls Web headers origin agent cluster. |
| `web.headers.sec_fetch_validation` | boolean | true | No | Controls Web headers sec fetch validation. |
| `web.headers.server_timing_in_debug_only` | boolean | true | No | Controls Web headers server timing in debug only. |
| `web.health.requests` | integer | 0 | No | Controls Web health requests. |
| `web.health.window` | integer | 0 | No | Controls Web health window. |
| `web.help.mcp` | string | empty | No | Controls Web help mcp. |
| `web.host` | string | empty | No | Controls Web host. |
| `web.hsts.enabled` | boolean | true | No | Controls Web hsts enabled. |
| `web.hsts.include_subdomains` | boolean | true | No | Controls Web hsts include subdomains. |
| `web.hsts.max_age_seconds` | integer | 63072000 | No | Controls Web hsts max age seconds. |
| `web.hsts.preload` | boolean | true | No | Controls Web hsts preload. |
| `web.id` | string | empty | No | Controls Web id. |
| `web.idle_timeout` | string | empty | No | Controls Web idle timeout. |
| `web.keep` | string | empty | No | Controls Web keep. |
| `web.key` | string | empty | No | Controls Web key. |
| `web.labels.environment` | string | empty | No | Controls Web labels environment. |
| `web.labels.service` | string | empty | No | Controls Web labels service. |
| `web.letsencrypt.challenge` | string | empty | No | Controls Web letsencrypt challenge. |
| `web.letsencrypt.dns_credentials` | map | {} | No | DNSCredentials maps lego environment variable names to encrypted values. |
| `web.letsencrypt.dns_provider` | string | empty | No | DNSProvider is a lego provider name, such as cloudflare or route53. |
| `web.letsencrypt.domains` | list of string | [] | No | Controls Web letsencrypt domains. |
| `web.letsencrypt.email` | string | empty | No | Controls Web letsencrypt email. |
| `web.letsencrypt.enabled` | boolean | false | No | Controls Web letsencrypt enabled. |
| `web.letsencrypt.staging` | boolean | false | No | Controls Web letsencrypt staging. |
| `web.level` | integer | 0 | No | Controls Web level. |
| `web.listen` | string | empty | No | Controls Web listen. |
| `web.llms.custom_sections` | LLMCustomSections | configured | No | Controls Web llms custom sections. |
| `web.llms.enabled` | boolean | true | No | Controls Web llms enabled. |
| `web.llms.include_endpoints` | boolean | true | No | Controls Web llms include endpoints. |
| `web.llms.include_schemas` | boolean | false | No | Controls Web llms include schemas. |
| `web.loki.auth.bearer_token` | string | empty | No | Controls Web loki auth bearer token. |
| `web.loki.auth.password` | string | empty | No | Controls Web loki auth password. |
| `web.loki.auth.type` | string | empty | No | Controls Web loki auth type. |
| `web.loki.auth.username` | string | empty | No | Controls Web loki auth username. |
| `web.loki.batch_size` | integer | 0 | No | Controls Web loki batch size. |
| `web.loki.enabled` | boolean | false | No | Controls Web loki enabled. |
| `web.loki.flush_interval` | string | empty | No | Controls Web loki flush interval. |
| `web.loki.forward_debug` | boolean | false | No | Controls Web loki forward debug. |
| `web.loki.labels.environment` | string | empty | No | Controls Web loki labels environment. |
| `web.loki.labels.service` | string | empty | No | Controls Web loki labels service. |
| `web.loki.push_url` | string | empty | No | Controls Web loki push url. |
| `web.loki.queue_capacity` | integer | 0 | No | Controls Web loki queue capacity. |
| `web.loki.tenant_id` | string | empty | No | Controls Web loki tenant id. |
| `web.max_active_requests` | integer | 0 | No | Controls Web max active requests. |
| `web.max_age` | string | empty | No | Controls Web max age. |
| `web.max_body_size` | string | empty | No | Controls Web max body size. |
| `web.mcp` | string | empty | No | Controls Web mcp. |
| `web.message` | string | empty | No | Controls Web message. |
| `web.messages` | list of Announcement | [] | No | Controls Web messages. |
| `web.min_idle` | integer | 0 | No | Controls Web min idle. |
| `web.min_version` | string | empty | No | Controls Web min version. |
| `web.mode` | string | empty | No | Controls Web mode. |
| `web.password` | string | empty | No | Controls Web password. |
| `web.path` | string | empty | No | Controls Web path. |
| `web.pidfile` | boolean | false | No | Controls Web pidfile. |
| `web.pool_size` | integer | 0 | No | Controls Web pool size. |
| `web.port` | integer | 0 | No | Controls Web port. |
| `web.prefix` | string | empty | No | Controls Web prefix. |
| `web.push_url` | string | empty | No | Controls Web push url. |
| `web.queue_capacity` | integer | 0 | No | Controls Web queue capacity. |
| `web.read.requests` | integer | 0 | No | Controls Web read requests. |
| `web.read.window` | integer | 0 | No | Controls Web read window. |
| `web.read_timeout` | string | empty | No | Controls Web read timeout. |
| `web.remote.loki.auth.bearer_token` | string | empty | No | Controls Web remote loki auth bearer token. |
| `web.remote.loki.auth.password` | string | empty | No | Controls Web remote loki auth password. |
| `web.remote.loki.auth.type` | string | empty | No | Controls Web remote loki auth type. |
| `web.remote.loki.auth.username` | string | empty | No | Controls Web remote loki auth username. |
| `web.remote.loki.batch_size` | integer | 0 | No | Controls Web remote loki batch size. |
| `web.remote.loki.enabled` | boolean | false | No | Controls Web remote loki enabled. |
| `web.remote.loki.flush_interval` | string | empty | No | Controls Web remote loki flush interval. |
| `web.remote.loki.forward_debug` | boolean | false | No | Controls Web remote loki forward debug. |
| `web.remote.loki.labels.environment` | string | empty | No | Controls Web remote loki labels environment. |
| `web.remote.loki.labels.service` | string | empty | No | Controls Web remote loki labels service. |
| `web.remote.loki.push_url` | string | empty | No | Controls Web remote loki push url. |
| `web.remote.loki.queue_capacity` | integer | 0 | No | Controls Web remote loki queue capacity. |
| `web.remote.loki.tenant_id` | string | empty | No | Controls Web remote loki tenant id. |
| `web.remote.syslog.address` | string | empty | No | Controls Web remote syslog address. |
| `web.remote.syslog.app_name` | string | empty | No | Controls Web remote syslog app name. |
| `web.remote.syslog.enabled` | boolean | false | No | Controls Web remote syslog enabled. |
| `web.remote.syslog.facility` | string | empty | No | Controls Web remote syslog facility. |
| `web.remote.syslog.forward_debug` | boolean | false | No | Controls Web remote syslog forward debug. |
| `web.remote.syslog.tls.ca_file` | string | empty | No | Controls Web remote syslog tls ca file. |
| `web.remote.syslog.tls.client_cert_file` | string | empty | No | Controls Web remote syslog tls client cert file. |
| `web.remote.syslog.tls.client_key_file` | string | empty | No | Controls Web remote syslog tls client key file. |
| `web.remote.syslog.tls.verify_peer` | boolean | false | No | Controls Web remote syslog tls verify peer. |
| `web.remote.syslog.transport` | string | empty | No | Controls Web remote syslog transport. |
| `web.reports.rate_limit_per_ip_burst` | integer | 10 | No | Controls Web reports rate limit per ip burst. |
| `web.reports.rate_limit_per_minute` | integer | 60 | No | Controls Web reports rate limit per minute. |
| `web.requests` | integer | 0 | No | Controls Web requests. |
| `web.robots.allow` | list of string | [] | No | Controls Web robots allow. |
| `web.robots.deny` | list of string | [] | No | Controls Web robots deny. |
| `web.root.enabled` | boolean | false | No | Controls Web root enabled. |
| `web.rotate` | string | empty | No | Controls Web rotate. |
| `web.security.compress` | boolean | false | No | Controls Web security compress. |
| `web.security.custom` | string | empty | No | Controls Web security custom. |
| `web.security.enabled` | boolean | false | No | Controls Web security enabled. |
| `web.security.expires` | string | `` | No | Expires is the RFC 9116 Expires value |
| `web.security.filename` | string | empty | No | Controls Web security filename. |
| `web.security.format` | string | empty | No | Controls Web security format. |
| `web.security.group` | string | empty | No | Controls Web security group. |
| `web.security.keep` | string | empty | No | Controls Web security keep. |
| `web.security.keyservers` | list of string | [] | No | Keyservers receive the project's PGP public key on generate/rotate. |
| `web.security.policy` | string | `` | No | Policy is the disclosure-policy body rendered at /server/security/policy |
| `web.security.preferred_languages` | string | `en` | No | PreferredLanguages is the RFC 9116 Preferred-Languages value. |
| `web.security.publish_pgp_key` | boolean | true | No | PublishPGPKey controls whether security.txt advertises the `Encryption:` line and whether /.well-known/pgp-key.asc serves. |
| `web.security.report_url` | string | `https://github.com/apimgr/shortner/security/advisories/new` | No | ReportURL is the primary reporting channel: the repository's private vulnerability reporting form |
| `web.security.rotate` | string | empty | No | Controls Web security rotate. |
| `web.security.thanks` | list of SecurityThanks | [] | No | Thanks lists researchers who opted into credit, rendered at /server/security/thanks. |
| `web.server.compress` | boolean | false | No | Controls Web server compress. |
| `web.server.custom` | string | empty | No | Controls Web server custom. |
| `web.server.enabled` | boolean | false | No | Controls Web server enabled. |
| `web.server.filename` | string | empty | No | Controls Web server filename. |
| `web.server.format` | string | empty | No | Controls Web server format. |
| `web.server.group` | string | empty | No | Controls Web server group. |
| `web.server.keep` | string | empty | No | Controls Web server keep. |
| `web.server.rotate` | string | empty | No | Controls Web server rotate. |
| `web.service` | string | empty | No | Controls Web service. |
| `web.staging` | boolean | false | No | Controls Web staging. |
| `web.start` | string | empty | No | Controls Web start. |
| `web.strict.requests` | integer | 0 | No | Controls Web strict requests. |
| `web.strict.window` | integer | 0 | No | Controls Web strict window. |
| `web.success_message` | string | empty | No | Controls Web success message. |
| `web.sync_interval` | string | empty | No | Controls Web sync interval. |
| `web.syslog.address` | string | empty | No | Controls Web syslog address. |
| `web.syslog.app_name` | string | empty | No | Controls Web syslog app name. |
| `web.syslog.enabled` | boolean | false | No | Controls Web syslog enabled. |
| `web.syslog.facility` | string | empty | No | Controls Web syslog facility. |
| `web.syslog.forward_debug` | boolean | false | No | Controls Web syslog forward debug. |
| `web.syslog.tls.ca_file` | string | empty | No | Controls Web syslog tls ca file. |
| `web.syslog.tls.client_cert_file` | string | empty | No | Controls Web syslog tls client cert file. |
| `web.syslog.tls.client_key_file` | string | empty | No | Controls Web syslog tls client key file. |
| `web.syslog.tls.verify_peer` | boolean | false | No | Controls Web syslog tls verify peer. |
| `web.syslog.transport` | string | empty | No | Controls Web syslog transport. |
| `web.tenant_id` | string | empty | No | Controls Web tenant id. |
| `web.theme` | string | empty | No | Controls Web theme. |
| `web.timeout` | string | empty | No | Controls Web timeout. |
| `web.title` | string | empty | No | Controls Web title. |
| `web.tls` | boolean | false | No | Controls Web tls. |
| `web.tls.ca_file` | string | empty | No | Controls Web tls ca file. |
| `web.tls.client_cert_file` | string | empty | No | Controls Web tls client cert file. |
| `web.tls.client_key_file` | string | empty | No | Controls Web tls client key file. |
| `web.tls.verify_peer` | boolean | false | No | Controls Web tls verify peer. |
| `web.tls_ca` | string | empty | No | Controls Web tls ca. |
| `web.tls_cert` | string | empty | No | Controls Web tls cert. |
| `web.tls_key` | string | empty | No | Controls Web tls key. |
| `web.tls_skip_verify` | boolean | false | No | Controls Web tls skip verify. |
| `web.token` | string | empty | No | Controls Web token. |
| `web.transport` | string | empty | No | Controls Web transport. |
| `web.ttl` | string | empty | No | Controls Web ttl. |
| `web.type` | string | empty | No | Controls Web type. |
| `web.types` | list of string | [] | No | Controls Web types. |
| `web.ui.accent` | string | empty | No | Controls Web ui accent. |
| `web.ui.theme` | string | empty | No | Controls Web ui theme. |
| `web.url` | string | empty | No | Controls Web url. |
| `web.username` | string | empty | No | Controls Web username. |
| `web.verify_peer` | boolean | false | No | Controls Web verify peer. |
| `web.well_known.apple_app_site_association.enabled` | boolean | false | No | Controls Web well known apple app site association enabled. |
| `web.well_known.assetlinks.enabled` | boolean | false | No | Controls Web well known assetlinks enabled. |
| `web.well_known.mta_sts.enabled` | boolean | false | No | Controls Web well known mta sts enabled. |
| `web.well_known.openid_configuration.enabled` | boolean | false | No | Controls Web well known openid configuration enabled. |
| `web.well_known.unsupported_behavior` | integer | 404 | No | UnsupportedBehavior is fixed at 404 by the Well-Known Namespace Contract ("Unknown entries never redirect"); the key exists so the rendered server.… |
| `web.well_known.webfinger.enabled` | boolean | false | No | Controls Web well known webfinger enabled. |
| `web.window` | integer | 0 | No | Controls Web window. |
| `web.write.requests` | integer | 0 | No | Controls Web write requests. |
| `web.write.window` | integer | 0 | No | Controls Web write window. |
| `web.write_timeout` | string | empty | No | Controls Web write timeout. |
