# Usage Module

The usage module turns local agent history into the SQLite ledger every surface
reads. Binding behavior is in [`../specs/usage-sources.md`](../specs/usage-sources.md),
[`../specs/model-ids.md`](../specs/model-ids.md) and
[`../specs/antigravity-model-aliases.md`](../specs/antigravity-model-aliases.md).

## Pipeline

1. `internal/scan` discovers and parses every selected source in parallel.
2. Parsers return `provider.UnifiedMessage` rows with source, client, model,
   session, message key, timestamp, and token breakdown.
3. `internal/usage.Store` upserts rows into `usage_messages`, collapses
   cross-client Antigravity duplicates, rebuilds `daily_model_usage` and
   `daily_session_usage` for affected dates in one transaction, and commits
   incremental file cursors only after ingest succeeds.
4. `internal/report` answers usage reports, day details, and model details from
   the daily rollups with a generation-guarded LRU cache.
5. `internal/summary` formats the CLI text/JSON summary shape.

## Sources

| Agent | Implementation |
| :--- | :--- |
| Claude Code | `claude.go` — `projects` and `transcripts` JSONL |
| Codex | `codex.go` — plain and `.jsonl.zst` zstd rollouts, cumulative counters, and forks |
| Copilot | `copilot.go` — OTEL events and `session-state` summaries |
| OpenCode | `opencode.go` — 1.x/2.x SQLite databases |
| Gemini CLI | `gemini.go` — legacy JSON and streamed JSONL |
| Pi | `pi.go` — session JSONL |
| Antigravity | `antigravity*.go` — local conversation SQLite/protobuf, language-server RPC, and learned aliases |

File-backed sources skip unchanged files via `scanned_files` cursors and replace
rows by changed session; OpenCode upserts by message id; Antigravity reads its
local cache and scopes model re-resolution to recently dated or synced rows,
running a full pass only on `--rebuild-all` or when the `(aliases, releases)`
fingerprint changes.

## Store

`usage.db` (schema version `8`) keeps:

- `usage_messages` — one row per ledger key `(source, client, message_key)` with
  token counts, stored cost, and the `unpriced` flag;
- `daily_model_usage` / `daily_session_usage` — daily rollups read by reports
  and CLI summaries;
- `scanned_files` — per-file `(mtime_ns, size, byte_offset, parser_version)`
  cursors for append-only JSONL sources;
- `source_refresh_state` — incremental refresh anchor and per-source scan
  health (`last_attempt_at`, `last_success_at`, `error`);
- `model_price_periods` / `model_releases` — see [`pricing.md`](pricing.md);
- `app_state` — `scanned_at`, `canonical_model_version`, reprice timestamps, and
  one-time repair markers (such as `codex-zstd-repair-v1`).

A parser version change triggers a stale-parser rebuild. Upgrading a pre-0.7 or
pre-0.8 database writes a WAL-safe `*.pre-0.7.<timestamp>.bak` or
`*.pre-0.8.<timestamp>.bak` backup (mode `0600`) before applying forward
migrations.
