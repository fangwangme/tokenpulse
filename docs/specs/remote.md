# Remote Mode

`tokenpulse serve` runs on the computer, keeps usage and quota fresh whether or
not anyone looks, and serves a mobile web app so a phone on the same tailnet
(or, on explicit opt-in, the same LAN) shows usage, quota, settings and the
Keeper. The TUI stays a full client of the same data.

## Serve

`tokenpulse serve [--port <n>] [--https-port <n>] [--no-tailscale] [--lan]
[--web-dir <dir>] [--quiet]`

- **Single runtime lock.** Every runtime host (`serve` or an in-process TUI)
  holds an OS-level `flock` on `<data dir>/runtime.lock` for its lifetime. A
  second `serve` exits with status 1; a second TUI attaches over the local
  Unix socket.
- **Refresh ownership.** The runtime host is the sole writer that scans usage,
  fetches quota, schedules Keeper pings, and fires quota-recovery alerts.
  `display.auto_refresh_secs` controls background auto-refresh on `serve` (and
  on a standalone in-process TUI): when `> 0`, `serve` refreshes immediately on
  start and then every `display.auto_refresh_secs`, while attached clients
  (TUI and phone) follow its live push events with no separate client polling
  timer. When set to `0`, `serve` disables its background periodic loop after
  initial warm/startup; open foreground clients (TUI, and mobile web only while
  `document.visibilityState === "visible"`) request a refresh every 5 minutes,
  deduplicated on the server by the last refresh timestamp so multiple open
  clients trigger at most one scan/fetch per 5-minute window; the phone also
  records its last automatic attempt so an empty quota snapshot cannot retry
  on every poll. On start `serve`
  opens the local Unix socket and warms its usage and quota caches from disk
  immediately without blocking on Tailscale CLI probes. Scans and fetches never
  run on HTTP read paths; `/api/usage*` and `/api/quota` read only the cache.
- **Requested refresh** (`POST /api/refresh` or TUI `r`) runs the requested
  work and waits for it so the next read sees fresh data without resetting the
  periodic timer. A manual request uses a 60-second cooldown; the foreground
  automatic request sent with `auto: true` when `display.auto_refresh_secs = 0`
  uses the 5-minute client-refresh window. A request inside its cooldown
  returns `200` with `accepted:false`, `throttled:true`, and the cached
  timestamps. A quota refresh request when `display.refresh_quota` is `false`
  does not consume the quota cooldown.
- **Config.** Settings and Keeper writes from the phone, TUI, and CLI (when
  attached over `serve.sock`) share one validated patch path, are serialized
  through the runtime, and are saved atomically to `config.toml`. The runtime
  caches parsed `config.toml` and `remote.json` by file mtime; if a hot-reload
  sees a malformed `config.toml`, it keeps the last valid configuration and
  surfaces `configError` in `/api/state` instead of falling back to defaults.
- **Updates.** After every refresh, settings write, Keeper run, or reprice,
  the runtime publishes an event to connected WebSocket and local clients via
  non-blocking per-client queues (so one stalled client never blocks others)
  and clears the report cache (`usage-report.md` "Caching"). Quota recovery
  emits its own event so the TUI can display a toast.
- **Lifecycle & logging.** `serve` handles `SIGINT` and `SIGTERM` by shutting
  down the HTTP/Unix listeners, stopping the runtime cleanly, removing
  `serve.sock`, and releasing `runtime.lock`. Logging writes to a daily
  rotating log file (`tokenpulse-YYYY-MM-DD.log`, rolling over at midnight and
  pruning log files older than 14 days), never stdout after the startup banner
  (`--quiet` suppresses the banner for background launches).

## Local control

Both `serve` and an in-process TUI runtime listen on `<data dir>/serve.sock`
(mode 0600). The socket speaks the same API without token auth — OS file
permissions are the trust boundary — plus local-only `GET /api/config`,
`POST /api/reprice`, and `POST /api/shutdown`. A second TUI and CLI commands
(`reprice`, `remote status`) attach through it; a stale socket that refuses
connections is replaced on start.

A Unix socket path is limited by the kernel (107 bytes on Linux, 103 on macOS).
When `<data dir>/serve.sock` does not fit, `serve` creates a private `0700`
directory `tokenpulse-<hash>` (hash of the absolute data directory) inside
`$XDG_RUNTIME_DIR`, or the system temporary directory when that is unset or the
candidate still does not fit, and puts `serve.sock` inside it with mode 0600.
The TUI and CLI resolve the path with the same rule, so a long
`TOKENPULSE_DATA_DIR` changes neither how `serve` starts nor how they find it.

## Desktop TUI

- The TUI is a thin frontend over `runtime.Client`. On start, if `runtime.lock`
  is already held, it attaches over `serve.sock`; otherwise it starts an
  in-process runtime (also listening on `serve.sock` without opening a TCP
  port).
- All seven views (`tui-usage.md`) read from the runtime and subscribe to
  live events; `r`, settings edits, and Keeper pings send commands
  to the runtime.
- Settings includes a **Web remote** toggle that starts or stops a detached
  background `tokenpulse serve --quiet` through the same shared lifecycle used
  by `tokenpulse remote start|stop` (or reports when `systemd`/`launchd`
  manages it). If a detached `serve` stops while the TUI is open, the TUI
  automatically falls back to an in-process runtime once `runtime.lock` frees.

## HTTP API

JSON in and out; errors are `{ "error": "<message>" }` with 400 for an invalid
parameter, 401 unauthenticated, 403 a rejected origin, 404 unknown, 409 a
conflicting in-flight action, 429 rate limited.

| Method | Path | Answer |
| :--- | :--- | :--- |
| POST | `/api/pair` | body `{ token }`: exchanges the remote token for a session cookie (Authentication); the only unauthenticated API call |
| GET | `/api/state` | `version`, `scannedAt`, quota `fetchedAt`, `pricesAvailable`, enabled `agents`, `settings` (the phone-editable values), `keeperEngine` (boolean: the Keeper master switch), optional `configError` (when `config.toml` on disk fails to parse) and per-source `scanErrors` |
| GET | `/api/status` | `running`, `scannedAt`, `fetchedAt`, `managedBy`, `webUrl`, `webError`; answers immediately without waiting for a scan |
| GET | `/api/usage?preset=&from=&to=&agents=&daysOnly=` | the report of `usage-report.md` (`daysOnly=1` omits models and comparison) |
| GET | `/api/usage/day?date=&agents=` | the day detail |
| GET | `/api/usage/model?model=&from=&to=&agents=` | the model detail (date span bounded per `usage-report.md`) |
| GET | `/api/quota` | `{ providers: [{ provider, enabled, snapshot, error: { message, at } \| null }], fetchedAt }`, ordered and shaped per `quota.md` with `account` stripped according to `display.account_display`; always the cache, never a provider call |
| POST | `/api/refresh` | body `{ usage?: bool, quota?: bool, auto?: bool }` (both default true); waits for the work and answers `{ accepted, throttled, retryAfter, scannedAt, fetchedAt }`; a manual request uses the 60-second cooldown, `auto:true` uses the 5-minute foreground window, and a throttled request answers `200` with `accepted:false` and leaves the cache untouched |
| GET | `/api/settings` | the phone-editable settings with their allowed values |
| PATCH | `/api/settings` | partial update of phone-editable settings; answers the new settings |
| GET | `/api/keeper?limit=` | per agent: engine state, daily wakeup and weekly toggles and time, weekly targets with last-fired time, and the newest executions (newest-first, default 20, bounded optional `limit`; time, agent, trigger, status, model, reply excerpt) |
| POST | `/api/keeper/ping` | body `{ agent, group? }`: the same manual ping as `p` on the Keeper tab; 400 for an agent the Keeper does not drive, a `group` on an agent other than Antigravity, or a group that is not one of its current quota groups; 409 while that key's ping is in flight |
| GET | `/api/push/key` | the VAPID public key |
| POST / DELETE | `/api/push/subscription` | store or remove this browser's push subscription |
| GET | `/ws` | server events: `usage_updated { scannedAt }`, `quota_updated { fetchedAt }`, `quota_recovered { provider, window, remaining }`, `keeper_updated`, `settings_updated`; session cookie only |

- `agents` is comma-separated; omitted means every enabled source. Dates are
  `YYYY-MM-DD`; anything else is 400.
- The API names Antigravity `agy` on usage, quota, and keeper endpoints;
  `display.quota_provider_order` uses canonical quota provider IDs
  (`antigravity`, matching `config.toml`), and inside the program the name
  stays `antigravity`.
- Every other path serves the web app; unknown app routes answer its
  `index.html`.

### What the phone may change

The phone may change exactly these keys, each checked against its own rule:

| Key | Accepted values |
| :--- | :--- |
| `display.quota_display_mode` | `used`, `remaining` |
| `display.auto_refresh_secs` | 0, 60, 120, 300, 600, 900 |
| `display.account_display` | the values `config set account_display` accepts |
| `display.refresh_quota`, `display.scan_antigravity`, `display.show_empty_providers` | boolean |
| `display.notification_level` | the values `config set notification_level` accepts |
| `display.notification_sound` | the TUI's fixed sound list |
| `display.quota_provider_order` | non-empty list of unique quota provider IDs (missing IDs append in default order) |
| `providers.<id>.enabled` | boolean, for `claude`, `codex`, `opencode`, `agy` |
| `keeper.enabled` (the Keeper master switch) | boolean |
| `keeper.agents.<agent>.session_keeper_enabled`, `weekly_keeper_enabled` | boolean, for agents the Keeper drives |
| `keeper.agents.<agent>.daily_wakeup_time` | `HH:MM`, 00:00–23:59 |
| `keeper.agents.agy.weekly_all_groups` | boolean |

It may never change any key naming a program, file, or prompt: any key ending
in `.command`, `.prompt`, or `.path` is refused with 400, as is any key or
value not in the table. A request is validated whole before anything is
written: one refused entry refuses the request and leaves `config.toml`
byte-identical. A phone that could set the Keeper's command could run any
program on the computer.

Writes go to `config.toml` as it is on disk, the way the Settings tab writes,
and an invalid file on disk refuses the write instead of overwriting it.

### Never returned

No response carries a credential, an access or refresh token, the remote token,
an absolute file path, a Keeper command or prompt, or raw log text. A Keeper
execution's reply is returned only as an excerpt with absolute paths under the
home directory replaced by `~`. The remote token and session tokens never
appear in the log.

## Network access

Default ports: local HTTP `4120`, Tailscale HTTPS `8444`.

Startup resolves one access mode, in this order:

1. **Tailscale Serve** (default). `tailscale status --json` must report
   `BackendState == "Running"` and a non-empty DNS name, along with the
   machine's Tailscale IPv4. `tailscale serve status --json` is checked for
   the HTTPS port: when `/` already proxies to `127.0.0.1:<port>` it is used;
   when the port is unused, `serve` runs `tailscale serve --bg
   --https=<https-port> <port>`. `serve` binds `127.0.0.1` only, and the URL is
   `https://<dns-name>:<https-port>/` (no port when 443).
2. **Tailscale IP.** When Serve is unavailable, or the HTTPS port proxies to
   something else (never overwritten), `serve` binds the Tailscale IPv4 and
   prints a plain-HTTP tailnet URL, the reason, and the command that would
   enable Serve.
3. **Localhost.** Without Tailscale, `serve` binds `127.0.0.1` and says the
   phone cannot reach it.

When default startup (neither `--no-tailscale` nor `--lan`) lands in
**Localhost** because Tailscale is not yet ready (or encounters a transient
`tailscale serve --bg` failure without a foreign Serve conflict), `serve` still
listens on `127.0.0.1` immediately and retries Tailscale detection in the
background up to 5 times at `2s`, `5s`, `15s`, `30s`, and `60s` (stopping early
on shutdown):

- When a retry resolves to **Tailscale Serve**, `serve` upgrades in place
  without restarting its `127.0.0.1` TCP listener: it atomically updates the
  accepted `Host` allowlist, HTTPS/scheme state (including `Secure` session
  cookies), `<data dir>/serve.url`, and runtime `webUrl`, then stops retrying.
- When a retry finds Tailscale running with a foreign Serve mapping already on
  the HTTPS port (`tailscale-ip`), `serve` keeps its existing `127.0.0.1`
  listener in **Localhost** mode without overwriting the foreign mapping, logs
  the warning, and stops retrying. Transient `tailscale serve --bg`
  configuration failures continue using the remaining retry attempts.
- Loopback origins (`localhost`, `127.0.0.1`, `::1`) continue to accept `http`
  after an upgrade to **Tailscale Serve** so existing local browser sessions do
  not break, while non-loopback hosts still require the active HTTPS scheme.
- After 5 failed retries, background retries stop permanently and `serve` stays
  in **Localhost** mode.

`--no-tailscale` skips 1 and 2. `--lan` skips 1 and 2 as well (it never
configures Tailscale Serve), binds all interfaces, prints the LAN URL, and
warns that LAN traffic is unencrypted. TokenPulse never terminates TLS itself.
A test run (`runtime.md`) uses its own ports and never configures or
changes a Tailscale Serve mapping on a production port.

Requests are accepted only with a `Host` naming localhost, `127.0.0.1`, the
Tailscale DNS name or IP, or, with `--lan`, the LAN addresses; anything else is
403.

Startup prints, on the terminal only, the URL with the token in its fragment
and a QR code of it, the access mode, and any recovery command.

## Authentication

- The first `serve` creates `remote.json` in the data directory (mode 0600)
  holding a random 128-bit remote token.
- The pairing URL carries the token in the fragment (`/#token=<token>`), so it
  never reaches a request line, a log or a `Referer`. The app reads it, removes
  it from the address bar (`history.replaceState`), and sends it once to
  `POST /api/pair`.
- `/api/pair` is POST-only, compares in constant time and is limited to 10
  attempts per minute per client IP (never globally; when the peer address is
  loopback behind Tailscale Serve, the client key uses the proxy-forwarded
  client address/identity header rather than collapsing every device onto
  `127.0.0.1`, and stale IP entries are evicted). A match creates a random
  session token, stores only its SHA-256 hash, and answers with a cookie holding
  the session token (`HttpOnly`, `SameSite=Strict`, `Path=/`, 400-day
  lifetime, `Secure` whenever the access mode is HTTPS — Tailscale Serve —
  whatever the proxy headers say). The remote token itself never appears in a
  response; a mismatch is 401. At most 20 sessions are kept and older ones are
  evicted.
- `/api/*` and `/ws` need a valid session cookie, or `Authorization: Bearer
  <remote token>` for non-browser clients; otherwise 401. A token in a query
  string is never accepted. The web app shell loads without auth and shows a
  "scan the QR code" page when its first API call is 401.
- Every state-changing request (POST, PATCH, DELETE) and every WebSocket
  upgrade authenticated by cookie must carry an `Origin` whose scheme, host and
  effective port match the request and an accepted host; a missing or foreign
  `Origin` is 403. Only Bearer-authenticated requests may omit `Origin`. The
  local Unix socket is trusted and skips this check.
- `remote.json` is written with a temp file, fsync and rename. A corrupt file is
  reported and left untouched instead of silently generating a new token.
- `tokenpulse remote reset-token` writes a new remote token and deletes every
  session; existing cookies are 401 at once and live phone sockets close on
  their next session check. `tokenpulse remote url` prints the pairing URL and
  QR code again.

## Web Push

- `serve` creates VAPID keys on first start, stored in the data directory with
  mode 0600. Subscriptions are stored next to them; a subscription the push
  service answers with 404 or 410 is deleted.
- A push is sent for exactly the quota-recovery events that fire the desktop
  notification, with the same text, and only while `display.notification_level`
  is not `off`. No other event pushes.
- iOS delivers web push only to an app added to the home screen; the Settings
  page says so when push is unavailable.

## Web app

A mobile-first single-page app under `web/` (Solid + TypeScript + Vite), built
into the binary at build time; `serve --web-dir <dir>` serves from disk for
development. `web/dist/index.html` stays committed as a placeholder page so a
plain `go build` without Node succeeds and the API works unchanged.

### Mobile PWA shell

- **iOS status bar and safe areas**: the document omits
  `apple-mobile-web-app-status-bar-style` so an installed iOS Home Screen app
  starts below an opaque status bar in the page background color.
  `viewport-fit=cover` stays in the viewport meta, safe areas use
  `env(safe-area-inset-*)`, and `theme-color` tracks the active light/dark
  background.
- **Orientation**: the manifest requests `portrait`, and installed Android
  builds call `screen.orientation.lock("portrait")` where permitted; iOS
  landscape remains usable.
- **Fixed viewport**: `html`, `body`, and `#root` fill the layout viewport with
  `overflow: hidden` (no `100dvh`/`100lvh`, avoiding iOS status-bar gaps). Only
  each page's inner scroll container scrolls and holds the bottom safe-area
  padding. In standalone mode the bottom tab bar background fills the bottom
  safe area while its controls stay above the home indicator. The floating
  refresh button hides and returns with the tab bar while scrolling. While a
  text field has focus, the page sizes to the visual viewport so the header and
  content stay above the keyboard.
- **Navigation and layout**: a bottom tab bar switches between **Usage**,
  **Quota**, **Keeper**, and **Settings**, centered at 520 px on wide screens.
  Pages use a compact status header (last scan/refresh time and refresh button)
  instead of a large repeated title. All seven agents (`claude`, `codex`,
  `copilot`, `gemini`, `opencode`, `pi`, `agy`) have dedicated names and
  colors; the UI shows those enabled by the server.
- **Pages**:
  - **Usage** (`usage-report.md`): opens on `today`; range presets with custom
    dates, KPI cards with period comparison, adaptive heatmap (`strip`,
    `week-rows`, `week-columns` with 24 px cells, Monday labels, drag scroll,
    no zoom, streaks, five-step legend), a single `By date | By model` switch
    (10 rows expanding by 20), day and model sheets, agent filter, and
    Token/Cost toggle.
  - **Quota** (`quota.md`): per-provider cards in `display.quota_provider_order`
    with plan/account per `account_display`, ordered windows with bar/pace/reset
    time, credits, extra usage, and error beside the last snapshot.
  - **Keeper**: master switch, per-agent toggles, wakeup times, manual ping,
    and newest-first executions.
  - **Settings**: phone-editable settings, drag-to-reorder + enable switches
    for quota providers, light/dark/system theme (stored in browser),
    Chinese/English locale (following browser language), and Web Push controls.
- **Startup and live updates**: a previously paired device (marked in browser
  storage) renders the tab shell and page skeleton immediately while firing
  `/api/state`, `today` usage, and `/api/quota` in parallel. Skeletons show no
  values or timestamps from earlier sessions; data fills only from fresh
  responses. A 401 clears the marker and returns to pairing; transient errors
  keep the shell visible with a retry action. Live updates arrive over
  WebSocket (`usage_updated`, `quota_updated`, `keeper_updated`,
  `settings_updated`, `quota_recovered`) with backoff reconnect and automatic
  catch-up.
- **Installability**: a web app manifest and icons support Home Screen
  installation; the service worker handles push notifications only and caches
  no API data.

## Manual lifecycle

`tokenpulse remote start | stop | status` manages a detached `serve` without
calling systemctl or launchctl.

- `start` probes `serve.sock` first. A running server is reported with its
  `managedBy` value and URL and is not started again. Otherwise it launches
  `<executable> serve --quiet` detached in a new session and waits for the
  socket. On timeout it exits with an error carrying the tail of the newest
  log file under `<data dir>/log/`; it never reports success.
- `stop` reads `managedBy`: `daemon` sends `/api/shutdown` and waits for the
  socket and `runtime.lock` to be released; `systemd` and `launchd` are refused
  with the command that manages them; `standalone` is refused because the TUI
  owning the runtime must exit; a server that is not running is reported as
  already stopped.
- `status` keeps its version and scan-time lines and adds `management:` with
  `daemon`, `systemd`, `launchd`, `standalone`, or `not running`.
- The Desktop TUI **Web remote** toggle calls the same detached start and stop
  functions as the CLI.

## Service

`tokenpulse service install | uninstall | status`

- Linux: a systemd user unit `tokenpulse.service` running the absolute path of
  the current executable with `serve`, `Restart=on-failure`; `install` enables
  and starts it, `uninstall` stops, disables and removes it.
- macOS: a launchd agent in `~/Library/LaunchAgents/` with `RunAtLoad` and
  `KeepAlive`, loaded with `launchctl bootstrap`, removed with `bootout`.
- `status` prints whether the unit is installed and whether `serve` answers on
  the local socket.
