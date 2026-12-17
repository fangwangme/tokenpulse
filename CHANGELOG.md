# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.8.11] - 2026-12-18

### Added
- **Antigravity Orca sessions**: local usage sync reads conversation databases from Orca ACP session app data directories (`~/.config/orca/agy-sessions/*/conversations`) and imports them as `antigravity-cli` sessions.

## [0.8.10] - 2026-12-15

### Changed
- **Keeper model selection**: Antigravity Gemini pings choose the lowest output-price model from the pricing catalog (with newest version and lowest thinking level breaking ties), Antigravity Claude and OpenAI groups follow saved family priorities (Haiku → Sonnet → Opus → Fable; Luna → Terra → Sol → Astra), and the legacy Flash/Low alias filter and generic tier heuristic are removed.

### Fixed
- **Keeper Antigravity pricing**: grouped weekly pings read `pricing-cache.json` from the data directory even when `config.toml` lives elsewhere.

## [0.8.9] - 2026-12-05

### Fixed
- **Quota windows**: a long window that displays 100% used (or 0% remaining) now counts as used up when muting shorter windows in the same family group, so a provider-reported value just below 100 no longer leaves the shorter window looking available.

## [0.8.8] - 2026-12-05

### Fixed
- **Quota windows**: a shorter window that still has quota left is muted when a longer window in the same family group is exhausted, on the phone and desktop web app and in the TUI, in dark and light themes.

## [0.8.7] - 2026-12-05

### Added
- **Unified auto-refresh**: `display.auto_refresh_secs = 0` now disables `serve` background polling, while an open foreground TUI and a visible phone app request one refresh every five minutes, deduplicated on the server.
- **Quota history compaction**: aged quota observations, credits and fetch failures roll up into daily summaries and aged Keeper runs into monthly summaries, with daemon logs rotating daily and kept for 14 days.
- **Incremental scanning**: append-only JSONL sources skip unchanged files and surface per-source scan health in `/api/state`.
- **Manual remote lifecycle**: `tokenpulse remote start|stop` starts or stops a detached `serve` without systemctl or launchctl; `start` is idempotent, `stop` follows the reported management mode, and `status` shows that mode.

### Changed
- **Antigravity provenance**: legacy `antigravity-cli`, `antigravity-desktop`, and `antigravity-ide` rows stay in the ledger; reports map them to `antigravity` and prefer a canonical row by `message_key`, so duplicate variants count once.
- **Faster reports**: period, day, company and model aggregations read the daily rollup, cached reports are checked before SQLite and returned defensively, and the report cache holds 64 entries.
- **Keeper safety**: commands run in their own process group and are killed as a group on timeout, model-resolution failures are recorded, failed daily wakeups retry at 15/30/60 minutes up to three times within the same local day, and `keeper_state.json` writes atomically.
- **Settings**: phone and CLI settings share one validated patch path, `config set`, `enable` and `disable` patch a running `serve` instead of writing the file behind it, and `serve` keeps its last good configuration when `config.toml` fails to parse, reporting `configError`.
- **Keeper**: weekly failure state is deleted on success, so `keeper_state.json` no longer restores a healthy target as failed with the shorter cooldown.
- **TUI Selected Day**: the activity panel prints the full `Sessions` label instead of `Sess`.
- **CLI**: `--csv daily` emits one row per date and source, `--raw` refreshes the ledger unless `--no-scan`, `--csv` conflicts with `--json`, and `--date` requires `--raw`.

### Fixed
- **Pricing**: published zero cache rates stay zero, a one-time upgrade backfills cache-rate set flags on old periods and recomputes every affected model's history, catalog flag changes open a new period instead of repricing history, `o1`/`o3`/`o4` resolve to official OpenAI prices, catalog refreshes no longer block readers, failed model recomputations survive a later sync, and a coalesced forced load returns the in-flight fetch error when no catalog is available.
- **Cached reports**: `--no-scan`, the attached TUI and `serve` upgrade the ledger schema before opening a read-only handle, so an old ledger without `daily_session_usage` no longer fails with a missing-table SQL error.
- **Parsers**: OpenCode scan errors and missing timestamps no longer produce synthetic rows, Codex keeps total-only compacted steps, Pi missing timestamps stay stable, Gemini ignores empty session ids and zero-token rows, and Copilot keys no longer collide.
- **Incremental scanning**: parser cursors are committed only after the ledger ingestion succeeds, so a transient database failure is retried on the next scan instead of treating the files as unchanged; a zero refresh start no longer falls back to 1969.
- **Report cache**: a report computed during a concurrent `Clear` can no longer repopulate stale data, metadata is generation-guarded, and the read handle is synchronized with shutdown.
- **Keeper**: the TUI and Web show executions newest-first, daily failure retries stop at local midnight and after three backoff attempts instead of stamping the next day as already triggered, a running `serve` keeps using its last good Keeper configuration when the file is temporarily broken, placeholders inside double-quoted commands are escaped safely, and a timeout returns even when a grandchild keeps the output pipes open.
- **Refresh controls**: the attached TUI offers the `0` interval again; an attached TUI with an old daemon cache refreshes on the first status instead of waiting five minutes; manual refreshes keep the 60-second cooldown; foreground automatic refreshes use the 5-minute window on both Usage and Quota pages, including an empty Quota snapshot, gate from the request start so the cadence is not doubled, and do not reset their timer on a throttled response; automatic refreshes no longer show throttle toast or status banners.
- **Empty details**: an empty day or model detail sheet serializes `agents` and `perDay` as lists, so the phone opens it without a `TypeError`.
- **Antigravity comparisons**: today's same-time comparison applies the same canonical-source and `message_key` dedup as the daily rollup, so legacy and canonical rows count once.
- **Remote safety**: quota and usage reads no longer race on cached slices, `/api/quota` strips accounts per `account_display`, `/api/keeper` returns newest-first with a bounded limit, pairing rate limits use the proxy-appended forwarded identity instead of a spoofable first entry, and WebSocket broadcasts no longer block on a stalled phone.
- **Frontend build**: the tracked `web/dist/index.html` stays the documented placeholder, so a plain `go build` no longer embeds hashes for missing JavaScript and CSS assets; gzip compression is skipped for Range and 206 responses so partial assets stay valid.
- **State caches**: `config.toml` and `remote.json` are re-read when their content hash changes, so a same-size edit within one mtime tick is not missed.
- **Notifications**: the TUI and headless daemon no longer write BEL or OSC 9 to stdout, and Linux terminal notifications ring once.

## [0.8.6] - 2026-12-04

### Fixed
- **Phone today with no usage**: an empty usage report now serializes `days` and `models` as empty lists, and the phone normalizes missing lists, so the today view renders `$0.00` / `0` with its empty state instead of staying on loading skeletons.

## [0.8.5] - 2026-12-02

### Fixed
- **TUI Quota pace markers**: the expected-progress marker now stays visible when it falls inside the gauge's filled share in both `used` and `remaining` display modes, and is clamped to the last gauge cell instead of disappearing at the right edge. Exhausted and not-started windows still show no marker.

## [0.8.4] - 2026-12-02

### Fixed
- **Tailscale startup race in `tokenpulse serve`**: when default startup falls back to `local` mode because `tailscaled` is not yet `Running`, `serve` now retries Tailscale detection in the background up to 5 times (`2s`, `5s`, `15s`, `30s`, `60s`), upgrading in place to `tailscale-serve` (Host allowlist, `Secure` session cookies, `serve.url`, and runtime `webUrl`) without restarting its `127.0.0.1` listener, or staying permanently in `local` mode once retries are exhausted or a conflicting Serve mapping is detected.

## [0.8.3] - 2026-11-27

### Changed
- **Phone app startup**: a previously paired phone renders the tab shell and the opening Usage skeleton before `/api/state` resolves, starts the first-screen state, usage, and quota requests together, and fills values only from the fresh responses. No usage or quota value from a previous session is shown while waiting; a 401 still returns to pairing and clears the marker, and other load failures keep the shell visible.

## [0.8.2] - 2026-11-27

### Added
- **Activity legend level ranges**: left-clicking a legend block shows `Level N: <low> - <high>` in the heatmap footer for tokens or cost; clicking it again or pressing `t` / `c` clears it.

### Changed
- **Fixed-width Overview chart bars**: 2, 3, or 4 columns by chart width (`<80` / `80–139` / `140+`), solid with no gap and centred; longer ranges draw the newest days that fit, and the title counts the drawn days.
- **Activity key hints**: `[` / `]` no longer scroll selected-day details (use the mouse wheel instead), and the help line reads `↑↓ select` like the other pages.
- **Auto theme prefers OS appearance**: OS appearance now takes precedence over OSC 11 terminal queries so a dark chrome reply cannot override a light desktop, and OS switches are picked up on refresh instead of a 3-second timer; `TOKENPULSE_THEME`, `COLORFGBG`, and `TERM_BACKGROUND` still take precedence.

### Fixed
- **No `N models` footer**: Models and Overview Top Models omit the footer when every row fits; the `↑`/`↓` scroll hint still appears when rows overflow.

## [0.8.1] - 2026-11-27

### Added
- **Clickable range pills and mouse interactions**: the Overview/Models/Daily range presets (`1 today`..`6 custom`) render as clickable pill buttons and respond to left clicks; Activity supports clicking heatmap cells to select dates and mouse-wheel scrolling in the detail pane; Keeper supports clicking agent cards and mouse-wheel scrolling in the execution log.
- **Per-day company breakdown in usage reports**: `report.Report.Days` now includes per-company (`anthropic`, `openai`, `google`, `other`) token and cost totals from a single query, and supports days-only requests for the Activity heatmap.
- **Debug logging mode**: added `--debug` (alongside `--log`) and `TOKENPULSE_DEBUG=1` to emit per-parser parse/ingest timings, Antigravity normalization mode/counts, and refresh stage durations (to the rotating log in the TUI and `serve`, to stderr for report output), plus always-on slow-refresh warnings.

### Changed
- **Instant Overview chart and Activity heatmap**: Overview renders stacked company bars on the first frame without N+1 `UsageModel` requests; Activity preloads in the background, stays cached across Overview/Models/Daily range changes, and incrementally refreshes only today on `usage_updated`.
- **Activity and Keeper visual polish**: Activity follows the same calm palette as Models/Daily/Overview (dim labels, foreground values, cost color, company color on model names only), Keeper restores 0.6.16 provider and status colors, two-line model rows (`model + cost` then `T/I/O/CR/CW`) to prevent `CW` truncation, per-agent total tokens next to the agent cost in Activity and the Daily day detail, and `Total` / `Average` / `Max` rows in `Range Overview`.
- **Cleaner Overview KPI and count formatting**: removed the redundant API pricing estimate and unpriced-model disclaimer lines from the TUI Overview KPI (keeping `vs <from> → <to>` on period ranges), and formatted integer counts below 1,000 without `.00` while keeping decimals on currency amounts.
- **Overview chart fills the width**: each day gets an equal share of the chart width instead of fixed 1–3 column bars, so a 30-day range no longer sits in a narrow centered strip.
- **Theme-aware README screenshots**: README and `docs/USAGE.md` show light or dark screenshots matching the reader's browser theme.
- **Model ID normalization**: folded the `-xhigh` thinking-level suffix into the base canonical model ID (e.g. `gemini-4-hydrogen-xhigh` → `gemini-4-hydrogen`, `gemini-4-neon-xhigh` → `gemini-4-neon`).

### Fixed
- **Overview no longer flickers on background refreshes**: new usage reloads the range data while the current report stays on screen, and each scan reloads once instead of twice (event plus status poll).
- **Auto light/dark theme detection and live refresh**: `display.theme = auto` now detects terminal and OS appearance (`TOKENPULSE_THEME`, startup OSC 11, `COLORFGBG`, `TERM_BACKGROUND`, Linux Freedesktop Portal / `gsettings`, macOS `defaults`) and follows later OS light/dark switches without overriding the startup terminal background; improved light-mode contrast for company/metric colors and Quota pace markers.
- **60-second background refresh bottleneck**: added the missing `usage_messages(source, client, session_id)` index, switched Antigravity's incremental `synced_at` query to the exact previous refresh start cursor, stamped `sessions.parser_version` so empty local `.db` conversations are not re-parsed on every refresh, and gated full-table `normalizeCache` passes behind an `(aliases, releases)` fingerprint.

## [0.8.0] - 2026-11-27

### Added
- **Classic desktop dashboard**: the Go TUI draws the 0.6.16 layout again — seven tabs (Overview, Models, Daily, Activity, Quota, Keeper, Settings), bordered cards, the stacked company bar chart, the one-year Monday-start heatmap, quota gauges, tables and the help overlay.
- **Phone-style range and details**: Overview, Models and Daily share one range (default `30d`, inline custom dates, `[`/`]` shifting); Models opens a model detail and Daily opens the phone's day detail with the vs-7-days column.
- **Activity and provider order**: Activity sums Today, Week, Month, Year and the rolling 7/30-day windows; Quota follows `display.quota_provider_order`, and Settings moves providers with `J`/`K`.
- **Recovery feedback**: `quota_recovered` shows the 0.6.16 toast and a short border pulse.

### Changed
- **TUI data loading**: usage, day and model details, quota, Keeper records and config load as Bubble Tea commands with per-request cache keys, so a range or filter change never renders a stale response.
- **Numbers**: the TUI keeps the 0.7 money format, quota pace and window rules, so it shows the same values as the phone.

## [0.7.2] - 2026-11-27

### Added
- **OpenCode Go quota**: reads the active credential from OpenCode's local SQLite database and displays the Go plan's `5h`, `Weekly`, and `Monthly` windows. Credentials are never copied, refreshed, or written; accounts without a Go subscription stay hidden and clear any stale cache instead of showing an error.
- **Configurable quota provider order**: config schema 6 adds `display.quota_provider_order` (default: Claude Code, Codex, OpenCode Go, Antigravity). The web app's Settings page combines drag-to-reorder and per-provider enable switches in one list, and the TUI and CLI (`--json`, text summary, `tokenpulse config set quota_provider_order=...`) follow the same order.

### Changed
- **Web-focused README**: leads with the mobile web dashboard and two synthetic mobile screenshots (Usage on 7 days by model, and Quota), removing the old TUI screenshots.
- **Quota page header**: removed the redundant top-left `QUOTA` label in the web app, leaving the compact refresh status aligned to the right.

### Fixed
- **Android PWA orientation**: the web manifest requests portrait and an installed Android app calls `screen.orientation.lock("portrait")` where supported, while iOS keeps rotating with its existing landscape layout.

## [0.7.1] - 2026-11-26

### Fixed
- **iOS Home Screen app**: the phone app no longer requests a translucent status bar, so an installed PWA starts below an opaque status bar and reaches the screen's bottom edge without the blurred top strip or the empty band under the bottom tabs. The bottom tab bar spans the screen edge and fills the bottom safe area, the refresh action is a solid accent button that hides with the bar while scrolling, and the shell follows the visual viewport only while a text field is focused and ignores stale readings after the keyboard closes.
- **Usage detail**: the By date sheet now lists cache write tokens for each model, next to cache read and cache hit, using the short CR / CW / Hit labels.

### Changed
- **Defaults**: a new config starts with quota balance refresh off and a 15-minute refresh interval. Existing configs keep their explicit values.

## [0.7.0] - 2026-11-26

### Added
- **Unified runtime & thin TUI client**: `internal/runtime` owns scanning, quota refreshes, Keeper scheduling, and an event bus behind an OS `flock` (`runtime.lock`). Both the TUI and `serve` sit on the same runtime boundary, and TUI Settings includes a `Web remote` toggle that starts or stops a background `serve` daemon (or shows when systemd/launchd manages it).
- **Remote mode**: `tokenpulse serve` runs scanning, quota refreshes, the Keeper and quota-recovery notifications, and serves a mobile PWA over Tailscale Serve HTTPS (LAN on explicit opt-in) with fragment pairing, hashed session cookies, a strict typed settings allowlist, Keeper control and Web Push for quota recovery. The Usage, Quota and Settings pages follow the reference mobile design component by component, under a bottom Usage/Quota/Keeper/Settings tab bar. `tokenpulse service install` installs it as a systemd user unit (launchd on macOS); `tokenpulse remote reset-token|url|status` manages pairing.
- **One usage report** shared by the TUI and the phone: range presets, custom ranges, period and today-to-the-minute comparison, three heatmap layouts, day and model detail, agent filters and a Token/Cost switch.
- **New pricing**: official-provider-first exact-key catalog selection, price periods, an `unpriced` ledger flag, and `tokenpulse reprice` with a dry run, fingerprint guard and 0600 backup.
- **Quota changes**: windows ordered by family then period, corrected pace and level, extra usage, and reset credits. Claude, Codex and Antigravity credentials are read-only and are never refreshed or written.
- **Unversioned Antigravity families**: orchestrator and worker steps resolve to the official Gemini model current on the step's date.
- **Data-directory and test controls**: `TOKENPULSE_DATA_DIR` moves every data file; `TOKENPULSE_ENV=test` marks a run and requires the override.

### Changed
- **Cache-first reads**: `serve` warms the usage and quota caches on start and every page/navigation reads only the cache; scanning and quota fetching stay on the background schedule (`display.auto_refresh_secs`). A manual refresh waits for the work to finish, and a second refresh of the same target within 60 seconds returns the previous cache without calling a provider.
- **CLI/TUI**: a running `serve` owns the scan, so `tokenpulse` reads its ledger instead of scanning again; `--no-scan` reads the cached ledger explicitly. Read commands open SQLite read-only, so a concurrent scan can no longer produce `SQLITE_BUSY`, and the TUI draws its first frame before scanning. The phone shows an offline banner explaining that it is showing the last data loaded in this session.
- **Phone settings**: the accent-color picker is gone; the app uses one fixed accent and only light/dark follows the system. The refresh interval is the primary control, and the quota master switch now actually hides or restores the Quota page.
- **Phone headers**: the bottom tabs own navigation, so the Usage, Quota, Keeper and Settings pages no longer repeat their title at the top. Usage and Quota keep a compact scanned/refreshed time plus the refresh button inside the scroll area, and the range chips wrap instead of clipping "Custom".
- **Private data directory**: the data directory is created with mode `0700` and an existing one is tightened on first use. `tokenpulse service install` refuses to run under `TOKENPULSE_ENV=test`, so a test session cannot install a unit pointing at a worktree directory and the test ports.
- **Go instead of Rust**: one statically linked, cgo-free binary per platform, built for macOS and Linux. Every existing CLI command, config key, parser, quota provider, Keeper rule, notification and data file is kept. `usage.db` and `tokenpulse.db` migrate in place with a timestamped `*.pre-0.7.<timestamp>.bak` backup (0600); stored costs above 0 never move without `reprice --apply`.
- **TUI**: the Usage tabs are rebuilt into one page with the new report; Quota, Keeper and Settings stay, and a running `serve` owns scanning and refreshing.
- **Web build**: the binary embeds a committed “frontend not built” placeholder; CI type-checks, tests and builds the Solid + TypeScript + Vite app before the Go binary, and a separate job runs `go test -race ./...`.
- **Money display**: amounts below $1,000 keep two decimals; $1,000 and above use three decimals with `K`, and $1,000,000 and above with `M`, on the phone, TUI and CLI, so growing totals no longer widen the layout. JSON and CSV keep exact numbers.

### Removed
- The Rust workspace, `Cargo.toml`/`Cargo.lock`/`.cargo`, the Rust-only `pricing.json` cache (neither read nor deleted) and the `cargo install` launch hints.

### Fixed
- **Remote stability and security**: concurrent WebSocket broadcasts no longer race or panic, the Keeper's state is locked across scheduled/manual runs, local Unix-socket events connect without a browser Origin, pairing is POST-only and limited per remote IP, Origin checks include scheme and port, `remote.json` is written atomically and refuses to replace a corrupt file, sessions expire and are capped, and `reset-token` closes live phone sockets. Web Push is asynchronous with a 15-second timeout and sends `{title, body}`; Tailscale with no IP stays on localhost instead of binding all interfaces.
- **Data and TUI correctness**: reversed model ranges use the normalized dates in every query, day agent sessions are distinct across models, an empty rebuild/refresh deletes stale rows, and Antigravity parses from local midnight and reloads its cache before language-server sync. The TUI clamps quota bars, writes whole sparkline runes, stops and replaces its event reader, runs the standalone Keeper scheduler without duplicate ticks, cycles all three provider toggles, and compares the selected header metric.
- The phone's About card stacks the install hint under its label, so it no longer squeezes the label at 320px, and hides the row when the app is already running as an installed PWA.
- Antigravity steps now prefer the payload's `displayName` over routing slugs such as `gemini-flash-worker-agy`, carry orchestrator/executor identity through session enum hints, and retain input-only generations instead of dropping them.
- A stored cost above 0 is preserved byte for byte on migration and later ingests, and an explicit reprice recomputes only models whose price periods changed.
- A data directory too long for a Unix socket no longer stops `serve`: the socket moves to `$XDG_RUNTIME_DIR` or the system temporary directory under a hash of the data directory, still mode 0600, and the TUI/CLI resolve the same path.
- Codex now reads compressed `.jsonl.zst`/`.zst` rollouts. On upgrade, every readable Codex session is reparsed once with fork-aware history and its rows replaced, so inherited fork history no longer inflates totals; sessions whose source file is gone keep their rows. Codex historical totals fall as a result.
- The phone day sheet shows cache hit on each model row instead of a day-wide rate across models. The phone uses one WebSocket reconnect timer, reports browser offline state immediately, labels the offline data as this session's last load, and honours `display.show_empty_providers` on the Quota page.
- CLI subcommands print their own `--help`; `remote status` shows a readable scan time; CSV output quotes fields containing commas or quotes; `init --default` reports the actual detected count.

## [0.6.16] - 2026-11-09

### Changed
- **Release: npm publishing uses Trusted Publishing**: the `publish-npm` job authenticates to npm with GitHub OIDC instead of the `NPM_TOKEN` secret, runs on Node 24, and publishes every package with provenance. Each package needs a Trusted Publisher entry for `release.yml` on npmjs.com (see `docs/RELEASING.md` §3d) (#101).

## [0.6.15] - 2026-11-07

### Changed
- **Keeper: weekly pings follow the window's state**: on every quota refresh the weekly Keeper pings each weekly window that has not started yet (0% used, reset still more than 6 days 20 hours away), instead of waiting to see a window drop from used to 0%. A target waits 5 hours after a successful weekly ping, and 1 hour after a failed one, before it can fire again. Claude and Codex follow only their overall weekly window, never a per-model sub-limit (#99).
- **TUI: `Esc` no longer quits**: it only closes overlays, so closing a popup during a refresh can no longer exit the dashboard. Quit with `q` or `Ctrl+C`.

### Fixed
- **Keeper: missed weekly resets**: a weekly reset that happens while TokenPulse is not running, including an early reset by the provider, is now pinged on the first refresh after it starts, and a failed weekly ping is retried. Before, both left the window idle until the next cycle (#99).
- **Settings: edits made outside the TUI are kept**: changing a setting in the Settings tab applies the change to `config.toml` as it is on disk, instead of writing back the copy loaded at startup over edits made in an editor meanwhile.

## [0.6.14] - 2026-11-05

### Added
- **Keeper: Antigravity per-group weekly pings**: new setting `keeper_antigravity_groups` (`gemini_flash` / `all`; Settings tab or `tokenpulse config set keeper_antigravity_groups=all`). With `all`, every Antigravity quota group the API reports (currently `Gemini`, `Claude`, `Gemini 4 Argon`) is pinged on its own weekly reset, and the manual ping covers every group as well. Each group uses its cheapest model at its lowest thinking level, picked from `agy models` (e.g. `claude-sonnet-5-5-low`, `gemini-4-argon-low`). The Keeper card shows the earliest pending group (#97).

### Fixed
- **Keeper: Antigravity weekly trigger**: a weekly reset in a non-Gemini quota group (such as `Claude`) no longer fires the Gemini Flash weekly ping. In the default `gemini_flash` mode only the Gemini group's own reset triggers it (#97).

### Removed
- **Legacy migrations for tokenpulse's own old data**: config files from before v4 are no longer migrated. The `quota_auto_refresh_secs` and `show_account` keys are ignored, so those settings fall back to their defaults, and Keeper commands that match old built-in defaults are no longer replaced automatically. The one-time `antigravity-v2` usage-row rewrite in the Antigravity cache is also removed.
- Dead code and redundant or over-defensive tests across the workspace.

## [0.6.13] - 2026-10-25

### Added
- **Dynamic Antigravity group categorization & multi-window overview layout**:
  - Differentiate core Gemini (`Gemini Models`) from non-core or temporary model categories (such as `Gemini 4 Argon` and future additions) dynamically without hardcoded keywords, preserving clean display names and group order (#95).
  - TUI Quota Overview partitions cards into standard (<= 4 windows) and tall (> 4 windows) sections with uniform column widths and dedicated height for up to 6 windows without usage-based re-sorting or truncation (#95).

## [0.6.12] - 2026-10-24

### Added
- **TUI models cache hit ratio**: Added `Hit %` column in the Models view table placed directly after `Cache W` (`CW`) and before `%` (share percentage). Computes `cache_read_tokens / total_tokens * 100%` to 2 decimal places (e.g. `99.99%`), styled with the cache color palette (`Color::Rgb(251, 146, 60)`) (#93).

## [0.6.11] - 2026-10-24

### Added
- **CLI raw model usage inspection**: Added `--raw` flag and `tokenpulse usage --raw` command with optional `--date <YYYY-MM-DD>` and `--json` output. Displays un-normalized model usage (including tier suffixes and model routing variants) without altering canonical model grouping in the TUI or daily aggregations (#91).

## [0.6.10] - 2026-10-23

### Fixed
- **TUI agent column width**: Cap Agent column width in Overview and Models tables to the actual maximum content length to eliminate runaway blank padding on wide displays, and prioritize compressing the Agent column down towards single-agent width under space constraints before compressing the Model column (#89).

## [0.6.9] - 2026-10-22

### Fixed
- **npm release platform package availability race condition**: `publish-packages.mjs`
  now polls the npm registry until all platform prebuilt binary packages are verified
  ready (status 200 / matching version) before publishing the launcher package. This
  prevents npm's asynchronous processing queue from returning 404 for platform packages
  during user installations.
- **Launcher optional dependency resolution and version mismatch guidance**:
  `tokenpulse.js` now detects version divergence between launcher and platform binary
  packages and provides explicit cache-clearing instructions, and clarifies when a
  supported platform is missing its binary due to optional dependency resolution failure.

## [0.6.8] - 2026-10-22

### Changed
- **TUI terminal background passthrough**: `Theme.bg` now uses `Color::Reset` instead
  of hardcoded solid RGB values, allowing the host terminal's native background color,
  transparency, and blur to pass through cleanly while preserving custom foreground
  colors, borders, badges, and selected row highlights (#86).

## [0.6.7] - 2026-10-22

### Added
- **Antigravity CLI usage probe fallback**: when the Desktop Language Server is closed,
  tokenpulse probes `agy -p /usage --output-format json` if `agy` (>= 1.4) is installed, accurately
  retrieving both Gemini Models and Claude/GPT quota windows without invoking model turns (#84).
- **TUI Ctrl+C quit support**: the dashboard now exits cleanly on `Ctrl+C` in addition
  to `q` and `Esc` across all views, modals, and refresh states.

### Changed
- **Activity Selected Day layout alignment and polish**: formatted Selected Day metrics into a
  dual-column grid with right-aligned numeric values (accommodating up to $9999.99 and 999.99 M),
  renamed `I` / `O` labels to `In` / `Out`, formatted message and session counts as comma-separated
  integers without decimals, and removed the unused `Reason` token metric.

### Fixed
- **Antigravity Cloud Code API fallback accuracy**: passing companion project ID
  (`cloudaicompanionProject` resolved from `loadCodeAssist`) in `retrieveUserQuotaSummary`
  request body prevents Google from omitting the Gemini quota group, falling back to an empty
  project payload if resolution fails to avoid 403 errors. Uses standard client `User-Agent`
  and enriches account email from cached OAuth identity token (#84).

## [0.6.6] - 2026-10-16

### Changed
- **Activity Range Overview periods**: `Week` now sums the Monday-start natural week
  (matching the heatmap grid and weekly rollups) instead of a rolling 7 days, and new
  `Last 7 days` and `Last 30 days` rows show the rolling windows. On short terminals
  the card drops its spacer and the rolling rows first so Total/Average/Max stay
  visible (#82).

### Fixed
- **Range Overview alignment**: Tokens/Cost values now line up under their headers,
  and seven-figure costs no longer wrap in the wide layout (#82).

## [0.6.5] - 2026-10-16

### Added
- **Linux system theme auto-following**: with `theme = auto`, the TUI now tracks the
  desktop light/dark preference on Linux at each refresh, read from the XDG Desktop
  Portal `color-scheme` setting via `busctl` (1s timeout) with a `gsettings`
  fallback. An explicit `TOKENPULSE_THEME` or `TERM_BACKGROUND` still wins (#80).
- **Keeper weekly ping on observed quota reset**: when a quota reload shows an
  agent's weekly (or longer) window back at 0% used, Keeper pings right away to
  anchor the new cycle instead of waiting for the scheduled check. The scheduled
  check still fires 1 minute after `resets_at` as a fallback, and both paths share
  a 12-hour guard so one cycle is pinged once (#80).

### Changed
- **Monday-first Activity Heatmap and weekly rollups**: the heatmap grid and weekly
  aggregation now start weeks on Monday, weekday labels read `Mon`..`Sun`, and the
  grid gets a 5-column left margin (#80).
- **Weekly cycle detection is stricter**: a quota window counts as a weekly cycle
  only when it reports a period of 6+ days or is explicitly labelled weekly/7d/
  monthly, so an unlabelled Codex window without a reported duration no longer
  drives the weekly Keeper (#80).

### Fixed
- **Fully reset quota windows**: windows at 0% used no longer show a reset countdown
  or pace warning (#80).
- **Antigravity plan name**: the plan now comes from the language server's
  `userTier` (e.g. `Google AI Pro`), falling back to `planStatus` (#80).
- **Antigravity language server discovery**: probes try both `http` and `https`
  and stop wasting a timeout on each plain-HTTP port, cutting discovery from
  seconds to a fraction of a second. The embedded `agy` CLI language server is
  used when its CSRF token is available (tokenpulse running inside an `agy`
  session); otherwise quota falls back to the Cloud Code API as before (#80).
- **Removed a misleading `--no-tui` warning**: "No running Antigravity language
  servers detected. New sessions will not be synced." was printed even though
  Antigravity sessions sync from local conversation databases (#80).

## [0.6.4] - 2026-10-15

### Fixed
- **Daily WoW comparison header formatting**: added space to the 7-day WoW comparison column
  header on the Daily Breakdown page (`Token vs 7d` / `Cost vs 7d`) to prevent cramped text (#76).
- **Daily comparison metric linked to sort field**: sorting by Tokens (`t`) or Date (`d`)
  now aligns the Daily comparison column to tokens (`Token vs 7d`), sorting by Cost (`c`)
  aligns it to cost (`Cost vs 7d`), and the initial dashboard state defaults to `Token vs 7d`
  to match the initial Tokens sort order (#76).

## [0.6.3] - 2026-10-13

### Added
- **Keeper dynamic cheapest model resolution**: Keeper heartbeat commands no
  longer rely on static model configurations. They now dynamically resolve the
  newest active cheapest model from local catalogs, once at TUI startup and
  then once a day (agents that failed are retried on each refresh):
  - Claude Code: dynamically resolves the newest active `Haiku` model from
    `~/.claude/cache/model-catalog/*.json` (e.g. `claude-haiku-5-5`).
  - OpenAI Codex: dynamically resolves the newest active `luna` model from
    `~/.codex/models_cache.json` (e.g. `gpt-6-luna`), excluding hidden and
    older versions.
  - Google Antigravity: dynamically resolves the newest active `flash` model
    with `-low` tier from `~/.local/share/tokenpulse/antigravity-cache/model-aliases.json`
    (e.g. `gemini-3.8-flash-low`, the dotted id `agy models` lists).
  - Zero tolerance: if dynamic resolution fails to locate an active model,
    the ping records a clear failure rather than silently falling back to a stale default.

### Changed
- **Default table sort switched to Tokens**: the global initial dashboard
  sort order across views has been changed from `SortField::Cost` to
  `SortField::Tokens` (descending). All runtime `t` (Tokens), `c` (Cost), and
  `d` (Date) keybindings remain unchanged.
- **Removed static `model` field from `AgentKeeperConfig`**: eliminated the
  stale model configuration string from `config.toml`, setup defaults, and
  legacy migration routines. The config moves to version 5, and the one-time
  rewrite on load drops existing `model = ...` lines from `[keeper.agents.*]`.
- **Overview chart continuous timeline**: zero-token days are now preserved as
  empty slots on the overview chart timeline rather than being omitted, preventing
  misleading adjacencies between non-consecutive dates.
- **Activity detail scroll with `[` and `]`**: replaced `PageUp`/`PageDown` with
  `[` and `]` for scrolling selected-day details on the Activity (Heatmap) page,
  providing single-key scrolling on compact keyboards without dedicated page
  navigation keys.

## [0.6.2] - 2026-10-09

### Fixed
- **Models page text search removed to prevent keyboard lock**: pressing `/` on
  the Models page previously set an input intercept flag that swallowed arrow
  keys and Tab. Switching tabs with the mouse left the state active, freezing
  keyboard navigation across other pages. The text filter has been removed in
  favor of source filtering (`s`), sorting (`c`/`t`/`d`), and direct row navigation.
- **Pruned dead code and over-defensive unit tests**: removed unused `HeatmapMetric::label`,
  simplified provider detection branches, pruned duplicate provider test assertions, and consolidated
  tab documentation across `docs/modules/tui.md` and `docs/modules/usage.md`.

## [0.6.1] - 2026-10-08

### Fixed
- **Antigravity models resolve from their enum**: a generation reports a
  stable enum (`MODEL_PLACEHOLDER_M319`) and the backend's served name, which
  is sometimes a codename (`gemini-3.8-flash-n`). The enum now wins whenever an
  alias names it, so codenames no longer show up as separate, unpriced models.
- **Placeholder models get corrected**: each cached row keeps its raw enum and
  served name and is re-resolved on every refresh, so an alias learned later
  fixes history in the cache and the ledger. Previously a hyphen/underscore
  mismatch left `model-placeholder-*` rows stuck.
- **Gemini 3 Pro Preview is priced again**: lookup candidates now use the same
  key normalization as the catalog, Gemini also tries `gemini/`, ids are retried
  with `-preview`, and `vertex_ai/` is the last resort.
- **Codex sub-agent sessions no longer re-count their parent**: a forked or
  sub-agent rollout opens with the parent's token history, which was counted
  again — mostly as `unknown`. Token counts before the session's first turn are
  now skipped (`codex-v4` re-ingests Codex once).
- **Models listed only under provider prefixes are priced**: when nothing else
  matches, the same model under any provider is used, preferring LiteLLM and
  the majority price (e.g. `muse-spark-1.3-contributor-free`).
- **`--rebuild-all` and `--refresh-days` no longer lose data on a failed
  parse**: they deleted a source's rows before parsing it; rows are now
  replaced in one transaction once the parse succeeds.
- **Session counts are no longer inflated**: provider and daily summaries
  summed per-model rollups, so a session spanning days or models counted
  several times; sessions are now counted distinctly.
- **Non-ASCII model ids no longer crash parsing**: date-suffix stripping
  sliced strings at byte offsets.

### Changed
- **`-preview` no longer splits a model**: grouping and display drop it for
  every source; pricing still tells `X` and `X-preview` apart. Stored grouping
  ids are re-derived on startup when the rules change.
- **Antigravity ids come from labels**: `Gemini 3.1 Pro (High)` →
  `gemini-3-1-pro-high`, with spelling normalization only. The per-model
  version, `-preview` and codename rules are gone (`antigravity-v6` re-ingests
  Antigravity once).
- **Incremental refreshes start from the previous refresh**: each source scans
  from a day before its last refresh instead of 7 days before its newest
  message, falling back to 2 days when no refresh has been recorded.

## [0.6.0] - 2026-10-03

### Added
- **OpenCode 2.x usage is tracked**: OpenCode 2.x moved its messages to a new
  `session_message` table inside the same `opencode.db`, and the parser only
  read the 1.x `message` table, so a machine on OpenCode 2.x recorded no
  OpenCode usage at all. Both layouts are now read from each database: 2.x
  assistant rows and token-bearing compactions first, then 1.x assistant rows
  whose id 2.x does not have. That fallback is per message, not per session,
  because the v1 → v2 migration keeps ids but drops some assistant messages
  (the one that produced a compaction summary, subtask parents) whose usage
  then exists only in 1.x. Rows a fork copied from its parent (new ids, same
  `seq` and tokens) are skipped so forked history is not billed twice.
  Every OpenCode database is scanned — `opencode.db` plus `opencode-<channel>.db`
  siblings, or `OPENCODE_DB` when set, under `$XDG_DATA_HOME` when set — each
  message id counted once across them, and all are opened read-only. Each
  database is read from a single snapshot, so a message OpenCode migrates
  mid-scan is not lost between the two reads, and a database that cannot be
  read fails the OpenCode scan instead of yielding a partial result that a
  rebuild would replace the ledger with. Ledger keys stay the message id, so
  migrated sessions keep their rows. The parser version moves to
  `opencode-v3`, which re-ingests OpenCode usage once.
- **`display.account_display = none | plan | full`** replaces the
  all-or-nothing `show_account`: `none` hides the account row, `plan` shows
  only the plan, `full` (the default) shows plan and email. It applies to the
  TUI quota cards and the plain-text quota output; `--json` keeps the raw
  fields. Settings cycles it, and `tokenpulse config set account_display=...`
  validates it. The config moves to version 4: `show_account = true` migrates
  to `full`, `false` to `none`.

### Changed
- **Quota cards use one tag style for every provider**: window labels came
  from each provider in mixed styles (`Session (5h)`, `Sonnet (7d)`,
  `Gemini (5h)`, `Window (3d)`) and their column ate bar width. The bar now
  spans the full card width on its own line, and the detail line starts with a
  tag derived from the window's period and model family — `5H:`, `WEEKLY:`,
  `WEEKLY · SONNET:`, `5H · GEMINI:` — padded per card so the figures line up.
  Compact cards keep the tag in front of the bar. Provider labels and the
  plain-text / JSON outputs are unchanged.
- **Claude Code shows its real plan and account**: the plan was hardcoded to
  `Pro` and the account was never set. The plan now comes from the OAuth
  credential's `subscriptionType`, and the email from `oauthAccount` in
  `~/.claude.json`, read only when `account_display = full`. Plan names are
  capitalized for display (`max` → `Max`).
- **Antigravity's Cloud Code fallback no longer claims a `Pro` plan**: that
  response carries no plan or account, so both are now left empty.

### Fixed
- **A timed-out Keeper ping now stops everything it started**: the ping runs
  through `sh -c`, and the timeout killed only that shell, so any process the
  agent CLI had started kept running — and spending quota — after the ping
  was reported as timed out. The ping now runs in its own process group,
  which on timeout gets SIGTERM, five seconds to exit, then SIGKILL. The
  timeout itself goes from 45 s to 120 s so a slow agent start is not cut
  short.
- **Changing a setting no longer wipes a config file that has an error**:
  `config enable` / `disable` / `set`, the Settings tab and the Keeper toggles
  loaded the config with a fallback to defaults and then saved, so one bad
  value (`theme = "purple"`) silently replaced the whole file — custom Keeper
  prompts were lost and `refresh_quota = false` came back as `true`. Load
  errors now stop those commands, and saving refuses to replace a file that
  does not parse; the error names the file and the problem, and the file is
  left as it was.

### Removed
- **GitHub Copilot quota**: quota covers Claude Code, Codex and Antigravity.
  The Copilot quota fetcher and its credential lookup are gone, along with its
  default config entry and Settings row. An existing `[providers.copilot]`
  entry still loads and is ignored, and `config enable copilot` is rejected.
  Copilot CLI and Gemini CLI usage parsing are unchanged.

## [0.5.7] - 2026-09-03

### Fixed
- **Antigravity conversations no longer invalidate their own cache on every
  refresh**: the change detector took the newest mtime across `.db`, `.db-wal`
  and `.db-shm`, but `-shm` is SQLite's WAL shared-memory index and *readers*
  write it — opening a conversation read-only moves its mtime. Parsing a
  conversation therefore guaranteed it looked changed on the next refresh, a
  closed loop. Measured against the real cache (564 cached sessions), 263
  sessions re-synced every cycle and all 263 were stale solely because of
  `-shm`: for every one of them the stored timestamp was already at or past
  `max(.db, .db-wal)`. The same poisoned timestamp fed the language-server skip
  check, so those sessions were re-fetched over RPC as well. On a steady-state
  refresh this dominated the 77 s total, with the Antigravity parse phase alone
  taking 43.7 s. `-shm` is now excluded; `-wal` still catches writes that land
  only in the write-ahead log, which is what it was added for.

### Changed
- **Settings now configures quota providers only**: the provider rows were a
  hardcoded list that was neither a quota list nor a usage list — it offered
  `gemini`, which has had no quota fetcher since the fetcher was removed, and
  omitted `opencode` and `pi`. Worse, one keypress mutated two different
  things: the persisted quota config *and* the session-only usage source
  filter, so toggling a row silently hid usage rows too. The rows are now
  generated from the quota registry (claude, codex, copilot, antigravity), the
  toggle writes only the quota config, and the block is labelled as such. The
  usage view's own source filter (`s`) is unaffected, and nothing here
  decides what usage is parsed.
- **The Settings list now scrolls to the selected row**: the tab rendered its
  lines into a body of `Min(10)` rows between 10 rows of dashboard chrome and
  never scrolled, so on an 80x30 terminal the bottom rows fell outside the
  visible area while the keyboard could still select and toggle them. The list
  now scrolls to keep the cursor on screen, which also stops the next added
  setting from silently pushing a row off the edge.
- **Toggling a quota provider that was missing from `config.toml` now works on
  the first press**: the row rendered `[ ]` (quota resolution only sees keys
  that are present), but the toggle seeded the entry from the default
  `enabled: true` and then negated it, writing `false` — the same state the row
  already showed. Rendering and toggling now read the same helper.
- **A disabled quota provider no longer shows a stale card at startup**: the TUI
  seeded its cached snapshots from the whole provider registry instead of the
  enabled set, so a provider the user had switched off reappeared from cache
  until the first refresh quietly dropped it. It now matches the non-TUI path
  and every later refresh.
- **`config enable` / `config disable` now reject ids with no quota fetcher**:
  they used to write the key and print success for anything, including a typo
  or `gemini`, while quota resolution ignored it — configured-looking and inert
  forever. They now fail with the list of configurable quota providers.
- **A stale provider key in `config.toml` no longer costs a lookup**: quota
  provider resolution is intersected with the registry, so a leftover
  `[providers.gemini]` from an older install no longer opens the quota cache
  every refresh. Existing config files are left untouched — the key is ignored,
  not removed. `gemini` is also gone from the default config. Gemini CLI
  **usage** parsing and its historical data are unchanged; usage never read
  this map.

## [0.5.6] - 2026-09-02

### Fixed
- **Antigravity usage is no longer re-dated onto the day it was synced**: two
  passes write the same rows, and the language-server pass ran second. Its
  timestamp chain ended in "now", so every generation the server reported
  without a `createdAt` was stamped with the instant the sync ran — overwriting
  the exact time the local pass had already recovered from the conversation
  database. One refresh moved eight days of history onto a single afternoon
  (4,919 rows and 530M tokens on one millisecond, across 60 sessions), inflating
  that day's reported usage roughly fourfold while the days it drained read
  zero. The language-server pass now joins the same conversation database by
  `responseId` and carries the generation's real time; the session's start time
  ranks below that join, and a generation nothing can date is dropped rather
  than filed under today.
- **The local pass no longer dates a generation by its file's mtime**: a
  conversation file's last-write time is not the time of any generation inside
  it, and it fell back to "now" when the file had no mtime at all. A generation
  whose time cannot be joined from `steps` is now skipped and counted in the
  sync log.
- **A parser-version bump now clears what it replaces**: usage rows a session
  left behind at an older parser version are removed once it is re-parsed, so a
  mis-dated row cannot survive the bump meant to correct it. Bumped the parser
  version to `antigravity-v5`, which is what re-derives the already mis-dated
  rows from the local conversation databases on the next sync.

## [0.5.5] - 2026-09-02

### Added
- **Antigravity IDE Session Sync & Discovery**: Added multi-root discovery across `~/.gemini/antigravity`, `~/.gemini/antigravity-ide`, and `~/.gemini/antigravity-cli`, along with IDE Language Server process candidate detection (`antigravity-ide`).

### Changed
- **Antigravity Session Deduplication & Incremental Sync**:
  - Unified sessions existing across Desktop and IDE into a canonical Desktop work item with prioritized candidate connection routing (`[Desktop, IDE]`), avoiding redundant queries and duplicate counting.
  - Logical message deduplication by `(session_id, message_key)` ensures multi-client artifact overlaps emit single unified messages without token inflation.
  - Preserved cached session metadata and usage when Language Server connections are inactive.
  - Bumped parser version to `antigravity-v4` for clean migration in the usage ledger.

### Fixed
- **Antigravity usage ledger no longer accumulates duplicate rows**: the ledger's
  primary key includes the runtime client, so an incremental refresh that saw a
  message through a different Antigravity runtime than the previous refresh
  stored it a second time. Reported totals were unaffected — the daily rollup
  already collapsed those rows — but the ledger grew a stale row per message and
  relied on that safety net. Ingest now enforces one row per logical message for
  Antigravity and prunes rows left behind by earlier refreshes.
- **Desktop/IDE overlap now collapses regardless of which app is running**:
  conversation-root discovery was gated on having a live Language Server for that
  root, so the 3-root inventory (and therefore the Desktop+IDE merge) silently
  degraded to whichever apps happened to be open. All three roots are now always
  scanned, and the merge runs after every connection has been listed instead of
  depending on process enumeration order.
- **Kept the widest observation when runtimes disagree**: Desktop and IDE can
  report different token counts for the same response, and the runtime holding a
  stale copy always reports fewer. Deduplication now prefers the larger totals
  and uses runtime priority only to break exact ties, matching what the
  aggregation layer already reported.
- **Stale cache rows from a changed canonical runtime**: re-syncing a session
  only cleared usage rows for its current canonical client, leaving the previous
  client's rows in the Antigravity cache. Every runtime the work item covers is
  now cleared before rewriting.
- **Change detection no longer under-syncs**: the incremental "unchanged" check
  compared against local file mtime only while storing the merged local/RPC
  timestamp, so a session could be skipped indefinitely once an RPC listing
  reported a newer timestamp.
- Electron renderer/GPU/utility children of the Antigravity app are no longer
  probed as Language Server candidates, cutting an `lsof` and heartbeat request
  per helper process on every refresh.
- **A refresh can no longer erase usage it cannot re-read.** Re-parsing a session
  cleared all of its ledger rows and re-inserted whatever the current transcript
  still held. Agents delete their own transcripts on a retention timer, so a
  session can legitimately survive on disk with only part of its history left —
  and at that point the ledger is the only record of the rest. Refreshes now only
  re-derive rows written by an older parser version; recorded usage is a fact
  that a later refresh may correct but may not silently drop.
- **Restored and migrated session files are discovered again.** Incremental
  refresh selected files by modification time, but restoring a backup or moving
  to another machine rewrites files with their *original* mtime — so transcripts
  could land on disk already older than the window and never be read. Discovery
  now uses the later of modification and inode-change time, and the window widened
  from 1 to 7 days. On the machine this was found on, a system migration had
  silently dropped 152 messages (23.9M tokens); they are recovered on the next
  refresh.

### Changed
- **Release asset names** now use readable platform and architecture labels
  (`darwin-x64`, `darwin-arm64`, `linux-x64-gnu`, and `linux-arm64-gnu`)
  instead of exposing Rust target triples such as `x86_64-unknown-linux-gnu`.

## [0.5.4] - 2026-08-23

### Fixed
- **Antigravity token usage is recorded at all**: the usage ledger held zero
  `antigravity` rows. Tokens were only ever fetched over a language-server RPC
  that never connects on Linux, while the token counts sitting in every local
  conversation database went unread. They are now parsed directly, so usage
  arrives whether or not Antigravity is running. On the development machine the
  first run recovered ~21,000 generations going back to 2026-05-20. This happens
  automatically on upgrade — no `--rebuild-all`, no flag.
- **Antigravity costs no longer double-count reasoning tokens**: Antigravity
  reports total output with the thinking tokens already inside it, and TokenPulse
  then billed reasoning again on top. Anyone whose Antigravity data came from a
  running language server (in practice, macOS) has been overcharged for every
  thinking model. Existing rows are corrected in place on first launch, so
  reported Antigravity cost will drop.
- **Antigravity Desktop and CLI are told apart**: conversations under
  `~/.gemini/antigravity/` were skipped entirely, and the ones that were read got
  labelled as CLI regardless of origin. Both runtimes are now scanned and
  labelled correctly, which is also what stops a session that exists in both
  places from being counted twice.
- **Antigravity session titles and workspace paths survive a resync**: a local
  rescan overwrote the details only a running language server can supply,
  and nothing could restore them afterwards.
- **A corrupt Antigravity conversation file can no longer abort the sync**: a
  malformed record is skipped, as was always intended, instead of overflowing on
  an oversized value.

## [0.5.3] - 2026-08-15

### Changed
- **Half-Screen TUI Layout Optimization**:
  - **Activity Heatmap View**: Kept cells fixed at 2-char width (`██`) and made columns responsive (`display_cols = (grid_width / 2).min(total_weeks)`) showing recent weeks ending at today. Aligned month labels, grid border, and footer date range strictly within rendered bounds.
  - **Quota View**: Balanced vertical spacing within provider snapshot cards with breathing room between account details, rate limit windows, and stats. Optimized card row height distribution to prevent empty bottom voids.
  - **Keeper View**: Wrapped agent cards into a responsive multi-row grid on width-constrained displays (~90-110 cols) with adaptive height allocation and mouse click selection support.

## [0.5.2] - 2026-08-15

### Added
- **Quota Recovery Notification System**: Alerts you when an exhausted quota window recovers (`used_percent < 100%`).
  - **4 Notification Levels**, every one of which plays the alert sound — they differ only in how far the visual notification travels:
    - `off`: nothing at all.
    - `in_app`: sound + ambient emerald background pulse, perimeter glow, and a bottom-right toast card with a countdown bar.
    - `terminal`: adds a terminal bell and an OSC 9 desktop notification.
    - `system`: adds a macOS Notification Center banner.
  - **Audible by default**: sound plays through `afplay`, not the terminal bell — most terminals ship with the audible bell turned off (Ghostty defaults to `bell-features = no-audio`), which makes a `\x07`-based chime silent on a stock setup. The built-in chime is normalised to roughly 11 dB above macOS `Ping.aiff`.
  - **Configurable sound**: `notification_sound` accepts `chime` (built in), `none`, or any name under `/System/Library/Sounds`. The TUI Settings row plays each sound as you cycle it.
  - **`tokenpulse config test-notification`**: fires a sample alert through the real code path, so the feature can be verified without waiting for a quota window to actually reset.
  - **Edge-Triggered State Tracking**: Tracks exhausted rate windows across Claude, Codex, Gemini, Antigravity, and Copilot. Windows that recover in the same refresh are announced together, so a batch reset produces one sound and one banner rather than a burst.
  - **TUI Settings & CLI Support**: Cycle `notification_level` and `notification_sound` in the TUI Settings tab, or configure via `tokenpulse config set notification_level=<level>`.

## [0.5.1] - 2026-08-15


### Added
- **Keeper Dashboard Tab**: Added interactive session keeper & scheduled heartbeat dashboard for managing automated wakeup and synchronization across Claude Code, Codex, and Google Antigravity.
  - **5h Daily Wakeup**: Automated morning wakeup timer (default 10:30) to initiate session cooldown timers early.
  - **Weekly Auto-Sync**: Automated quota synchronization timed precisely 1 minute after weekly reset to maximize resource rollover.
  - **Live Execution Stream**: Multi-line live heartbeat logs showing executed CLI commands, models, prompts, responses, duration, and status with smooth mouse wheel scrolling.
  - **Single-Key Toggles & Manual Test**: `[1/d]` to toggle 5h keeper, `[2/w]` to toggle weekly sync, and `[p]` for instant test ping with in-flight concurrency locking.
  - **Opt-In by Design**: The engine is disabled by default and is turned on from the Settings tab, since running it spends real quota on every scheduled ping.
  - **Automated Configuration Migration**: Transparently detects and upgrades the exact keeper commands shipped by earlier builds to optimal headless, non-interactive flags (`--no-session-persistence`, `--skip-git-repo-check`, `--ephemeral`, `haiku`, `gpt-5.6-luna`), leaving hand-written commands untouched.
  - **Persistent Trigger History**: Last-fired timestamps are stored in `keeper_state.json` next to the config, so restarting the TUI no longer re-fires a scheduled ping, and a missed daily wakeup is only caught up within two hours of its configured time.
  - **Robust Provider & Reset Extraction**: Accurately extracts weekly reset timestamps from all provider formats including Antigravity's `Gemini (7d)` and `Claude (7d)` rate windows.

- **Observation History Database**: `tokenpulse.db` gained append-only history alongside the existing quota cache, which only ever kept one overwritten row per provider.
  - `quota_observations`: one row per rate window per poll (provider, timestamps, plan, account, window label, model family, full-precision used percent, reset time, period), giving an evenly spaced time series for later analysis.
  - **Model family dimension**: `RateWindow` now carries the model family a window meters, so Antigravity's separate Gemini and Claude quotas — and Claude's per-family Opus/Sonnet/Fable weekly windows — can be grouped without parsing display labels. Providers with a single pooled quota (Codex) and per-request-type quotas (Copilot) leave it empty.
  - `quota_credit_observations`: credit balances for providers that report them.
  - `quota_fetch_failures`: failed polls with the provider attributed, so recurring auth or network problems stay visible after the status bar clears.
  - `keeper_executions`: every ping with its trigger, model, prompt, command, duration, exit code and output. The Keeper panel now seeds itself from the database on launch and shows the newest 50, while the database keeps everything.
  - The database is now WAL-mode with a `user_version` migration path, matching `usage.db`.
- **npm Distribution**: `npm install -g @fangwangme/tokenpulse` installs a prebuilt binary with no Rust toolchain required. A launcher package resolves one of four per-platform binary packages through `optionalDependencies` (macOS x64/arm64, Linux x64/arm64). The release workflow builds, assembles, and publishes them from the `v*` tag; re-running a failed publish skips whatever already reached the registry. The unscoped name `tokenpulse` belongs to an unrelated npm package, hence the scope.
- **Release notes from the CHANGELOG**: the GitHub Release body is now the curated `CHANGELOG.md` section for that version rather than an auto-generated list of PR titles, falling back to generated notes when a version has no section.
- **Linux release binaries**: the release build matrix gained `x86_64-unknown-linux-gnu` and `aarch64-unknown-linux-gnu`, built on `ubuntu-22.04` so they need only glibc 2.35.
- **File Logging**: tracing output goes to a daily rolling file in `~/.local/share/tokenpulse/log/`. Previously logging was only initialised when `RUST_LOG` was set and wrote to stdout, which is unusable under the TUI — a misbehaving background task left no evidence at all. Level is overridable via `TOKENPULSE_LOG` or `RUST_LOG`.

### Fixed
- The release workflow now builds both macOS targets on `macos-14`, cross-compiling the x86_64 one. It previously asked for the Intel `macos-13` runner, which GitHub no longer allocates: the job stayed queued for the 24-hour limit and was then cancelled, blocking the jobs that publish. No release had ever completed as a result.
- The README's `cargo install tokenpulse` never worked — the crate is not published on crates.io. Install instructions now cover npm and `cargo install --git`.
- `tokenpulse config show` now prints the Keeper section, and `config set keeper_engine=true|false` toggles the master switch, so the CLI matches what the Settings tab already exposed.
- The Keeper's next-trigger time no longer shows `--:--` on daylight-saving transition days. Resolving a wall-clock time returned nothing both when an hour is skipped and when it repeats.
- The log directory is resolved with `dirs::home_dir()` rather than `$HOME`, which is routinely unset on Windows and in slim containers and would have put the log under the working directory.
- Keeper pings no longer panic when an agent replies with non-ASCII text. The output snippet was truncated on a byte offset, which splits multi-byte characters; a panicking ping task never reported back, leaving that agent stuck on "Ping running..." and blocked from every later ping.
- Keeper output is sanitized before display: carriage returns, tabs, ANSI escapes and other control characters from agent CLIs are stripped instead of being written straight into the terminal, and multi-line replies are collapsed onto one line.
- Prompts and models are shell-escaped when substituted into a keeper command template, so a value containing a quote can no longer break out of the template and run as a command.
- A keeper ping that hits its 45s timeout now kills the CLI it started instead of leaving it running detached.

## [0.5.0] - 2026-08-15

Tagged but never published: the release workflow could not complete, so no
GitHub Release or npm package exists for this version. Everything intended for
it ships in 0.5.1.

## [0.4.11] - 2026-07-27

### Fixed
- Antigravity sub-agent usage reported as `gemini-3.6-flash-tiered` is now recorded under the base `gemini-3-6-flash` model instead of a separate tiered model, so it is no longer split from the base model or left at zero cost. A trailing `-tiered` routing suffix is stripped by Antigravity cache normalization, the shared model canonicalizer, and pricing lookup, while `tiered` elsewhere in a model id is preserved.
- The `refresh_quota` setting is now honored by the plain-text and `--json` outputs, which previously fetched every enabled provider's quota on each run regardless of the setting. When it is off they contact no quota API and show only unexpired cached snapshots, matching the TUI.

## [0.4.10] - 2026-07-13

### Fixed
- Claude quota authentication now prefers the current-user macOS Keychain credential, falls back only on explicit credential failures, losslessly persists OAuth rotations to their original source without narrowing scopes, and restarts once when a newer concurrent Claude Code login appears during a quota request.
- Codex quota windows are now labeled from each returned window's duration, so a weekly-only primary window is shown as `Weekly (7d)` without synthesizing a five-hour window.

## [0.4.9] - 2026-07-08

### Changed
- **TUI Layout & Alignments**:
  - Right-aligned numerical columns (Tokens, Cost, Input, Output, Cache, Msgs) in the Daily Breakdown view.
  - Added explicit spacers between columns in the Daily Breakdown view and doubled the spacer width between the Messages and 7-day Trend columns.
  - Increased `cost_width` from 8 to 10 in the Models and Overview views, ensuring large cost figures do not overflow and shift columns.
  - Restructured the Agent / Model Cost detail sidebar to use compact, fixed-width name padding (width 24), bringing the Cost column closer to the names and keeping cost values vertically aligned.
  - Aligned inline stats (T/I/O/CR/CW) in the Agent / Model Cost breakdown vertically by right-aligning values to a fixed width of 8.
- **TUI Value Formatting**:
  - Unified token metrics formatting to consistently display exactly two decimal places and a space before suffixes (e.g., `1.87 B`, `79.89 M`, `961.50 K`).
  - Ensured base values below 1,000 and zero format as floats with two decimal places and spacer padding (e.g., `719.00  `, `0.00  `), guaranteeing decimal point alignment when right-aligned.
  - Formatted costs over $1,000.00 to show commas and two decimal places (e.g., `"$1,499.42"`, `"$1,250.00"`).

## [0.4.8] - 2026-07-08

### Fixed
- Antigravity model alias normalization: fixed database normalization logic that stripped performance tiers (`-medium`, `-high`, `-low`, `-thinking`) from model IDs in the local database cache, preventing historical records (such as `gemini-3.5-flash-medium`) from being incorrectly consolidated.
- Quota progress bar: fixed visual layout rendering in `widgets/gauge.rs` that introduced visual gaps/holes in the progress bar when the expected progress marker was positioned inside the filled area of the bar under both `Used` and `Remaining` display modes.

## [0.4.7] - 2026-07-07

### Added
- Claude Code auto-refresh: support automatic OAuth access token refresh when expired or on 401 Unauthorized API responses, with persistence back to credentials file and macOS Keychain.
- Antigravity offline support: support falling back to Google Cloud Code API when Language Servers are closed or unresponsive, leveraging Google OAuth token refresh with client credentials and macOS Keychain storage.

## [0.4.6] - 2026-07-06

### Fixed
- Fixed Antigravity model mapping when using Gemini 3.5 Flash (Medium): when the Language Server returns `gemini-default` as the `responseModel` routing alias, the parser now falls back to `model` (e.g. `MODEL_PLACEHOLDER_M20`) and extracts the custom `modelDisplayName` to normalize it into `gemini-3.5-flash-medium`, preserving the model attributes correctly.

## [0.4.5] - 2026-07-04

### Added
- Auto theme now follows the OS appearance at runtime: when the theme preference is `auto`, each refresh (auto-refresh or manual `r`) re-detects the system light/dark setting on macOS and swaps the active theme if it changed, without a dedicated polling loop. The runtime probe intentionally skips the OSC11 terminal query to avoid colliding with the TUI's stdin reader; startup detection is unchanged.

## [0.4.4] - 2026-07-04

### Added
- Claude Code quota now surfaces a dedicated `Fable (7d)` rate-limit window when the provider reports per-model weekly limits scoped to the Fable model family, alongside the existing Session, Weekly, Sonnet, and Opus windows.
- Codex quota now fetches available manual rate-limit reset credits and shows each credit's local expiry in CLI and TUI quota output.
- Settings now shows the TokenPulse package version as read-only information.

### Changed
- CLI reset-credit output uses a `Banked reset` / `Expiration time` table with local timestamps.
- CLI and TUI reset-credit rows show the earliest expiring credits first and use compact per-credit expiry lines to avoid redundant summary text.
- Refreshed dashboard screenshots to match the current TUI.

## [0.4.3] - 2026-06-21

### Added
- `refresh_quota` configuration setting (default `true`) to enable / disable quota balance refreshes. When `false`, the TUI skips quota fetches on startup, auto-refresh, and manual `r`; the shared auto-refresh timer resets once the usage refresh finishes. Exposed via `config show`, `config set refresh_quota=true|false`, and the TUI Settings page.

## [0.4.2] - 2026-06-16

### Changed
- Models page: right-align trailing metrics columns (Tokens, Cost, Input, Output, Cache R/W, %, Msgs) for better readability, and insert explicit 1-character spacers between columns to prevent text overlap.
- Models page: dynamically allocate remaining width between Model and Agent columns. When available space is tight (<32 chars), guarantee a minimum width of 22 to fully display names like `Gemini 3.1 Pro Preview`. When space is ample, divide the space in a 2:3 ratio, letting the Agent column grow up to 40 characters so long agent lists are not truncated.

### Fixed
- Overview chart: replace discrete integer bar width steps with average floating point width stretching. The bars are dynamically stretched to cover the entire chart area width, eliminating the blank space on the right side of the chart.

## [0.4.1] - 2026-06-14

### Added
- Overview chart X axis: a few evenly spaced date ticks (always including the oldest and newest day) drawn in the previously-blank bottom row and centered on the actual bar columns, so dates stay aligned with their bars even when days are aggregated into buckets and the bars occupy less than the full chart width.

### Changed
- Display quota percentages as whole numbers (e.g. `used 42%`) on the gauge bar and the used/remaining detail line, reverting the two-decimal display introduced in 0.4.0 (the extra precision wasted horizontal space without adding meaning).
- Removed the per-card "Fetched <time>" footer on the Quota page; the footer status line already reports the unified refresh time.
- The Overview chart legend now lists only the provider colors — the first/last dates moved onto the new X axis.

### Fixed
- Unified the runtime auto-refresh timer so every page shows the same countdown. Usage and quota tracked separate `Instant`s that reset independently as each finished; because the local usage scan completes far faster than the networked quota fetch, the two drifted apart and the Quota page and the other pages showed different "Auto-refresh in" values. They now share one timer that triggers both scans together and only resets once both have finished (the 0.4.0 change had unified only the config setting, not the runtime timers).

## [0.4.0] - 2026-06-13

### Added
- Antigravity quota now reports both the 5-hour and weekly limits for each model group via the Language Server's `RetrieveUserQuotaSummary` endpoint, surfaced as `Gemini (5h)`/`Gemini (7d)` and `Claude (5h)`/`Claude (7d)` rate windows.
- Split the aggregated `Cache` column into separate `Cache R` (read) and `Cache W` (write) columns in the TUI Daily, Models, and Activity drill-down views (abbreviated `CR`/`CW` when the terminal is narrow), and added `cache_read_tokens`/`cache_write_tokens` to `ModelSummary`.
- Logged a warning when a model has no pricing catalog entry after the lazy-refresh attempt, making missing liteLLM/OpenRouter/models.dev entries easy to spot.

### Changed
- Rewrote the Antigravity quota fetcher around the modern multi-window endpoint, removing the legacy pool-name matching and reset-duration heuristics (and their tests).
- Fetch provider quotas in parallel (one Tokio task per provider) and parse provider usage concurrently, so a slow or blocking provider no longer stalls the others.
- Merged the separate quota/usage auto-refresh intervals into a single `auto_refresh_secs` setting (default 5 minutes); legacy `quota_auto_refresh_secs` is migrated automatically.
- Display quota percentages with two decimal places in the gauges and summaries.
- Redesigned the quota gauge: a pure progress bar on top (no inline number or time) with a detail line directly beneath it (`<countdown> used X.XX% remaining Y.YY% <pace>`) and a blank row between consecutive windows; the reset countdown and used/remaining figures are colored by the remaining balance and the pace indicator keeps its own color (omitted once the window is exhausted). Compact cards still collapse to a single-line bar.
- Raised the Quota Overview per-provider window cap from 3 to 4 so all four Antigravity windows are visible.
- Laid out the Activity selected-day overview as a consistent two-column grid, moving the session count onto its own row.
- Replaced the single aggregated `cache_tokens` column in the daily CSV export with explicit `cache_read_tokens` and `cache_write_tokens` columns.
- Rendered the TUI quota "Fetched" timestamp in local time instead of UTC.
- Lifted the `--no-tui` summary caps: the console summary now prints all models and up to a year (365 days) of daily totals.
- Remapped the TUI "Today" shortcut from `T` to `n` to avoid clashing with the lowercase `t` (sort by tokens) shortcut.
- Toned down the footer shortcut hints by dropping the highlighted background badge in favor of subtle colored key text.
- Stopped surfacing Claude Code extra-credit usage in the CLI/TUI quota output.

### Fixed
- Fixed the Daily tab `n` ("jump to today") shortcut selecting the wrong row: it located today's index in date order while the table was sorted by the active column (default cost ↓), so the highlight and scroll jumped to an unrelated row. The renderer and the shortcut now share one `sorted_daily_rows` order, so `n` lands on today's actual displayed row.
- Raised the Antigravity Language Server request timeout from 3s to 20s (matching the other quota providers); the `RetrieveUserQuotaSummary` call is a real backend round-trip, and the tight 3s budget made it fail intermittently.

## [0.3.3] - 2026-06-12

### Fixed
- Fixed model pricing reload issue by implementing on-demand lazy refresh for missing or zero-priced models.
- Rate-limited the on-demand refresh: it is skipped when the pricing cache was fetched within the last hour, so unknown or misparsed model ids cannot trigger repeated network fetches across reloads.
- Filtered pseudo-model ids (routing aliases like `auto-gemini-3`/`gemini-default`, internal features like `codex-auto-review`, and the `unknown` parser fallback) out of the on-demand refresh trigger and the zero-cost repair loop, so misparsed model ids can no longer keep either mechanism busy forever.
- Prevented database daily snapshot pollution by only saving snapshots with valid, non-zero pricing.
- Implemented mtime-based cache invalidation for the in-memory pricing cache, ensuring long-running processes (like the TUI) automatically detect updates on disk.
- Integrated pricing cache clearing and lazy-refresh state resetting during TUI reload operations.

## [0.3.2] - 2026-06-04

### Changed
- Replaced manual, one-off model mapping values in `explicit_model_alias` with dynamic, pattern-based canonicalization rules for Minimax, Kimi (Moonshot), DeepSeek, Qwen, Claude, Gemini, and GPT (OpenAI) models to automatically support future version releases.
- Retained strict explicit mappings for specific Gemini 3.0/3.1 preview models to prevent version-crossing pricing mismatches.
- Filtered out models with a total token count of 0 in the models list summary (`load_model_summaries`), matching the display behavior of the Daily detail and Activity logs.

---

## [0.3.1] - 2026-05-27

### Added
- Added `scan_antigravity` configuration setting (default `true`) to allow toggling active Antigravity session scanning and aliases synchronization while retaining historical Antigravity usage charts.
- Added `TOKENPULSE_CONFIG_PATH` environment variable override in `ConfigManager` to allow redirecting the configuration file location for test isolation and clean environments.
- Added input, output, and cache token breakdown columns in the TUI Models view, aligning colors and styling with the Daily breakdown view.

### Changed
- Inlined the Year Heatmap legend bar directly into the widget's footer, reclaiming vertical space in the TUI Activity view.
- Consolidated Antigravity model alias resolution, utilizing a new `format_normalization_fallback` function to handle diverse model naming shapes gracefully.
- Improved the TUI reload function to load and evaluate the configuration dynamically on every refresh/reload rather than using stale startup arguments.
- Refined TUI footer shortcut layouts using pill badges and cleaned up redundant help key prompts.
- Enabled dynamic layout for the Quota page to render pace status details under gauges when the terminal height permits.

### Fixed
- Fixed unit test suite pollution by ensuring tests do not load or mutate the host user's local `config.toml` file under `~/.local`.
- Resolved TUI freezing and executor starvation by isolating blocking subprocess queries and database writes inside `spawn_blocking`.
- Configured a SQLite `busy_timeout` of 5 seconds on all database connections to prevent write-lock conflicts during concurrent TUI auto-refresh cycles.

---

## [0.3.0] - 2026-05-26

### Added
- Added interactive Settings tab in the TUI, allowing runtime toggles of display modes, auto-refresh intervals, active theme preferences, and enabled providers.
- Unified command line entry points under the default `tokenpulse` command (previously split into separate usage/quota subcommands).
- Integrated background auto-refreshing for both quota and usage states in the TUI.
