# CLI

`tokenpulse` prints the interactive dashboard when stdin and stdout are
terminals and `TERM` is not `dumb`; otherwise it prints the text summary. `q`
or Ctrl+C quits. Version output is `tokenpulse <version>` (`<version> (test)`
under `TOKENPULSE_ENV=test`).

## Global flags

| Flag | Meaning |
| :--- | :--- |
| `--since <YYYY-MM-DD>` | Only parse and show usage from this date |
| `--refresh-days <A:B>` | Reparse one date range; `B` must not precede `A` |
| `--refresh-pricing` | Fetch the price catalog now |
| `--rebuild-all` | Reparse every source from scratch |
| `--csv daily\|models` | CSV instead of text or the dashboard; rejects unknown formats and conflicts with `--json` |
| `--json` | JSON instead of text or the dashboard |
| `--no-scan` | Read the cached ledger; upgrade an old schema once, then never start a scan |
| `--no-tui` | Plain text even on a terminal |
| `--log` | Write usage timing to `log/usage-YYYY-MM-DD.log`; also turns on debug mode |
| `--debug` | Debug mode (same as `TOKENPULSE_DEBUG=1`): per-parser parse/ingest timings to the rotating log in the TUI, to stderr for report output |
| `--raw`, `--date <YYYY-MM-DD>` | Raw model usage for a date (default today); refreshes the ledger first unless `--no-scan` is set; `--date` requires `--raw` |
| `-h`, `--help`, `-V`, `--version` | Help and version |

A run reads the ledger first. If another runtime (`serve` or an in-process TUI)
holds `runtime.lock`, normal CLI reads reuse its cached ledger (`mode=ro`) or
request a refresh over `serve.sock`; `--no-scan` always reads the cache and
never starts a scan or background refresh loop. Explicit write flags
(`--refresh-days`, `--refresh-pricing`, `--rebuild-all`) acquire `runtime.lock`
and exit with an error if another instance already holds it. `reprice` forwards
to `serve.sock` when a runtime is running, or acquires `runtime.lock` directly.

## Commands

- `tokenpulse init [--default]` — setup. `--default` enables detected providers
  and writes the config; the interactive selector is not part of the Go build.
- `tokenpulse usage [--raw] [--date] [--json]` — the same report as the root
  command.
- `tokenpulse config show` — provider states, display settings and per-agent
  Keeper rows with the resolved model.
- `tokenpulse config enable|disable <provider>` — only quota providers.
- `tokenpulse config set KEY=VALUE` — see `config.md`. With `serve` running,
  `enable`, `disable` and `set` send one validated patch over its Unix socket
  instead of rewriting `config.toml` behind the daemon.
- `tokenpulse config test-notification` — fires one sample recovery at the
  configured level.
- `tokenpulse reprice [--apply --yes --expect <fingerprint>] [--json]` — see
  `pricing.md`.
- `tokenpulse serve ...` — see `remote.md`.
- `tokenpulse remote start|stop|status|url|reset-token` — starts or stops a
  detached `serve` (`remote.md` "Manual lifecycle"); reports the local socket,
  management mode, and last-scan time; prints the pairing URL and QR; or resets
  the token and invalidates all sessions.
- `tokenpulse service install|uninstall|status` — see `remote.md` "Service".

Every subcommand accepts `-h`/`--help` and prints its own usage instead of the
root help.

## Text output

`=== Usage Summary ===` with total cost, tokens, messages, sessions, active
days, average daily cost and tokens; `=== By Provider ===` (name uppercased,
tokens, cost, messages, sessions); `=== By Model ===` (`model [sources]`);
`=== Recent Daily Totals ===` (last 365 days); `=== Weekly Totals ===` (last 8
weeks); `=== Monthly Totals ===` (last 6 months); a final loaded-messages line.
Quota follows: per provider its plan/account as the display setting allows, one
line per window (`label: percent used|remaining (resets in Xh Ym)`), credits and
banked resets. With no data: `No usage data found in the local ledger.` on
stderr, followed by the checked source paths.

Counts use comma grouping; costs use the compact money format in
`usage-report.md` "Numbers". JSON and CSV keep exact numbers.

## JSON

`{ "usage": UsageSummary, "quota": [QuotaSnapshot] }`. `UsageSummary` keeps the
0.6.x snake_case shape: `total_cost`, `total_tokens`, `message_count`,
`session_count`, `active_days`, `avg_daily_cost`, `max_daily_cost`,
`avg_daily_tokens`, `max_daily_tokens`, `daily`, `weekly`, `monthly`,
`by_provider`, `by_model`. Each daily row has `date`, token fields, `cost`,
`messages`, `sessions` and the two intensity buckets. Weekly/monthly rollups
carry `label`, `start_date`, `end_date`, totals, messages, sessions and
`active_days`. Providers have `provider`, `cost`, `tokens`, `message_count`,
`sessions` and `percent`; models add `model`, `provider`, `source`, cache fields,
`message_count`, `session_count` and `percent`. Quota snapshots use the API
shape (camelCase, `remote.md`).

With no data, `--json` prints an empty summary.

## CSV

- `daily`: `date,source,total_tokens,cost_usd,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,messages,sessions` — one row per `(date, source)` aggregated across models with distinct sessions (never duplicated per model).
- `models`: `model,provider,source,tokens,cost_usd,messages,sessions,percent`

Six decimals for costs.

## Raw output

Table columns: Source, Raw / Served Model, Tier / Alias (or `-`), Canonical,
Total Tkns, Cost USD, Calls. The detailed In/Out/CR/R values are in the JSON
payload, not the text table. Rows are grouped by agent (total tokens
descending), then canonical model, then raw variant. The
JSON shape is `{date, total_tokens, total_cost_usd, message_count,
session_count, models: [...]}` with the raw fields and six-decimal costs.
`--date` must parse as `YYYY-MM-DD`.
