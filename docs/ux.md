# Dashboard UX

The rules the dashboard's view is held to. Read this before changing what a panel shows or how the
grid behaves. The dashboard is not built yet; this is the design it is built to.

## What the dashboard is for

One person supervises many agent sessions. Their attention is the scarce resource, so the dashboard
answers three questions, in this order:

1. **Which session needs me?** A session blocked on a person is the most expensive state there is.
2. **Is the rest making progress?** Working sessions should be visible but quiet.
3. **What happens next if I do nothing?** A context that is about to be compacted, a prompt cache
   that is about to go cold.

## Principles

- **Attention first.** States that wait on a person are the loudest thing on screen. Working is
  calm. Nothing moves or flashes unless a session's state changed.
- **Perceive, understand, project.** Every panel shows the state, the reason for it (waiting for
  what) and what is coming (compaction, cache expiry).
- **Overview first, details on demand.** A panel carries a handful of facts. Everything else is in
  the detail view of the selected session.
- **Stable positions.** Panels keep their place, ordered by start time, so a session is found where
  it was last time. Sorting "needs you first" is a toggle, never the default.
- **Nothing hidden.** Sessions outside the visible rows are counted in the header, and the footer
  says how many are below and whether any of them needs a person.
- **Measured, not estimated.** A value is shown only when it is read from a recorded source. A value
  that cannot be read is shown as `–`, never guessed. The only built-in constant is the context
  window of each current Claude model.
- **Never colour alone.** Every state has an icon, a word and a colour. The dashboard stays readable
  without colour (`NO_COLOR`) and with a colour vision deficiency.
- **Untrusted text.** Names, titles, branches and paths come from session data and pass through the
  terminal-safe filter before they are shown ([`SECURITY.md`](../SECURITY.md)).

## States

Ranked by how much they need a person. Colour follows the rank.

| State | Icon | Meaning |
|---|---|---|
| Needs you: permission | `▲` | Stopped in the middle of work, waiting for an approval |
| Needs you: input | `▲` | Asked a question or opened a dialog |
| Your turn | `✓` | Finished its turn; waiting for the next prompt |
| Working | `●` | Running a turn |
| Compacting | `●` | Working, with a `compacting` note |
| Failed, stopped | `✕` | Ended without finishing |

Plan mode is a mode, not a state: a session can be planning and waiting at once. It is shown as a
`PLAN` badge beside the model.

## Visual hierarchy of a panel

A terminal has one font size. Size is made with block glyphs that span rows, weight with bold and
bright, and quiet with dim text. A panel has exactly three levels:

1. **Large: the state and how long it has lasted.** The state icon and the time in that state, drawn
   in block digits two rows tall and in the state's colour, with the state word and its reason
   beside it. This is the one element readable from across the room.
2. **Medium: context.** One bold line: a bar and the share of the model's context window in use.
   Once the session has compacted automatically, a tick on the bar marks the token count at which
   that happened.
3. **Small: everything else, icon led and dim.** Model and mode, agents and sub-agents, tokens,
   prompt cache, session age.

The session's identity (repository and branch) is the panel's title, in the border.

```
╭─ example-api · feature/login ──────────╮
│                                        │
│  ▲   █ █  █▀▄▀█     NEEDS YOU          │
│      ▀▀█  █ ▀ █     permission         │
│                                        │
│  ctx ▓▓░░░░░░░░  24%  of 1M            │
│                                        │
│  ◆ fable-5.2 PLAN   ⑂ 1+3   ⏱ 2h14m    │
│  Σ 1.2M tokens      ❄ cache 11m        │
╰────────────────────────────────────────╯
```

- `⑂ 1+3` is one main agent and three running sub-agents.
- `❄ cache 11m` is the time until the prompt cache expires. It is shown while the session waits and
  hidden while it works, because every request renews it.
- Icons are single-width symbols, never emoji, and each has an ASCII fallback.

## The grid

- Four columns by two rows on a wide terminal. The column count drops to three, two or one as the
  terminal narrows; a panel never shrinks below its minimum width.
- More sessions than fit: the grid scrolls by whole rows.
- The dashboard refreshes every 3 seconds.
- Header: counts per state (`2 need you · 5 working · 2 your turn`) and the combined token rate.
- Footer: what is below the fold (`▼ 1 more below (1 needs you)`) and the keys.
- Keys: arrows or `hjkl` move the selection, `enter` opens the detail view, `s` toggles the sort,
  `?` shows help, `q` quits.

## Where each value comes from

| Value | Source |
|---|---|
| State, waiting reason, working directory, start time | `claude agents --json`, the documented list of live sessions |
| Time in state | Timestamps of the session's transcript entries |
| Repository, branch | The working directory's `.git`, and the branch recorded in the transcript |
| Model, plan mode | The latest transcript entries of the session |
| Tokens, context used | The usage recorded with each response in the transcript |
| Context window | A fixed table of the current Claude models. A model that is not in it shows the token count without a percentage |
| Compaction tick | The token count recorded at the session's last automatic compaction; absent until there is one |
| Cache expiry | The time of the last request plus the cache lifetime recorded with it |
| Sub-agents | The session's sub-agent transcripts |

The transcript format is internal to Claude Code and changes between versions. A field that is
missing or has changed shape turns its value into `–`; it never breaks the panel.
