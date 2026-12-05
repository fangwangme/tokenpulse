# TUI Module

The desktop dashboard uses Bubble Tea and Lip Gloss over `runtime.Client`.
Binding behavior is in [`../specs/tui-usage.md`](../specs/tui-usage.md), with
theme and table layout rules in [`../specs/tui-theme.md`](../specs/tui-theme.md)
and [`../specs/tui-table-layout.md`](../specs/tui-table-layout.md).

## Files

- `tui.go` — model, update loop, data commands and cache keys, event
  subscription, settings patches, and the Web remote toggle.
- `attach.go` — attaches to a running `serve` via `SocketClient` over
  `serve.sock`, or boots an in-process `Runtime` (`InProcessClient`) when
  standalone.
- `overview.go`, `models.go`, `daily.go`, `activity.go`, `quota.go`,
  `keeper.go`, `settings.go` — page renderers and page keys.
- `canvas.go` — a small cell buffer, borders, and splits; pages place text at
  exact coordinates instead of nesting boxes.
- `theme.go` — company and agent colors, gauges, heatmap palettes, and
  auto/light/dark theme detection.
- `format.go` and `table.go` — compact tokens, money, percent deltas, source
  labels, model/agent column sizing, and scroll helpers.
- `help.go` — the agent filter and keybinding overlays.

## Tabs

- **Overview** — KPI row, stacked company chart (tokens or cost), top models.
- **Models** — sortable table; `Enter` opens the model detail.
- **Daily** — sortable table with the vs-7-days column; `Enter` opens the day
  detail.
- **Activity** — one-year Monday-start heatmap, period overview, and selected
  day detail.
- **Quota** — provider cards in `display.quota_provider_order`, gauges, pace,
  resets, credits, and extra usage.
- **Keeper** — engine and per-agent switches, wakeup times, weekly targets,
  manual pings, and newest-first executions.
- **Settings** — live config keys, theme, **Web remote** toggle, and quota
  provider rows with `J`/`K` ordering.

Overview, Models, and Daily share one range (default `30d`) and the agent
filter. Activity, Quota, Keeper, and Settings ignore the range.

## Runtime boundary & refresh ownership

`internal/tui` never opens SQLite directly; every read and write goes through
`runtime.Client`:

- **Standalone (`InProcessClient`)**: when `runtime.lock` is free, the TUI hosts
  `*runtime.Runtime` in-process (also exposing `serve.sock` without a TCP port)
  and owns scanning, quota refresh, Keeper scheduling, and notifications.
- **Attached (`SocketClient`)**: when `serve` (or another TUI) holds
  `runtime.lock`, the TUI talks over `serve.sock`, subscribes to local WebSocket
  events, and forwards `r`, settings patches, and Keeper pings to the owner. If
  a detached `serve` exits while the TUI is open, the TUI falls back to an
  in-process runtime once the lock frees.
- **Unified auto-refresh**: when `display.auto_refresh_secs` is `0`, `serve`
  disables background polling and the open TUI calls `AutoRefresh` every 5
  minutes (deduplicated on the server).

## Keys

Global and per-page keybindings are documented in
[`../USAGE.md#tui-keybindings`](../USAGE.md#tui-keybindings) and
[`../specs/tui-usage.md`](../specs/tui-usage.md).
