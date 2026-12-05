# TokenPulse Documentation

Every topic has **one canonical home** — edit that file and link to it from
elsewhere rather than copying content.

## Map

| Doc | Audience | Canonical home for |
| --- | --- | --- |
| [`../README.md`](../README.md) | Users | Install, quick start, and feature highlights. |
| [`USAGE.md`](USAGE.md) | Users | CLI flags & exports, TUI keybindings, `config set` options, Session Keeper, remote/service setup, local storage, and building from source. |
| [`DESIGN.md`](DESIGN.md) | Contributors | Architecture overview, package layout, runtime ownership, data flow, and adding sources. |
| [`specs/`](specs/) | Contributors | Binding feature, storage, CLI, TUI, and remote API specs (see [`specs/README.md`](specs/README.md)). |
| [`RELEASING.md`](RELEASING.md) | Maintainers | Release runbook: versioning, changelog, tagging, and GitHub/npm publishing. |
| [`archive/`](archive/) | — | Historical plans and migration records; not maintained. |

## Where things live

- **User guide, CLI examples, TUI keybindings, local storage** → [`USAGE.md`](USAGE.md).
- **Architecture and package layout** → [`DESIGN.md`](DESIGN.md).
- **Binding behavior and schemas** → [`specs/`](specs/).
- **Release and packaging steps** → [`RELEASING.md`](RELEASING.md).
- **Working notes, dated decisions, and plans** → `.agents/notes/` and
  `.agents/plans/` (not committed to `docs/`).
