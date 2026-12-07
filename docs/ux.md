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
- **Stable positions.** Panels keep their place, so a session is found where it was last time:
  on `ALL` projects run A to Z by name, on a project's tab the live sessions run youngest first, followed by
  the dormant and dead ones, youngest first too. Sorting "needs you first" is a toggle, never the default.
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

| State | Icon | Colour | Meaning |
|---|---|---|---|
| Needs you: permission | `▲` | coral | Stopped in the middle of work, waiting for an approval |
| Needs you: input | `▲` | coral | Asked a question or opened a dialog |
| Your turn | `✓` | sunshine yellow | Finished its turn; waiting for the next prompt |
| Working | `●` | lagoon blue | Running a turn |
| Ended | `✕` | grey | A background session that finished, failed or was stopped |

The palette is a tropical sunset: pale yellow, peach, coral, hibiscus pink and lavender, a lagoon
blue for work in progress, and greys for what is still. Peach marks warnings (plan mode, a cache
about to expire), pink the selection, and the app's name in the header runs through the whole
gradient.

**One colour per status.** A session's status is its state, unless it has gone still. One mapping
gives each status its colour, and the large number, the state icon and word, the panel's border
and the session's cell in a project panel all take it from there, so they always agree:

| Status | Colour | When |
|---|---|---|
| Needs you | coral | Waiting for a permission or an answer |
| Your turn | sunshine yellow | Finished its turn |
| Working | lagoon blue | Running a turn |
| Dormant | dusky lavender grey | No message for 30 minutes (sub-agents included), or its prompt cache has expired. It keeps its state's icon and word; what it waits for is probably not urgent, and resuming it costs a full cache write |
| Dead | dark grey | Ended, not known, or no message for over an hour. A session that was never prompted has no transcript; it shows "no messages yet" and ages from its start, so a panel opened and forgotten ends as `DEAD`, "never used". A session still listed but silent that long shows `✕ DEAD` with the state it died in below ("was your turn") |

A selected panel that is dormant or dead gets a pink border, so the selection stays easy to find.

Plan mode is a mode, not a state: a session can be planning and waiting at once. It is shown as a
`PLAN` badge beside the model.

## Visual hierarchy of a panel

A terminal has one font size. Size is made with half-block glyphs that span three rows, weight with
bold and colour, and quiet with dim text. A panel has exactly three levels:

1. **Large: the state and how long it has lasted.** The state icon and the time in that state in
   large digits, in the state's colour, with the state word and its reason beside it. Units stay
   small beside their number (`4m`, `2h05m`, `3d04h`); under a minute shows `0m`, so nothing ticks
   every second. This is the one element readable from across the room.
2. **Medium: context.** One bold line: a bar and the share of the model's context window in use.
   Once the session has compacted automatically, a tick on the bar marks the token count at which
   that happened.
3. **Small: everything else, icon led and dim.** The main conversation's sub-agents, model and
   mode, the app the session runs in, tokens, prompt cache, session age.

A session is one main conversation: the one you talk to. Sub-agents are not sessions; they hang
below the conversation that started them and are never counted at its level.

The session's identity (project and branch) is the panel's title, in the border.

```
╭─ example-api · feature/login ────────╮
│   ▄ ▄                                │
│ ▲ █▄█   NEEDS YOU                    │
│     █m  permission                   │
│ └⋔ 1 sub-agent running  Explore      │
│ ctx ▓▓▓▓░░░┃░░░░░░░░░░░░ 24% of 1M   │
│ ◆ fable-5.2  PLAN  ▣ VS Code         │
│ Σ 1.2M  ◔ 11m  ✎ 4m  ◷ 2h14m         │
╰──────────────────────────────────────╯
```

- `└⋔` hangs the conversation's sub-agents below it: how many run, and their types. When none
  runs it says how many finished, dimmed; a conversation that never started one leaves the row
  empty.
- `▣ VS Code` is the app the session runs in: VS Code, Desktop (the Claude desktop app), terminal
  or SDK.
- `◔ 11m` is the time until the prompt cache expires. It is shown while the session waits and hidden
  while it works, because every request renews it. It turns peach in the last quarter of its life.
- `✎ 4m` is the time since the last message of the conversation or any of its sub-agents.
- `◷ 2h14m` is the session's age.
- Icons are single-width symbols, never emoji, and each has an ASCII fallback (`-ascii`).

## Projects and tabs

A project is a git repository (a worktree counts as its main repository), or else the session's
folder. It is named by its folder's name only.

- **Tabs.** Below the header is a tab strip, drawn the way Charm's own Bubble Tea and Lip Gloss
  examples draw tabs: each tab is a small box standing on a baseline that runs the full width, and
  the active tab is open at the bottom, joined to the content below it, so which tab is open shows
  in the shape, not only in the colour. The active tab's label is bold and its border bright;
  others are dim. Tabs are `ALL`, then one per project with live sessions, A to Z like the
  panels on `ALL`; each shows its session count and, in red, `▲` and how many need you. When they
  do not fit, the strip scrolls to keep the active tab in view and counts the rest (`+2 more`). The
  gap at the right names the keys. A click anywhere on a tab, `tab` / `shift+tab`, or `0` to `9`
  opens a tab. `esc` steps back one level at a time: from a detail view to its tab, then from a
  selected panel to nothing selected, then from a project's tab to `ALL`.

```
 ╭──────────╮╭──────────────────╮╭───────────────╮
 │ ALL 4 ▲1 ││ example-api 2 ▲1 ││ example-web 1 │          tab · shift+tab
─┘          └┴──────────────────┴┴───────────────┴──────────────────────────
```

- **On ALL, one panel per project.** A project with several sessions is one panel, with a double
  border: the session that most needs you in large type, and beside it a mini grid with a cell per
  session, coloured by state and carrying its icon (2×2 for up to four sessions, 3×2 up to six, 3×3
  up to nine; past nine the last cell counts the rest). Below are the counts per state, the
  sessions and their running sub-agents, and tokens. `enter`, a double click or `o` opens the
  project's tab. A project with one session keeps its session panel: `enter` on it also goes to the
  project's tab, while a double click or `o` acts on its session as on a project's tab.
  Its border follows the liveliest session: a live one before a dormant one, so a
  project with work going on never looks asleep.
- **On a project's tab**, every session has its own panel.

```
╔═ example-api ════════════════════════╗
║   ▄ ▄                         ▲   ●  ║
║ ▲ █▄█   NEEDS YOU                    ║
║     █m  feature/login · lo…          ║
║                                      ║
║ ▲ 1 need you  ● 1 working            ║
║ 2 sessions  ⋔ 1 sub-agent running    ║
║ Σ 1.2M  18k/min  enter: open         ║
╚══════════════════════════════════════╝
```

## The grid

- Four columns on a wide terminal, dropping to three, two or one as it narrows; a panel never
  shrinks below its minimum width. Rows scroll as the selection moves.
- The dashboard refreshes every 3 seconds.
- Header: counts per state (`▲ 2 need you  ✓ 2 your turn  ● 5 working`) and the combined token rate
  over the last 5 minutes.
- Footer: what is outside the visible rows (`▼ 1 more below (1 need you)`, in peach when any of it
  needs you), and the keys. A failed refresh shows there; the last good data stays on screen.
- Selection: nothing is selected at start or after switching tabs, so no panel looks singled out.
  The first arrow or `hjkl` press selects the first panel, a click selects the panel clicked, and
  the selected panel has a heavy pink border. Arrows then move it, the mouse wheel scrolls, and
  `enter` opens it. A slow second click on the selected panel simply selects it again, and starts
  timing a new double click.
- On ALL, `enter` on any panel goes to its project's tab. On a project's tab, `enter` opens a
  session's detail view: everything known about it, and its sub-agents as a tree
  below the main conversation: state, type, model, background or not, and the task it was given.
- A double click (a second click on the same panel within 400 ms; the first one selects it) or `o`
  on the selected panel jumps to where the session runs. For a session that runs in VS Code it
  brings the VS Code window that has the session's folder open to the front and switches the
  Claude Code extension there to the session. On a project panel it opens the project's tab. Any
  other session stays put, and the footer says why: "runs in a terminal · no window to open", or
  "no messages yet · app not known" for a session never prompted.
- The footer shows a short note for 5 seconds: "opening example-api in VS Code…", then "opened in
  VS Code" or "could not open VS Code: " and the reason. A failed refresh takes its place while it
  lasts.
- `s` puts the panels that need you most first, by status (needs you, your turn, working,
  dormant, dead), keeping the A to Z or youngest-first order within each; off by default, so panels keep their place.
- `?` shows help with the meaning of every symbol; `q` quits.
- When output is not a terminal, or with `-list`, the sessions are printed once as a plain table.

## Where each value comes from

| Value | Source |
|---|---|
| State, waiting reason, working directory, start time | `claude agents --json`, the documented list of live sessions |
| Time in state | Timestamps of the session's transcript entries |
| Project, branch | The working directory's `.git` files, read directly; else the branch recorded in the transcript |
| Model, plan mode | The latest transcript entries of the session |
| Tokens, context used | The usage recorded with each response in the transcript |
| Context window | A fixed table of the current Claude models. A model that is not in it shows the token count without a percentage |
| Compaction tick | The token count recorded at the session's last automatic compaction; absent until there is one |
| Cache expiry | The time of the last request plus the cache lifetime recorded with it |
| Last message, dormant | The latest timestamp in the transcripts of the conversation and its sub-agents |
| Sub-agents | The session's sub-agent transcripts and the metadata file beside each: type, task, model, background or not, nesting depth, and whether it finished. Where an older metadata file does not record finishing, a sub-agent runs until its last response is final or it has handed its report back. One last written before the session started (an earlier run, before a resume) does not count |
| App | The entrypoint recorded in the transcript: `claude-vscode`, `claude-desktop`, `cli`, `sdk-…` |
| VS Code window to jump to | The session's working directory (from `claude agents --json`) and its ID; only for a session whose entrypoint is `claude-vscode` |

The transcript format is internal to Claude Code and changes between versions. A field that is
missing or has changed shape turns its value into `–`; it never breaks the panel.
