# flow CLI Navigation

`flow`'s root help is organized by operator intent rather than alphabetic
command name. Use it to choose the workflow family first, then use
`jacazul-flow help <command>` for the exact contract.

```bash
jacazul-flow help
jacazul-flow --help
jacazul-flow help status
jacazul-flow help migrate
```

`jacazul-flow help` and `jacazul-flow --help` render the same agent-facing root briefing.
The parser remains responsible for recognizing options, but it does not own
primary help presentation. Root help includes these global options:

- `-v`, `--verbose`: enable verbose mode;
- `-V`, `--version`: show the version;
- `--project`: select the project identity;
- `--taskdata`: select the legacy Taskwarrior data directory;
- `--task-binary`: select the Taskwarrior executable for migrations;
- `--database-path`: select the project SQLite database;
- `--session`: select the workflow session identity;
- `--home`: select the runtime home directory;
- `--uuid-display`: select short or full UUIDs in text output;
- `-h`, `--help`: show the root briefing.

The `jacazul` launcher settles storage from its own resolved runtime before
the engine parses the operator's flags. Its argument guard must account for
the seven value-taking global options (`--project`, `--session`, `--home`,
`--database-path`, `--taskdata`, `--task-binary`, `--uuid-display`). The
new presentation-only flag requires a coordinated launcher update; embedded
callers can provide the resolved default through `Env.UUIDDisplay`. A
contract test in `internal/config` pins this list: adding, renaming, or
removing a value-taking global option fails it, and the change must be
announced to the launcher.

Compatibility aliases remain routable and are documented with
`jacazul-flow help <alias>` without appearing as duplicate canonical commands in the
root taxonomy. Legacy runtime flags are different: `--project-id` and
`--session-id` are rejected by the new CLI.

### Runtime defaults

The implemented standalone runtime contract is maintained in
[Runtime Defaults](runtime-defaults.md). It covers canonical names,
precedence, project/worktree resolution, launcher-owned sessions, and the
legacy-name migration table. The persisted configuration layer is explicitly
deferred to [flow-config-layer / GitHub #18](https://github.com/jacazul-ai/flow/issues/18).

## Canonical embedded skill

`jacazul-flow skill` prints the `SKILL.md` hub of the canonical `jacazul-flow`
agent skill; `jacazul-flow skill --out <dir>` writes the hub and its references
below `<dir>`. The skill is generated from the command registry, the task and
annotation catalogs, and the runtime names, and every example it contains is
executed by the test suite. Rendered text always uses `jacazul-flow ...`, the
same form as the help. The command never opens workflow storage. Layout, sources, guarantees, and known gaps are
recorded in [jacazul-flow-skill.md](jacazul-flow-skill.md).

## Deterministic agent onboarding

`jacazul-flow onboard` is the one-shot bootstrap briefing for an agent. It
composes existing workflow primitives without creating a second persistence
model or replacing the individual commands:

1. render a pending session handoff first;
2. render the current session focus and focused task context;
3. render focused `status` when an anchor exists;
4. render the project-wide `ponder` dashboard when no anchor exists, without
   repeating the session context the briefing already printed;
5. deliver the handoff after the complete briefing renders successfully;
   native dumps remain pending until `session ack` explicitly acknowledges them.

### Ponder dashboard

`jacazul-flow ponder` is bounded agent context with the shape of the reference
`tw-flow ponder`. Plans with nothing left to do are not listed in it; they are
found through `plans --closed`. Its sections, in order:

- `SESSION CONTEXT`: focus, task stack, and plans of interest;
- `[PULSE SUMMARY]`: the focused plan, the plans with open work and the tasks
  completed today; `Health` counts pending, active and overdue tasks of the
  plans the session looks at; `Global` counts every open task of the project
  and the `Registry` of initiatives holding archived and trashed tasks;
- `[TASK LANDSCAPE]`: only the plans with open tasks, alphabetical, with
  active, ready and open totals and the initiative goal under its plan;
- `[TACTICAL READOUT]`: the 15 most urgent open tasks, active ones first. The
  mode column shows the stored mode, else a legacy `[MODE]` prefix of the
  description (the prefix is not repeated in the description), else
  `--------`;
- `[RECENTLY CLOSED]`: the 3 plans closed most recently, as
  `✓ <plan> [YYYY-MM-DD] — <OUTCOME, cut at 60 characters>`.

Plans of interest narrow the session-scoped sections; `--all` lifts that
filter but keeps the limits. Archived and trashed tasks stay out of every
list and count only in the `Registry`.

```text
[TASK LANDSCAPE]
  parity | Active: 1 | Ready: 2 | Total: 4
    Goal: Ship deterministic workflow parity
```

`jacazul-flow session dump` creates a native draft. Finalize it before delivery:

```bash
jacazul-flow session dump
jacazul-flow session finalize <dump-id> \
  --references 'Refs: #27; internal/cli/session.go:223' \
  --actions 'Run the next command' \
  --notes 'Record gotchas and decisions'
```

The finalized dump contains fixed `Focus`, `References`, `Actions`, and `Notes`
sections. `Actions` is mandatory; the other agent-owned fields may use their
explicit empty defaults. `session resume` and `onboard` deliver the latest
pending dump and record delivery without acknowledging it. Use
`jacazul-flow session ack` to release the next dump. A legacy tw-flow session
note arrives through `migrate taskwarrior` as the session's first dump, with
its free text and no fixed sections, and follows the same lifecycle. Onboard is observational: it does not execute or
start the focused task, and output failure leaves the native handoff pending for
retry.

### Runtime info report

`jacazul-flow info` resolves and reports the invocation context without opening
SQLite or mutating runtime state. It shows project and session identity, home,
Taskwarrior data, native and legacy database paths, output format, working
directory, version, path existence, and the source of each resolved value.

```bash
jacazul-flow info
jacazul-flow info --format json
```

Sources are reported as `flag`, `environment`, `runtime`, `default`, or
`derived`. This command does not run Taskwarrior export, migrate legacy state,
read focus files, or create missing directories.

### Project database init

`jacazul-flow init` settles the project database ahead of the first workflow
command. Any command that opens SQLite still creates the database lazily; `init`
only makes that step explicit and observable. It accepts no arguments and reads
the global `--verbose` flag, so `jacazul-flow init --verbose` and
`jacazul-flow -v init` are equivalent.

```bash
jacazul-flow init
jacazul-flow init --verbose
jacazul-flow --database-path /tmp/flow.sqlite3 init
```

| Database state | stdout | stderr | Exit |
|---|---|---|---|
| Missing | `Created project database at <path> (schema vN)` | — | 0 |
| Older schema | `Upgraded project database at <path> (vA -> vB)` | `Schema upgrade required: vA -> vB; applying embedded migrations.` | 0 |
| Left at the previous release's path | `Moved legacy database to <path>`, then the line for the moved database | — | 0 |
| Current | nothing; with `--verbose`, `Project database is current at <path> (schema vN)` | — | 0 |
| Newer than the binary, or both database paths present | — | the existing error with `ACTION:` | 1 |

`init` writes no initiatives, tasks, sessions, focus, or cache entries, and it
never reads Taskwarrior data. That last rule is a trap for direct callers: a
project that still has an unmigrated `tw-flow`/Taskwarrior silo must run
`jacazul-flow migrate taskwarrior` before the first `init`, because an empty
native database blocks that migration. The `jacazul` launcher checks the silo
and migrates it before running any engine command that opens storage,
including `init`, so the trap only applies when the engine is called directly.

Embedding callers use `flow.Init(ctx, Env)` instead of running `init` through
`flow.Run`. It shares the command's implementation, prints nothing, and returns
an `InitResult` with `Path`, `LegacyPath` (set only when `Moved`), `Moved`,
`Created`, `Upgraded`, and the schema versions `From` and `To`; the database is
current when neither `Created` nor `Upgraded` is set. A newer schema and a
legacy/current database conflict match `flow.ErrSchemaNewer` and
`flow.ErrDatabaseConflict` with `errors.Is`, and their messages keep the same
`ACTION:` the command prints. `InitResult.Origin` is set when the database was
created by `flow.MigrateTaskwarrior`, carrying the origin the caller declared
and the migration time; see the library migration section of
[migration.md](migration.md).

### Schema upgrades

Commands that open the native SQLite database check the embedded Goose schema
before running. Fresh databases and databases already at the supported version
stay silent. An existing older database reports the transition, for example
`Schema upgrade required: v15 -> v16`, then applies the pending migrations
automatically. A database newer than the binary is rejected with an `ACTION:`
to upgrade the engine. There is no separate schema `migrate up` command.

Migration 2 retains its Goose version: databases with version 2 already
applied do not run it again. Pre-Goose v2/v3 databases that already have the
lifecycle columns are not adopted automatically. Back up the database and
use a release that still supports pre-Goose v2/v3 adoption before upgrading.
The migration's `Down` leaves the lifecycle columns and their data in place;
it does not restore the v1 schema.

### Session list report

`jacazul-flow session list` renders the current state of every session of the
project as a compact text table:

```text
SESSION    SCOPE   PLAN                TASK      AGE  STATUS  HANDOFF
* current  ind     session-list-table  373e0c61  0s   active  pending
  agent-b  global  parity              57c3fc80  4m   active  -
```

The current session is prefixed with `*`. `SCOPE` is `global` for a session in
the project's shared focus and `ind` for one with its own focus (see "Smart
focus" below). `PLAN` is the initiative name and `TASK` the UUID of the task
focused in the scope the session reads, so a global session shows the global
focus; missing anchors are shown as `-`. `STATUS` is `active` below two
hours, `idle` below eight hours, and `orphan` after eight hours. `HANDOFF` is
the state of the session's handoff in its current scope: `pending` until
`session ack` records the acknowledgement, then `acknowledged`; `-` when there
is none. The report is project-scoped and never lists sessions from another
project.

A session appears once it writes the focus, runs `onboard`, or runs
`session dump`, `finalize`, `resume` or `ack`; read-only commands such as
`status`, `ponder` and `focus show` never register it. Logically purged
sessions are hidden from the default list; `--all` includes them with
`STATUS` `purged`, so their last state stays visible.

Structured formats preserve the existing session identity fields and add
`scope`, `state`, `plan`, `task`, and `handoff` fields:

```bash
jacazul-flow session list --all
jacazul-flow session list --format json
```

### Smart focus: global and independent scopes

A session stays in the scope it entered, and flow tracks that scope for every
session. A session starts in the project's global focus, shared by every
session in it:

- `focus <initiative>`, `focus plan`, `focus ini`, `focus task`, `focus pop`,
  `focus clear` and `focus interest` write the global focus, and every session
  in the global focus reads the change;
- `focus ind plan <initiative>`, `focus ind task <uuid>` and
  `focus ind <initiative>` are the only way out: they create the session's
  independent focus, and from then on every focus command of that session,
  with or without `ind`, writes its own focus;
- `focus back` is the only way back. A session already in the global focus is
  refused with an `ACTION:` pointing at `focus ind`.

A session reads its own focus when it is independent, else the global focus. A change to the global focus drops the cached output of every
session of the project that reads it; independent sessions and other projects
keep their cache.

Handoffs are keyed by session and scope: each session has its own global
handoff and its own independent handoff, and never reads another session's.
`session dump`, `session finalize`, `session resume`, `session ack`,
`session dumps` and `onboard` act on the handoff of the session's current
scope; the dump header records it as `**Scope:** global` or `**Scope:** ind`,
and `session dumps --all` lists the scope of every dump. The pending-dump
guard applies per session and scope, so a session may hold a pending global
handoff and a pending independent one. `session list` and `session purge`
keep their project-wide view.

### Leaving an independent focus

`jacazul-flow focus back` drops the current session's independent focus and its
cached output and moves the session to the global focus; `session list` shows
it with `SCOPE` `global`. Like removing the legacy `focus-<session>.json` file,
it keeps the session's handoff notes and dumps: `session resume` now reads the
session's global handoff, and its independent handoff is delivered again after
the next `focus ind`. Only `session purge --hard --confirm` deletes session
history.

### Session dump history

`session dumps` lists the current session's dump sequence without loading
payloads. Each row includes the creation time, lifecycle status, short dump ID,
and focus summary. Statuses are `draft`, `pending`, and `acknowledged`:

```bash
jacazul-flow session dumps
jacazul-flow session dumps --all
```

The default view is session-scoped. `--all` adds the session ID and exposes
history, including logically purged sessions, until an explicit hard purge
removes their records. Logical purge preserves session dumps and notes:

```bash
jacazul-flow session purge
jacazul-flow session purge --hard
jacazul-flow session purge --hard --confirm
```

The default purge changes only the session state: it marks orphan sessions as
purged and hides them from normal session views. A purged session never acts
again: its focus and handoff writes, `focus back`, `onboard` and `session`
handoff commands are refused with an `ACTION:` to use a new session ID, while
`session list --all` and `session dumps --all` keep showing what it did. Only `--hard --confirm` physically deletes an already-purged
orphan session and its dumps, notes, and cache. It never targets the current or
global session.

## Initiative and task metadata

Initiatives keep contract metadata separate from task lifecycle and annotations.
Set the first-class goal with:

```bash
jacazul-flow goal parity "Ship deterministic workflow parity"
```

`plans`, `ponder`, and structured reports render the goal and the persisted
metadata collections.

Native initiative names and task titles are required and limited in Unicode
characters:

| Length | Result |
|---|---|
| up to 79 | accepted quietly; a task title aims for 50 to 79, and a shorter clear one is fine |
| 80 to 120 | allowed but avoid it: `plan`, `amend`, and `rename` print a `WARNING` with an `ACTION:` |
| over 120 | rejected with an `ACTION:`; that title or name is not written |

Remaining context belongs in an annotation (`note`) for a task and in `goal`
for an initiative, whose name is a short kebab-case group. The limit applies
when a title is written: an initiative that already has a longer name still
accepts tasks and can be renamed to a valid one.

Legacy migration extracts a leading `[MODE]` before validation. A migrated title
longer than 120 characters keeps its complete cleaned source in metadata,
uses the first 50 characters plus `FIXME: <truncated:50>` as its title, and
emits a retention warning. Native create and amend operations never truncate a
title silently.

### Task tags

Task tags follow Taskwarrior's stored-tag model. A task may have any number of
one-word stored tags; tags are preserved in native storage, shown in text and
structured task reports, and can be filtered with `+tag` and `-tag` predicates:

```bash
jacazul-flow status +research -legacy
jacazul-flow next parity +urgent
jacazul-flow amend 57c3fc80 +urgent -legacy
```

In filters, `+tag` requires a tag and `-tag` excludes it. In `amend`, `+tag`
adds a tag and `-tag` removes one. Multiple predicates combine with `AND`.
The native store keeps tags in a relational `task_tags` table, so repeated
imports and repeated additions do not create duplicates.

Each tag filter caches its report under its own key. A write to a task
invalidates the status report of its initiative under every filter, so
`status <initiative> +tag` never answers `[cached]` after a change to that
initiative; the cached status of other initiatives is kept.

Taskwarrior virtual tags such as `BLOCKED`, `READY`, `ACTIVE`, and `TAGGED` are
not stored tags and are never persisted as rows. When a virtual predicate has a
native equivalent, flow evaluates it from workflow state instead. The legacy
`DISCARDED` marker is a migration compatibility signal for the native
`disposition=discarded` state, not a native task tag.

## Root help taxonomy

The root help exposes canonical commands once in this fixed order:

### Start and organize work

- `init`: create or upgrade the project database;
- `plan`: create an initiative and chained tasks, all of them or nothing when
  one is invalid;
- `organize`: reorder pending tasks within an initiative;
- `roadmap`: manage strategic phases;
- `rename`: rename an initiative, including in every session's plans of
  interest; the new name follows the title limits;
- `backlog`: pause an initiative; it stays paused until `activate`, even when
  its tasks change;
- `activate`: restore a backlog initiative, as completed when all of its tasks
  are.

Outside the backlog the initiative status follows its tasks: completed when all
of them are, active again when one is reopened or added.

### Examine workflow state

- `help`: show the agent workflow briefing;
- `skill`: render the canonical jacazul-flow agent skill;
- `status`: inspect project task state;
- `info`: inspect resolved runtime defaults without opening storage;
- `ponder`: render the project dashboard;
- `plans`: list initiative summaries with UUID references (short by default);
- `next`: list ready tasks;
- `tree`: inspect dependency markers (see [Readiness](#readiness));
- `history`: inspect task or initiative history by explicit scope;
- `active`, `blocked`, `overdue`: inspect derived task views.

### Work on the current task

- `focus`: inspect or switch the current anchor;
- `execute`: start ready work;
- `outcome`: record the completion result;
- `done`: complete a task after its outcome;
- `handoff`: transfer execution context;
- `reopen`: return completed work to pending;
- `discard`: close a task without completing it, with an audit outcome.

### Change and reprioritize work

- `amend`: update task description, ticket metadata, or tags; a new description
  follows the title limits. It applies every change or none, and rejects an
  unknown field such as `decription=`;
- `urgent`: raise priority; urgency is derived from task state;
- `block`: add a dependency; repeating an existing one changes nothing and
  succeeds;
- `unblock`: remove a dependency;
- `wait`: postpone readiness until a date.

#### Readiness

Every report classifies a pending task with the same rule, over all tasks of
the project:

| Marker | Meaning | `next` | `blocked` | `execute` |
|---|---|---|---|---|
| `READY` | nothing holds it back | listed | no | starts it |
| `WAITING` | only a future `wait` date holds it back | no | no | starts it |
| `BLOCKED` | a dependency is unfinished, in any initiative | no | listed | refuses it |

### Preserve and maintain context

- `session`: inspect or resume session state;
- `note`: add or delete structured context;
- `notes`: list annotations;
- `context`: inspect direct and inherited context;
- `ticket`: link external ticket metadata.

### Maintain derived workflow state

- `cache`: inspect or clear derived output cache.

### Prepare and integrate changes

- `commit`: draft a conventional commit without staging or committing files.

### Migrate legacy state

- `migrate`: migrate an existing `tw-flow`/Taskwarrior workflow into native flow; green-field projects should not run it. By default it runs `task` directly, `--task-binary` selects the executable, `--legacy-map` applies explicit prefix mappings, and `--source` accepts an offline snapshot.

## Compatibility aliases

Aliases remain routable for existing agents but are hidden from the root
canonical list:

| Alias | Canonical command |
|---|---|
| `initiative`, `ini` | `plan` |
| `inis`, `initiatives` | `plans` |
| `ship` | `roadmap ship` |

Detailed help remains available for aliases:

```bash
jacazul-flow help ini
jacazul-flow help initiatives
jacazul-flow help ship
```

## History references

History requires an explicit subject scope:

```bash
jacazul-flow history task <task-reference>
jacazul-flow history initiative <initiative-reference>
jacazul-flow history ini <initiative-reference>
jacazul-flow history plan <initiative-reference>
```

Task references accept a full or unambiguous short UUID. They are read as a
literal prefix, without wildcards, and only match tasks of the selected
project, even when several projects share one `--database-path`.

Initiative references accept an exact name, a full ID, or an unambiguous ID
prefix of at least eight characters. The `initiative`, `ini`, and `plan` forms
are equivalent. Initiative listings expose the short reference for follow-up
commands:

```text
PROJECT: example
INITIATIVES:
- [ACTIVE] parity [id:91b2c3d4] pending:2 active:0 completed:0 blocked:1
```

A bare `jacazul-flow history <reference>` is rejected with an `ACTION:`
prompt; the CLI never guesses whether the reference identifies a task or
initiative. Unknown and ambiguous references also return actionable errors.
History reads only the selected project database and does not mutate workflow
state.

## Organize pending tasks

Organization is explicit and scoped to one initiative:

```bash
jacazul-flow organize order <initiative-reference> <task-reference> <task-reference> [...]
jacazul-flow organize first <initiative-reference> <task-reference>
jacazul-flow organize after <initiative-reference> <task-reference> <anchor-reference>
jacazul-flow organize block <initiative-reference> <task-reference> <task-reference> [...] --first
jacazul-flow organize block <initiative-reference> <task-reference> <task-reference> [...] --after <anchor-reference>
```

Initiative references accept an exact name, full ID, or unambiguous short ID.
Task references accept a full or unambiguous short UUID. Every task reference
must resolve inside the selected initiative and project.

`order` permutes only the slots occupied by the named pending tasks, so omitted
tasks do not move. `first`, `after`, and `block` explicitly move one task or an
ordered block while preserving the relative order of all omitted pending tasks.
For example, after tasks `One` and `Two` are completed:

```bash
jacazul-flow organize order parity 6f6f6f6f 4f4f4f4f 5f5f5f5f 3f3f3f3f
jacazul-flow organize first parity 5f5f5f5f
jacazul-flow organize after parity 3f3f3f3f 5f5f5f5f
jacazul-flow organize block parity 6f6f6f6f 4f4f4f4f --after 5f5f5f5f
```

Only pending tasks can be moved or used as anchors. Completed and active tasks,
duplicate references, ambiguous UUIDs, and cross-project or cross-initiative
references fail with `ACTION:` guidance. Blocked pending tasks may be reordered,
but ordering never changes dependencies, completion state, wait dates, or
readiness. Run `jacazul-flow next <initiative>` after organizing to identify the
actual executable task.

## Recommended navigation loop

Use the smallest command that answers the current workflow question:

```text
orient → inspect → focus → execute → outcome → done → next focus
```

Typical sequence:

```bash
jacazul-flow status
jacazul-flow next <initiative>
jacazul-flow focus task <uuid>
jacazul-flow execute <uuid>
jacazul-flow outcome <uuid> "Describe the result"
jacazul-flow done <uuid>
jacazul-flow focus plan <initiative>
```

Do not execute a blocked task. `pending` is not equivalent to `ready`; native
readiness is determined from dependency state and wait dates.

## Output and error contract

Successful state changes go to stdout. Errors include an `ACTION:` prompt that
explains the next valid command. Healthy report commands may be quiet when no
state changed, while explicit report commands such as `status`, `ponder`, and
`cache info` render their state.

Report commands (`status`, `ponder`, `plans`, `tree`, `next`, `active`,
`blocked`, `overdue`, `history`, `context`, `notes`, `focus`, `session list`,
`roadmap show`, `cache info` and `onboard`) take `--format text|json|jsonl|xml`.
`text` is the default; `JACAZUL_FLOW_FORMAT` sets another default for
standalone `jacazul-flow`. Commands that change state take no `--format`. The
envelope, the record fields and the cache signal are specified in
[Output formats](output-formats.md).

```bash
jacazul-flow status --format json
jacazul-flow next --format jsonl
JACAZUL_FLOW_FORMAT=xml jacazul-flow plans
```

The full UUID is the identity of a task, and every command accepts it or an
unambiguous prefix. Text output shows the short form, the first eight
characters, unless `--uuid-display=full` asks for the full one. The option
wins over `JACAZUL_FLOW_UUID_DISPLAY`, or over `Env.UUIDDisplay` when another
program embeds flow. With any other value, a command that reads tasks fails
before it changes anything; `help`, `skill`, `info`, `init` and `migrate` do
not use the setting and still run.

The setting changes only what text output shows. Structured formats keep the
full `id` and the short `short_id`, and a new session dump always stores the
full task UUID, so its restore command cannot become ambiguous. `session dump`
prints the text it saved, so it shows full task UUIDs even when the setting is
`short`. A cached text report is rendered again after the setting changes.

The root help is a navigation map; command-specific help is the detailed
operational contract.

### Task titles

Every text output that shows a task renders it like the reference `tw-flow`,
with the interaction mode beside the description: `plan`, `status` and its
views, `next`, `tree`, `focus`, the ready task after `done`, `onboard`,
`context` with its inherited context, and the session dump.

```text
Created task 580c3657: [DESIGN] Close the parity contract
- [d92b07a5] [EXECUTE] Render the dashboard
```

A task without a stored mode keeps its description as written, including a
legacy prefix the importer did not recognize, such as `[TRIAGE]`. The ponder
readout keeps the reference dashboard shape: a MODE column and the bare
description.

The legacy `[PLAN]` prefix is read as `DESIGN`. The importer stores the task
with mode `DESIGN` and strips the prefix, a `PLAN|...` task spec creates a
`DESIGN` task, and the ponder MODE column shows `DESIGN` for a description that
still starts with `[PLAN]`. Structured formats keep `mode` and `description` as separate
fields.
