# TokenPulse Documentation

This folder is the technical and maintainer documentation. To avoid the docs
drifting or repeating each other, every topic has **one canonical home** — edit
that file and link to it from elsewhere rather than copying content.

## Map

| Doc | Audience | Canonical home for |
| --- | --- | --- |
| [`../README.md`](../README.md) | Users | Install, quick start, and feature highlights. Keep it short; link here for depth. |
| [`USAGE.md`](USAGE.md) | Users | CLI flags & exports, TUI keybindings, `config set` options, Session Keeper, Tailscale/LAN/service setup, local storage, and building from source. |
| [`DESIGN.md`](DESIGN.md) | Contributors | Architecture overview: package layout, runtime ownership, data flow, and adding sources. |
| [`modules/quota.md`](modules/quota.md) | Contributors | Code map for `internal/quota`: fetchers, snapshot normalization, cache, and history compaction. |
| [`modules/usage.md`](modules/usage.md) | Contributors | Code map for `internal/usage` and `internal/scan`: parser pipeline, cursors, and ledger schema. |
| [`modules/pricing.md`](modules/pricing.md) | Contributors | Code map for `internal/pricing`: catalog selection, price periods, and `reprice`. |
| [`modules/tui.md`](modules/tui.md) | Contributors | Code map for `internal/tui`: files, tabs, `runtime.Client` boundary, and keys. |
| [`specs/`](specs/) | Contributors | Binding feature and protocol specs (named by feature, no dates). See [`specs/README.md`](specs/README.md). |
| [`RELEASING.md`](RELEASING.md) | Maintainers | Release runbook: versioning, changelog, tagging, and GitHub/npm publishing. |
| [`archive/`](archive/) | — | Historical plans; not maintained. |

## Where things live (to prevent duplication)

- **User-facing usage, CLI examples, TUI keybindings, and local storage** → [`USAGE.md`](USAGE.md).
- **Architecture and package layout** → [`DESIGN.md`](DESIGN.md) (do not duplicate package trees in other docs).
- **Binding behavior** (CLI contracts, config schema, pricing, quota providers, reports, TUI pages, remote API/PWA, Keeper, notifications) → [`specs/`](specs/).
- **Code navigation summaries** → [`modules/`](modules/) (link back to `specs/` rather than restating rules).
- **Release and packaging steps** → [`RELEASING.md`](RELEASING.md).
- **Working notes, dated decisions, and plans** → `.agents/notes/` and `.agents/plans/` (not committed to `docs/`).
