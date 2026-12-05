# TokenPulse - Design Document

## Overview

TokenPulse is a single Go binary that tracks AI coding agent usage, checks
subscription quota, optionally runs Session Keeper pings, and exposes the data
through a TUI, CLI, and mobile web app.

- **Quota** — on-demand, read-only quota checks for Claude Code, Codex,
  OpenCode Go, and Antigravity.
- **Usage** — a local SQLite ledger of session usage, priced from an
  official-provider-first catalog and shared across the TUI, CLI, and phone app.
- **Remote mode** — `tokenpulse serve` owns scanning, quota refreshes, and
  Keeper execution while serving the embedded mobile PWA and syncing with the
  TUI over a local Unix socket.

Supported usage sources: Claude Code, Codex, OpenCode, Gemini CLI, Pi,
GitHub Copilot, and Antigravity.

The binary is cgo-free and statically linked. The TUI uses Bubble Tea; the
phone app is Solid + TypeScript + Vite and is embedded at build time.
Authoritative behavior lives in `docs/specs/`; this document summarizes the
architecture.

---

## Current architecture

```
agent session files / APIs
        │
        ├── internal/usage   parsers + SQLite ledger (usage.db)
        ├── internal/quota   read-only fetchers + cache (tokenpulse.db)
        └── internal/pricing catalog, price periods, cost lookup
                    │
             internal/scan   one refresh: price, parse, ingest, rebuild
                    │
        ┌───────────┼────────────┐
        │           │            │
 internal/report  internal/cli  internal/keeper
        │                        │
        └─────────┬──────────────┘
           internal/runtime   single writer, flock, refresh loop, event bus
                  │
        ┌─────────┴──────────┐
   internal/tui       internal/remote
  (thin client)   (HTTP/WS + embedded web/)
```

- `internal/usage` writes `usage.db`: normalized messages, daily model/session
  rollups (`daily_model_usage`, `daily_session_usage`), per-file incremental
  cursors (`scanned_files`), and per-source scan health (`source_refresh_state`).
  A scan replaces the rows it parsed, preserves stored costs for unchanged rows,
  and rebuilds affected days in one transaction. Parser versions, incremental
  cursors, and migration rules are documented in
  [`specs/usage-sources.md`](specs/usage-sources.md) and
  [`specs/runtime.md`](specs/runtime.md).
- `internal/quota` reads provider credentials without ever refreshing or writing
  them. Snapshots, observation history, and daily/monthly compacted summaries
  live in `tokenpulse.db` ([`specs/quota.md`](specs/quota.md),
  [`specs/quota-providers.md`](specs/quota-providers.md)).
- `internal/pricing` selects one price per model from the merged models.dev and
  LiteLLM catalog, stores dated price periods, and computes message costs
  ([`specs/pricing.md`](specs/pricing.md)).
- `internal/scan` syncs pricing, parses enabled sources in parallel, ingests
  messages, records per-source health, and commits incremental cursors only
  after ingest succeeds.
- `internal/report` serves rollup-backed usage reports, day details, and model
  details with a 64-entry generation-guarded LRU cache shared across the TUI,
  CLI, and phone app ([`specs/usage-report.md`](specs/usage-report.md)).
- `internal/runtime` is the single logical writer and scheduler for a data
  directory, guarded by an OS `flock` (`runtime.lock`). It owns scanning,
  quota refreshes, the 60-second manual cooldown and 5-minute foreground
  auto-refresh gate, Keeper scheduling, daily history compaction, and an event
  bus. Both `internal/tui` and `internal/remote` consume it through the same
  `runtime.Client` / `*runtime.Runtime` boundary.
- `internal/remote` is a thin transport layer over `internal/runtime` that
  serves the embedded PWA, JSON API, WebSocket broadcasts (via non-blocking
  per-client queues), pairing, validated settings patches, Tailscale resolution
  with startup retries, Web Push, daily rotating logs (14-day retention),
  detached `serve` start/stop lifecycle, and the local Unix-socket
  `SocketClient` ([`specs/remote.md`](specs/remote.md)).
- `internal/keeper` schedules optional agent pings in isolated process groups,
  retries failed daily wakeups within the local day, and records executions in
  `tokenpulse.db` ([`specs/keeper.md`](specs/keeper.md)).
- `internal/service` installs `serve` as a systemd user unit or launchd agent.
- `internal/tui` is a thin Bubble Tea frontend over `runtime.Client`
  (`InProcessClient` locally, or `SocketClient` attached to a background
  `serve`), including a `Web remote` toggle in Settings
  ([`specs/tui-usage.md`](specs/tui-usage.md)).
- `internal/cli` implements every command and the text/JSON/CSV outputs
  ([`specs/cli.md`](specs/cli.md)).

### Startup and refresh

`tokenpulse` reads the ledger first. If `serve` is running, it reuses the
serve-owned scan and cache; otherwise it scans in the background and shows the
TUI immediately. `--no-scan` upgrades an older ledger schema once if needed,
then reads only the cached ledger without starting a scan. Read-only queries
open SQLite with `mode=ro`, so a concurrent scan cannot produce `SQLITE_BUSY`.
`serve` opens its local socket and warms its caches first, then refreshes usage
and quota immediately and on the configured interval. When
`display.auto_refresh_secs` is 0, the background loop stops after the startup
refresh and open foreground TUI/Web clients request a refresh every five
minutes, deduplicated on the server.

### Data model

`internal/provider` defines `QuotaSnapshot`, `RateWindow`, `CreditInfo`,
`TokenBreakdown` and `UnifiedMessage`; `internal/report` defines the report
types. An **agent** is the client tool (`claude`, `codex`, `antigravity`, …),
a **provider** is the backend/company, and `client_detail` keeps runtime
variants such as Antigravity CLI/Desktop separate while reports aggregate them
as one agent.

---

## Project structure

```
tokenpulse/
├── main.go                       # CLI entrypoint
├── internal/
│   ├── cli/                      # commands and text/JSON/CSV output
│   ├── config/                   # config.toml model and persistence
│   ├── format/                   # shared money/number display
│   ├── keeper/                   # scheduled agent pings and history
│   ├── modelid/                  # canonical model ids and companies
│   ├── notification/             # quota-recovery alerts
│   ├── paths/                    # data-directory resolution
│   ├── pricing/                  # catalog, price periods and reprice
│   ├── provider/                 # shared data contracts
│   ├── quota/                    # read-only fetchers, cache, and compaction
│   ├── remote/                   # serve, auth, API, Tailscale, push, client
│   ├── report/                   # shared rollup-backed usage report queries
│   ├── runtime/                  # single-writer runtime, flock, event bus, Client
│   ├── scan/                     # refresh orchestration
│   ├── service/                  # systemd/launchd install
│   ├── summary/                  # CLI JSON/text summary builder
│   ├── tui/                      # Bubble Tea dashboard (tui, attach, canvas, theme, pages)
│   ├── usage/                    # parsers, file cursors, and SQLite ledger
│   └── version/                  # the single version constant
├── web/                          # Solid + TypeScript + Vite phone app
├── npm/                          # launcher and package assembly
├── testdata/parity/              # synthetic parser and quota fixtures + parity goldens
└── docs/specs/                   # binding behavior
```

---

## Surfaces

- **CLI** — interactive TUI on a terminal, plain-text/JSON/CSV/raw reports,
  `init`, `config`, `reprice`, `serve`, `remote start|stop|status|url|reset-token`,
  and `service install|uninstall|status`. Full command reference in
  [`USAGE.md`](USAGE.md) and [`specs/cli.md`](specs/cli.md).
- **Desktop TUI** — seven tabs (`Overview`, `Models`, `Daily`, `Activity`,
  `Quota`, `Keeper`, `Settings`) rendered over `runtime.Client` via a
  fixed-coordinate cell buffer (`canvas.go`), `attach.go`, `theme.go`, and
  per-page renderers. Attaches to a running `serve` over `serve.sock` or hosts
  an in-process runtime locally. See
  [`USAGE.md#terminal-dashboard-tui`](USAGE.md#terminal-dashboard-tui) and
  [`specs/tui-usage.md`](specs/tui-usage.md).
- **Phone app** — Solid + TypeScript + Vite PWA under `web/`, embedded into the
  binary via `go:embed` (or served from disk via `serve --web-dir`). Pairing
  exchanges a fragment token for a hashed session cookie; live updates flow over
  WebSocket and quota-recovery alerts over Web Push. See
  [`specs/remote.md`](specs/remote.md).

---

## Dependencies

| Module | Purpose |
|---|---|
| `net/http` + `gorilla/websocket` | API, pairing and the live event stream |
| `modernc.org/sqlite` | pure-Go SQLite, no cgo |
| `charmbracelet/bubbletea` + `lipgloss` | TUI framework |
| `BurntSushi/toml` | `config.toml` |
| `SherClockHolmes/webpush-go` | Web Push |
| `skip2/go-qrcode` | pairing QR code |
| `klauspost/compress/zstd` | compressed Codex rollouts |
| `web/` (Solid + TypeScript + Vite) | mobile PWA embedded with `go:embed` |

---

## Adding a source

1. Add a parser in `internal/usage` implementing `Parser` (`Name`,
   `ParserVersion`, `SessionPaths`, `Parse`, `IncrementalMode`), plus a test.
2. Register it in the `parsers` function in `internal/scan/scan.go` and in
   `ProvidersFromConfig`.
3. Add the source name and colors to the report/TUI/web agent lists.
4. Add a synthetic fixture under `testdata/parity/` and update the golden.
5. Document the paths and edge cases in `docs/specs/usage-sources.md`.

Adding a quota provider follows the same shape in `internal/quota`, plus its
read-only credential path and `docs/specs/quota.md` entry.
