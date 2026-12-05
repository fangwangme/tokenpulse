# Runtime, Storage, and Build

Operational rules shared across every TokenPulse command and build target.

## Data directory

- Default data directory: `~/.local/share/tokenpulse`, created with mode `0700`
  (and tightened to `0700` on first use).
- `TOKENPULSE_DATA_DIR` moves the entire data directory (databases, config,
  lock, Unix socket, cache, and logs).
- `TOKENPULSE_CONFIG_PATH` overrides only `config.toml`.
- Persistent files: `config.toml`, `usage.db` (ledger, daily rollups, file
  cursors, price periods, refresh state), `tokenpulse.db` (quota cache,
  observation/Keeper history, compacted summaries), `keeper_state.json`,
  `pricing-cache.json`, `antigravity-cache/` (`cache.db`, `model-aliases.json`),
  `remote.json`, `vapid.json`, `runtime.lock`, `serve.sock`, `serve.url`, and
  `log/`.

## Test runs

`TOKENPULSE_ENV=test` isolates development and test runs from production state:

- Every surface reports the version as `<version> (test)` (`--version`, TUI
  header, `/api/state`, phone header).
- `TOKENPULSE_DATA_DIR` is mandatory; starting in test mode without it exits
  with an error.
- `serve` defaults to ports `14120` (HTTP) and `18444` (Tailscale HTTPS) and
  never modifies a production Tailscale Serve mapping.
- `tokenpulse service install` refuses to install a system unit from a test run
  so test paths or ports are never written into systemd or launchd.

## Database safety and migrations

- SQLite databases run in WAL mode with a 5-second busy timeout so `serve`, the
  TUI, and CLI reads operate concurrently without `SQLITE_BUSY`.
- Schema updates are forward-only migrations keyed by `PRAGMA user_version`;
  upgrading never rebuilds from session files because historical source files
  may no longer exist on disk.
- Before applying a major schema migration or `tokenpulse reprice --apply`,
  TokenPulse writes a WAL-safe backup (`VACUUM INTO`) next to the database with
  mode `0600` under a unique timestamped filename (never overwriting an earlier
  backup).
- Logging always goes to rotating files under `<data dir>/log/` — never stdout
  while the TUI or headless `serve` runs.

## Build and distribution

- Release binaries are statically linked without cgo (`CGO_ENABLED=0`) for
  `darwin/amd64`, `darwin/arm64`, `linux/amd64`, and `linux/arm64`.
- `internal/version/version.go` holds the single release version constant;
  `web/package.json` matches it, and `npm/scripts/build-packages.mjs` rejects
  any tag mismatch.
- `web/dist/index.html` stays committed as a small placeholder page so a plain
  `go build` succeeds without Node; release builds run the Vite build first to
  embed the full phone PWA.
- CI checks `gofmt -l .`, `go vet ./...`, `go test ./...`, `go test -race ./...`,
  and the web app's typecheck, tests, and build.
