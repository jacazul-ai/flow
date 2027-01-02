# Commands

Owner of: the index of every command, by topic.

Run `jacazul-flow help <command>` for the syntax, prerequisites, effects, and
examples of any command.

## [Initiatives](initiatives.md)

| Command | Purpose |
|---|---|
| `plan` | Create an initiative and chained tasks (alias: initiative, ini) |
| `goal` | Set an initiative goal |
| `organize` | Reorder pending tasks within one initiative |
| `plans` | List initiative summaries (alias: inis, initiatives) |
| `backlog` | Hide an initiative from default dashboards |
| `activate` | Restore a backlog initiative |
| `roadmap` | Manage the project roadmap ledger |
| `rename` | Rename an initiative |

## [Tasks](tasks.md)

| Command | Purpose |
|---|---|
| `execute` | Start a ready task |
| `outcome` | Record the result required for completion |
| `done` | Complete a task and expose ready work |
| `reopen` | Return a completed task to pending |
| `discard` | Discard a task with an audit outcome |
| `commit` | Draft a conventional commit from focus |
| `next` | List ready tasks |
| `amend` | Correct a task description or ticket |
| `urgent` | Raise task urgency |
| `block` | Add a task dependency |
| `unblock` | Remove a task dependency |
| `wait` | Postpone task readiness |

## [Focus](focus.md)

| Command | Purpose |
|---|---|
| `focus` | Switch the project and session focus |

## [Sessions](sessions.md)

| Command | Purpose |
|---|---|
| `onboard` | Render a one-shot agent context briefing |
| `handoff` | Start a task with handoff context |
| `session` | Manage native project sessions |

## [Context](context.md)

| Command | Purpose |
|---|---|
| `note` | Add or delete structured task context |
| `notes` | List task annotations |
| `context` | Show direct and inherited task context |
| `ticket` | Link a task to an external ticket |

## [Reports](reports.md)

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

## [Runtime](runtime.md)

| Command | Purpose |
|---|---|
| `help` | Show the agent workflow briefing |
| `skill` | Render the canonical jacazul-flow agent skill |
| `info` | Show resolved runtime defaults |
| `init` | Create or upgrade the project database |
| `migrate` | Migrate legacy tw-flow workflow state |
