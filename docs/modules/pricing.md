# Pricing Module

Pricing turns token facts into estimated cost. Binding behavior is in
[`../specs/pricing.md`](../specs/pricing.md).

## Catalog

`internal/pricing` fetches models.dev and LiteLLM in parallel without holding
the catalog mutex across network I/O, indexes every model by its canonical id,
and selects one entry per model:

1. an official provider in the global catalog (`models.dev`, then allowlisted
   LiteLLM entries);
2. an official regional provider;
3. fallback providers on `models.dev`: OpenRouter, Vercel, then Cloudflare.

Entries whose rates disagree within the same provider are skipped; an all-zero
entry never prices. The selected catalog and its fetch time are cached as
`pricing-cache.json` (written atomically). A published cache rate of `0` is a
real price and is preserved via `cache_read_set`/`cache_write_set`.

## Periods and cost

`usage.db` stores `model_price_periods` and `model_releases`. A model gets an
open period from `0000-01-01` the first time it is priced. Later rate changes
close the active period at yesterday and open a new one today; a period that
already started today is updated in place. Messages are costed by the period
covering their date.

Re-ingesting an existing message with unchanged tokens preserves its stored cost
above 0. When a catalog sync updates a model's price period, messages covered by
the changed period are recomputed and unpriced messages are backfilled when a
period covers them. `tokenpulse reprice --apply` replaces all periods and
recomputes full history.

## Commands

```bash
tokenpulse reprice                         # dry run: fingerprint + per-model report
tokenpulse reprice --json
tokenpulse reprice --apply --yes --expect <fingerprint>
```

A dry run writes nothing. Apply refuses a stale fingerprint, writes a
`*.pre-reprice.<timestamp>.bak` backup with mode 0600, replaces every period
with one open period per selected model, recomputes every message from its
stored tokens and rebuilds daily rollups. When `serve` runs, the command goes
through its local socket so it waits for an in-flight scan and clears the
report cache.
