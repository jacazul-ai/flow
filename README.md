# flow

`flow` is the Jacazul workflow engine.

This project is the Go-native migration of the current `tw-flow` workflow tooling used by [jacazul/launcher](https://github.com/jacazul-ai/launcher).

The goal is not to wrap Taskwarrior forever. The goal is to move the useful workflow semantics into a Go implementation that can serve Jacazul agents with a sharper, more portable, and more controllable flow engine.

## Names

The engine answers to four names, one per layer:

| Name | Layer |
|---|---|
| `github.com/jacazul-ai/flow` | Go module |
| `flow` | public Go package: `flow.Run` runs commands; `flow.Init` and `flow.MigrateTaskwarrior` settle storage |
| `jacazul-flow` | binary built from `cmd/jacazul-flow`, and the command agents run |
| `jacazul flow` | the same engine embedded in the Go `jacazul` launcher |

`jacazul-flow` is the command form that the generated agent skill, the help, and
this documentation teach. The script-based launcher is to use that binary as
its workflow engine. The Go `jacazul` launcher imports the same engine as a
library and exposes it as `jacazul flow`.

### Naming history

The engine was almost called something else. The candidates and why they lost:

- **rastro** (pt-br for *trace*) was chosen first, then dropped. Registries
  were clear, but Rastro AI (`rastro.ai`, `rastro-mcp` for Claude and Codex) is
  an established brand in the same AI-agent niche, and two small GitHub CLIs
  already ship a `rastro` binary.
- **lastro** (pt-br for *ballast*) was rejected twice over: `loonix/lastro` is
  a Go CLI for signed AI-agent and CI receipts built on the same Portuguese pun
  in the same niche, and Lastro is a funded Brazilian AI startup.
- **sulco** (pt-br for *furrow*) screened clean and was superseded when the
  engine stopped being distributed under a name of its own.
- **plan** was rejected as the subcommand: it collides with the engine's own
  `plan` verb and is too narrow for focus, sessions, handoff, and context.

No trademark search was performed at INPI or CIPO; the naming decision rests on
registry and brand-collision research only.

The RASTRO acronyms survive as livestream lore, not as product names:

- Record of AI State, Tasks, Research & Outcomes
- Relentless AI Stalker of Tasks, Regrets & Outcomes

## Why this exists

Today, `jacazul/launcher` relies on shell-based Taskwarrior helpers such as:

- `taskp`
- `tw-flow`
- `tw-flow ponder`
- session focus/context helpers
- structured task annotations
- per-project Taskwarrior databases

Those tools work, but they are split across shell scripts, Taskwarrior behavior, local conventions, and agent instructions.

`flow` exists to consolidate that behavior into a Go project.

## Migration scope

The first migration target is the Taskwarrior workflow skill currently living in:

```text
~/source/jacazul-ai/launcher/master/skills/taskwarrior-expert
```

The migration scope includes:

- one native SQLite database per canonical `PROJECT_ID`
- a driver owned by `flow`, with SQL and migrations kept behind one store
- per-project database isolation
- plan/initiative creation
- task focus and anchor management
- task execution modes such as `DESIGN`, `INVESTIGATE`, `GUIDE`, `EXECUTE`, `TEST`, `DEBUG`, and `REVIEW`
- structured annotations such as `DECISION`, `RESEARCH`, `BLOCKED`, `LESSON`, `OUTCOME`, and `HANDOFF`
- project dashboard/status views currently handled by `tw-flow ponder` and `tw-flow status`
- session handoff and resume context
- UUID-first task references
- output caching for repeated status/dashboard calls

Long-term, `flow` should implement the Taskwarrior-like behavior needed by Jacazul workflows directly in Go. Taskwarrior compatibility is a design constraint, not the final architecture. The one-time migration boundary may invoke the `task` executable directly to read legacy data from an existing `tw-flow` workflow; launchers can pass its resolved path through `--task-binary` or `flow.Env.TaskBinary`, and operators can provide an explicit `--legacy-map` for reviewed historical prefixes. Green-field projects start directly with native `flow`; normal `jacazul-flow` runtime never depends on Taskwarrior.

The local engine should also be designed so it can connect to a centralized server in the future. That server would orchestrate tasks, context, session state, and agent workflow coordination across machines or agents when needed.

## Documentation

- [Vision](docs/VISION.md): mission, operational memory, and team direction.
- [Architecture](docs/ARCHITECTURE.md): distribution model, the `flow.Run`
  boundary, runtime layers, persistence, and future team orchestration.
- [Feature parity](docs/feature-parity.md): reference contracts, test audit,
  implementation backlog, and parity completion criteria.
- [Migration](docs/migration.md): Taskwarrior mapping, safety, idempotency,
  verification, cutover, and rollback.
- [CLI navigation](docs/cli.md): intent-first help taxonomy, aliases, and
  workflow navigation examples.
- [Output formats](docs/output-formats.md): the text, JSON, JSONL and XML
  contracts, how a format is selected, and which commands offer one.
- [Characterization tests](docs/characterization-tests.md): the pin-first
  method for refactoring existing behavior.
- [Dates and timestamps](docs/dates.md): UTC storage, text ordering, local
  display, and the Taskwarrior date model.
- [SQLite driver benchmark](docs/sqlite-driver-benchmark.md): pure-Go versus
  cgo driver cost per command, and why the query pattern matters more.
- [Silos](docs/silo.md): generated workflow data for tests, benchmarks and
  inspection, and the `jczl-silo` development tool.
- [Task history](docs/task-history.md): native events, TaskChampion extraction,
  import rules, and verification contracts.
- [Distributed context](docs/DISTRIBUTED-CONTEXT.md): the target multi-agent
  context model, event log, and connector boundaries.
- [Agent workflow reference](docs/AGENT-WORKFLOW-REFERENCE.md): the evidence
  boundary for parity tests against `tw-flow`.
- [Contributing](CONTRIBUTING.md): checks to run, and what maintainers need from
  a pull request.
- [Release notes](docs/release-notes.md): the template every release uses, and
  how to collect its tickets.

## Consumer project

The primary consumer will be:

<https://github.com/jacazul-ai/launcher>

`jacazul/launcher` is expected to use `flow` as the underlying flow/task engine for agent workflow state, project context, and session navigation.

## CLI design direction

The CLI follows a Git-like command model:

```text
jacazul-flow <command> [<args>]
```

The global layer parses global options and dispatches to a command. After dispatch, the command owns its arguments.

Examples of the intended shape:

```text
jacazul-flow help
jacazul-flow help <command>
jacazul-flow skill
jacazul-flow plan <name> ...
jacazul-flow focus task <uuid>
jacazul-flow status
jacazul-flow ponder
```

The command registry should become the source of truth for command metadata, routing, and help rendering. The parser is an implementation detail; it should not dictate the user experience.

Agent-facing help is an operational briefing, not a short usage line:

```text
jacazul-flow help
jacazul-flow help plan
```

Help explains the workflow role, prerequisites, dependency effects, state
transitions, output, actionable errors, examples, and the next valid command.
`jacazul-flow skill` renders the canonical `jacazul-flow` agent skill from the
same command metadata and workflow catalogs, always with the `jacazul-flow`
command form; `--out <dir>` writes its full reference tree. Errors follow the
`Error as Prompt` contract and include an `ACTION:` whenever the agent needs
to recover.

## Local storage direction

`flow` owns the database driver and opens one SQLite database per project.
All project workflow state lives under:

```text
$JACAZUL_HOME/flow/<PROJECT_ID>/flow.sqlite3
```

The database contains initiatives, tasks, dependencies, annotations, focus,
sessions, cache, and roadmap state. All SQL and the embedded Goose migrations
stay inside `internal/storage/sqlite`; no command touches database files
directly. Commands that open SQLite check the embedded schema first: fresh and
current databases stay silent, older databases announce and apply pending
migrations, and newer databases fail with actionable guidance. The database is
created lazily by the first command that needs it; `jacazul-flow init
[--verbose]` creates or upgrades it on demand without writing workflow state,
so a launcher can settle storage before any workflow command runs. That
explicit SQL is the storage layer; moving it onto
[`sqlok`](https://github.com/candango/sqlok) is out of scope, see
[Architecture](docs/ARCHITECTURE.md#sql-layer).

Pre-Goose v2/v3 databases with task lifecycle columns are not adopted
automatically. Keep a backup and open the database with a release that still
adopts those schemas before upgrading to this release. See
[Schema upgrades](docs/cli.md#schema-upgrades).

## Runtime defaults

The strong runtime defaults are implemented in the `flow-strong-defaults`
initiative. The canonical contract, project/worktree resolution, launcher
inputs, legacy-name migration table, and explicit configuration deferral are
maintained in [Runtime Defaults](docs/runtime-defaults.md).

At a glance, the current canonical names are:

| Legacy runtime name | Canonical runtime name |
|---|---|
| `PROJECT_ID` | `JACAZUL_PROJECT` |
| `JACAZUL_SESSION_ID` | `JACAZUL_SESSION` |
| `--project-id` | `--project` |
| `--session-id` | `--session` |

The persisted configuration layer is a separate feature tracked in
[`flow-config-layer` / GitHub #18](https://github.com/jacazul-ai/flow/issues/18).

## Task lifecycle

Tasks inside an initiative form a dependency chain. A blocked task cannot be
started until its dependency is complete:

```bash
jacazul-flow plan parity "Define schema" "Implement store"
jacazul-flow execute <first-uuid>
jacazul-flow outcome <first-uuid> "Schema defined"
jacazul-flow done <first-uuid>
```

Keep task titles and initiative names short: long ones are warned about, then
rejected. [docs/cli.md](docs/cli.md) has the limits and where the remaining
context goes.

`done` requires an `OUTCOME` and reports the next task released by the chain.
Use `jacazul-flow help <command>` for prerequisites, side effects, recovery actions,
and the next valid command.

## Focus and session switching

Focus is stored per project. Sessions share the project's global focus until
one anchors an independent focus with `focus ind`; `focus back` returns it to
the global focus. The task stack makes switching work safe without losing the
initiative anchor:

```bash
jacazul-flow focus plan parity
jacazul-flow focus task <uuid>
jacazul-flow focus pop
jacazul-flow focus clear
jacazul-flow session list
jacazul-flow session dump
jacazul-flow session finalize <dump-id> --actions "Run the next command"
jacazul-flow session dumps --all
```

`session dump` creates an append-only draft with fixed Focus, References,
Actions, and Notes sections. Finalization requires Actions; resume/onboard
records native delivery, while `session ack` explicitly releases the next
sequence. `session purge` preserves history logically; only
`session purge --hard --confirm` deletes already-purged orphan history.

Use `JACAZUL_SESSION` with `focus ind` to isolate one agent session's focus
from another while they share the same project database; without `focus ind`,
the sessions share one focus. Handoffs stay per session and scope, and
`session list` shows where each session is. See "Smart focus" in
[docs/cli.md](docs/cli.md).

## Structured reports

Text shows short UUIDs by default. Use `--uuid-display=full` or set
`JACAZUL_FLOW_UUID_DISPLAY=full` to see full ones; the option wins over the
variable. Only the text output changes: every command accepts both forms, and
structured reports and stored data stay the same.

Report commands render `text` by default and accept `--format json`,
`--format jsonl` or `--format xml` for a program or an agent that parses the
result. `JACAZUL_FLOW_FORMAT` sets the default for standalone `jacazul-flow`;
embedding callers pass `flow.Env.Format` instead. A cached report keeps its
records and says so in `meta.cached`:

```bash
jacazul-flow status --format json
```

[Output formats](docs/output-formats.md) is the contract: envelope, records,
cache signal, and which commands offer a format.

## Future server orchestration

The first versions can operate locally, but the design should not block a future centralized coordination layer.

Future server-backed orchestration may include:

- syncing tasks and context across environments
- sharing focused session state between agents
- coordinating task ownership and workflow transitions
- storing long-lived context outside a single machine
- exposing APIs for `jacazul/launcher` and other Jacazul tools

The local CLI should therefore keep clean boundaries between command routing, workflow logic, persistence, and context transport.

## Design principles to preserve

### Error as Prompt

Errors are operational signals. When a command fails, the error output should guide the next action instead of being treated as noise.

A good error should answer:

- what failed
- why it failed, when known
- what action should be taken next

### Prompt as Ad

Operational banners, tips, warnings, and instructions are part of the interface contract. If the tool prints guidance, agents should treat it as mandatory context, not decoration.

This applies to output such as:

- focus guidance
- cache messages
- warning banners
- action hints
- mode restrictions

### Context Cache

Repeated status and dashboard commands should be cache-aware.

The existing behavior to preserve:

- unchanged output may return a short cached signal
- the cached signal means the previous full output still applies
- force refresh should exist, but should not be the default
- session-scoped cache should avoid cross-session context leaks

## Building and testing

```bash
make          # list the available targets
make test     # go clean -testcache && go test -race -v ./...
make vet      # go vet ./...
make check    # gofmt -l and go mod tidy -diff, changes nothing
make skill    # render the agent skill into SKILLS/jacazul-flow
make build    # CGO_ENABLED=0 go build -o bin/jacazul-flow ./cmd/jacazul-flow
```

`make test` always runs with the race detector and without the test cache.

Tests run against temporary directories and fake executables only. They never
touch a real `JACAZUL_HOME`, a real workflow database, or the network.

To install the standalone executable without cloning:

```bash
go install github.com/jacazul-ai/flow/cmd/jacazul-flow@latest
```

## Current status

The engine runs. The command model, the per-project SQLite store with its
embedded migrations, the Taskwarrior snapshot importer, and the `flow.Run`
boundary that lets jacazul embed the engine are all implemented and covered by
contract tests.

The current phase is feature parity with `tw-flow`. Work is focused on:

- keeping the audited reference behavior under contract tests; the
  behaviors left out on purpose are listed under
  [Deliberate incompatibilities](docs/feature-parity.md#deliberate-incompatibilities)
- plugging `flow.Run` into `jacazul/launcher`
- preparing the Taskwarrior cutover

Server coordination and live sync are designed but deliberately not
implemented; see [Architecture](docs/ARCHITECTURE.md) and
[Distributed context](docs/DISTRIBUTED-CONTEXT.md).

## License

MIT. See [LICENSE](LICENSE).
