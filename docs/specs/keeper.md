# Keeper

The Keeper drives agent CLIs with tiny prompts so rate-limit windows start
when the user wants them to. It fires three kinds of ping: a 5h daily
wakeup at a configured time, a weekly ping after a weekly quota window
resets, and a manual ping (`p` on the Keeper tab). Every ping spends real
quota, so the master switch `keeper_engine` defaults to off.

## Model resolution

Model resolution is fail-fast: a model that cannot be resolved fails the
ping, and is recorded as a failed execution in `keeper_executions`. There is no
hardcoded fallback model, because a stale default would silently ping a retired
model.

- **Claude** picks the newest Haiku model from Claude's local model catalog.
- **Codex** picks the newest Luna model from Codex's local model cache.
- **Antigravity** reads the models reported by `agy models` for a quota group.
  A model belongs to the group whose slug (the group name lowercased with
  whitespace runs replaced by `-`) is the longest prefix of the model id.
  - **Gemini-family candidates** (model ids beginning with `gemini-`) rank by
    output price from the pricing catalog, lowest first; unpriced models rank
    after priced models. Ties use the newest version, then the lowest thinking
    level (`-low`, no suffix, `-medium`, `-high`, `-xhigh`), then the model id.
  - **Non-Gemini candidates** rank by the saved model-family priority:
    Claude families **Haiku → Sonnet → Opus → Fable**, and OpenAI/Codex
    families **Luna → Terra → Sol → Astra**. A family absent from the available
    candidates is skipped, so the cheapest available family wins (for example,
    a Claude group without Haiku picks Sonnet). Models matching no known family
    rank after known families by output price. Ties use the newest version, then
    the lowest thinking level, then the model id.
- A ping with no group (the Antigravity daily wakeup) uses the same
  Gemini-family ordering over the Gemini models in the local alias history.
- The 5h daily wakeup for Claude and Codex uses the agent's regular resolver.

## Execution safety & daily retries

- Command templates quote `{model}` and `{prompt}` safely before shell
  execution so special characters in model ids or prompts cannot be interpreted
  by the shell.
- Each Keeper command runs in its own process group (`Setpgid`), and a timeout
  signals and kills the entire process group so no child agent CLI survives to
  spend quota.
- `keeper_state.json` is written atomically via temp file, `fsync`, and rename.
- Daily wakeups track failure and retry at 15, 30, and 60 minutes, at most
  three retries, rather than suppressing the agent for the entire day when a
  transient failure (such as offline wake) occurs. Retries stay within the
  local day of the original trigger, so a late-night failure cannot fire after
  midnight or stamp the next day as already triggered.

## Weekly targets

A weekly target is one weekly quota window the Keeper keeps anchored. Each
target has:

- a **key**, which names its last-fired time in `keeper_state.json` and its
  in-flight lock. Only one ping per key runs at a time;
- a **group**: the `model_family` of the weekly window it follows, or none,
  meaning the agent's overall weekly window (the one without a
  `model_family`). A per-model sub-limit, such as Claude's `Opus (7d)`, is
  never followed by a target without a group.

Claude and Codex always have exactly one target, keyed by the agent name,
with no group.

### When a weekly ping fires

A weekly ping exists to start a weekly window's clock, which only runs once
the window is used. A missed reset leaves the window idle for a whole cycle,
while an extra ping costs one tiny prompt, so the rule is chosen to never
miss a reset: it looks at the window's current state, not at a change
between two refreshes, and needs no memory of earlier snapshots.

On every quota refresh the runtime completes (and on each scheduled Keeper
check), a weekly ping fires for a target when both hold:

- **The window has not started**: it is 0% used and its `resets_at` is more
  than its period minus 4 hours away (6 days 20 hours for a 7d window). A
  window without `resets_at` counts as not started. Once a window starts,
  the provider fixes its `resets_at` even while its usage still reads 0%
  (a ping uses too little to show), so within 4 hours it no longer counts as
  not started.
- **The key is past its cooldown**: 5 hours after the key's last weekly ping
  if that ping succeeded, 1 hour if it failed. The cooldown runs from when
  the ping started (its last-fired time in `keeper_state.json`); only keys
  whose last weekly ping failed are stored in `weekly_failed`, and a success
  removes the key. The success cooldown is longer than the 4-hour margin, so
  the window a ping just started is never pinged again for the same cycle.

This covers a reset that happened while TokenPulse was not running
(including an early reset by the provider), a failed ping, a switch turned
on later, and a window nobody has used yet: each is pinged on the next
refresh. A target whose ping is still running is skipped and evaluated again
on the next refresh.

A weekly ping also fires as a fallback once `resets_at + 1 minute` has
passed without a ping for that cycle (at most once per 12 hours per key), so
a reset is still pinged while quota refreshes keep failing.

## Antigravity quota groups

Antigravity meters quota per model group. The quota API returns each group
as a set of windows with that group's name as `model_family`. Today these
are `Gemini`, `Claude`, and `Gemini 4 Argon`, each with its own weekly
reset time. Groups are taken from the snapshot, never from a hardcoded
list, so a new group the API starts reporting is covered automatically.

### Setting

- Config: `[keeper.agents.antigravity] weekly_all_groups`, a boolean,
  default `false`. An existing config without the key reads as `false`.
- Settings row and `tokenpulse config set` key: `keeper_antigravity_groups`,
  values `gemini_flash` (false) and `all` (true). Any other value is
  rejected with the list of accepted values. `tokenpulse config show`
  reports the current value.
- Only Antigravity reads this setting.

### Targets

The groups are the distinct `model_family` values among the Antigravity
snapshot's weekly windows, in snapshot order. The first is the **primary
group** (`Gemini`, which the quota fetcher sorts first).

- `gemini_flash` (default): one target, key `antigravity`, the primary
  group. An idle window in any other group fires nothing.
- `all`: one target per group. The primary group keeps key `antigravity`,
  and every other group uses `antigravity:<group>` (e.g.
  `antigravity:Gemini 4 Argon`). Each target is evaluated against its own
  group's weekly window and reset time, independently of the others.
- With no snapshot, or one without weekly windows, there is one target,
  key `antigravity`, with no group.

The primary group keeps the key it always had, so switching the setting
either way neither replays nor double-fires a ping.

The manual ping follows the same setting: one ping for the primary group,
or one ping per group.

The 5h daily wakeup is not affected by this setting and always pings the
primary group's model.

### Model per group

Every Antigravity target resolves its model when the ping fires using
"Model resolution". Each line of `agy models` output is
`<model id>\t<label>`; lines that do not have this shape are ignored. If
`agy models` cannot run or exits with an error, or no model matches the group,
the ping fails with that reason. No other model is tried.

### Keeper card

"Weekly Sync: Next" shows a single time: the earliest pending trigger
among the agent's targets. In `all` mode the group's name follows the
time. The card shows a ping as running while any of the agent's targets
holds its lock.
