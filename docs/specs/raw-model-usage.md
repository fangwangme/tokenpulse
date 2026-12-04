# Raw Model Usage Inspection Spec

## Purpose
Allow inspection of un-normalized, raw model usage for a specified date (defaulting to today) via the CLI without disturbing canonical model normalization in the TUI or daily aggregations. This allows developers to observe model routing shifts (e.g. `served_model`), tier variations (e.g. `-high`, `-medium`, `-low`, `-thinking`), and internal snapshots.

## CLI Interface
- `tokenpulse --raw [--date <YYYY-MM-DD>] [--json] [--no-scan]`
- `tokenpulse usage --raw [--date <YYYY-MM-DD>] [--json] [--no-scan]`
- Behavior:
  - Refreshes the ledger first unless `--no-scan` is supplied.
  - If `--date` is omitted, defaults to the current local date.
  - `--date` requires `--raw`; supplying `--date` without `--raw` exits with an error.
  - If `--json` is supplied, emits a JSON document containing date, summary totals, and an array of raw model objects (including `input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_write_tokens`, `reasoning_tokens`) with six-decimal costs.
  - Otherwise, emits a text table containing `Source`, `Raw / Served Model`, `Tier / Alias`, `Canonical`, `Total Tkns`, `Cost USD`, and `Calls` (detailed In/Out/CR/R columns stay in `--json`, matching `cli.md`).
  - Rows are grouped by Agent (Source Total Tkns DESC), then Canonical Model Total Tkns DESC, then Raw Variant Total Tkns DESC.

## Core Storage API
- `Store.LoadRawModelsForDate(date string) ([]RawModelRow, error)`
- `Store.CountDistinctSessionsForDate(date string) (int64, error)`
- Queries `usage_messages` for rows where `date = ?1`.
- Groups by canonical source (`canonicalSourceSQL`), `COALESCE(NULLIF(served_model, ''), model_id)`, and `model_id`.
- Returns:
  - `Source`: Canonical source name.
  - `RawModelID`: Physical served model routing (from `served_model` or fallback `model_id`).
  - `TierModelID`: Ingested model alias / tier (e.g. `gemini-3-8-flash-high`).
  - `CanonicalModelID`: Canonical normalized model identifier (e.g. `gemini-3-8-flash`).
  - `InputTokens`, `OutputTokens`, `CacheReadTokens`, `CacheWriteTokens`, `ReasoningTokens`, `TotalTokens`.
  - `CostUSD`: Sum of precomputed message costs.
  - `MessageCount`: Total message count.
  - `SessionCount`: Count of distinct sessions for this specific model variant.
- Distinct session totals across the whole date are queried independently via `CountDistinctSessionsForDate` to prevent multi-model session double counting.
