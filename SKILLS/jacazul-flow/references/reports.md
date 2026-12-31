# Reports

Owner of: reading workflow state, output formats, the cache, and errors.

## Which report

- `status` is the hands-on view of the focused initiative: use it while
  working.
- `ponder` is the project landscape across initiatives: use it to orient
  when nothing is anchored or the operator asks for the whole picture. It is
  bounded: only plans with open tasks, the 15 most urgent open tasks, and the
  3 most recently closed plans. Find older closed plans with `plans --closed`.
- `tree` shows an initiative's dependency chain; `active`, `blocked`, and
  `overdue` filter tasks by state; `history` shows what changed.

```bash
jczl-flow plan parity 'Define schema' 'Implement store'
jczl-flow status
jczl-flow ponder
jczl-flow tree parity
jczl-flow blocked
```

## Formats

Text is the default conversation format. Use a structured format only when a
program must parse a complete report; `jczl-flow help <command>` lists the
formats a report accepts. Full UUIDs are the identity in structured output.

## Cache

Reports cache their output per session. Changing between short and full UUID display refreshes text reports; structured reports retain their existing UUID fields. A `[cached]` signal means nothing
changed since the last full report: reason from that report and do not
reproduce it. Force a refresh only on an explicit request or a concrete
reason to distrust the cache; `cache` inspects or clears it.

## Errors

Successful state changes print to stdout. Failures print to stderr with an
`ACTION:` line: treat it as the next valid move and follow it instead of
retrying blindly. Healthy no-op checks stay quiet unless the command is a
report.

## Commands

| Command | Purpose |
|---|---|
| `status` | Show pending tasks for the current project |
| `history` | Show task or initiative history |
| `active` | List active tasks |
| `blocked` | List blocked tasks |
| `overdue` | List overdue tasks |
| `ponder` | Render the project initiative dashboard |
| `tree` | Show task dependency markers |
| `cache` | Inspect or clear derived output cache |

Run `jczl-flow help <command>` for the syntax of each one.
