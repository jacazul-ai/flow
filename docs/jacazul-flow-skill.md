# jacazul-flow Skill

## Purpose

`jacazul-flow` is the canonical agent skill for the native workflow engine. It
replaces the legacy `taskwarrior-expert` skill from `jacazul/launcher`, which
remains behavioral reference material only. This document records how the
skill is generated, the guarantees its tests provide, the decisions behind
it, and the known gaps. It is tracked by
[GitHub #26](https://github.com/jacazul-ai/flow/issues/26).

## Ownership

`jacazul-flow skill` is flow's own hatch: it forges the `jacazul-flow` tree from
the engine's code. The tree is the same for every client.

- `flow` owns the skill content: workflow-domain agent rules such as
  onboarding, the work loop, task authoring, annotations, focus, sessions,
  reports, cache, and errors.
- The launcher installs the tree and keeps personas, client prompts,
  environment approval modes, Git, and routing. It never rewrites the skill.

## Layout

```text
SKILL.md                  hub: onboard, orient (focus, status, ponder),
                          the work loop, rules, help, routing table
references/
|-- initiatives.md        plan/ini, create, contract, backlog, organize
|-- tasks.md              task spec, modes, readiness, lifecycle
|-- focus.md              anchor, stack, independent focus, re-anchor
|-- sessions.md           onboard, handoffs, session state
|-- context.md            annotation kinds, inherited context, tickets
|-- reports.md            status, ponder, other reports, cache, errors
|-- runtime.md            project, home, session identity
\-- commands.md           index of every command by topic
```

The skill explains that text UUIDs are short by default (full with
`--uuid-display=full`), while saved session dump references remain full
and structured UUID fields are unchanged.

The hub stays short: it is what every session needs. Each reference starts
with an `Owner of:` line and ends with its commands table and a pointer to
`jacazul-flow help <command>`, which remains the live authority for syntax.

## Usage

```bash
jacazul-flow skill                  # print the SKILL.md hub
jacazul-flow skill --out <dir>      # write the whole tree below <dir>
```

`--out` replaces the generated files, removes reference files the skill no
longer produces, and leaves every other file alone, such as hand-written
evals. The command never opens workflow storage. Rendered text uses only the
`jacazul-flow` command form, as the registry and the help do.

## Sources

Templates live in `internal/cli/templates/jacazul-flow/` and render through
Pongo2. Prose explains concepts; facts come from code:

| Fact | Source |
|---|---|
| commands, summaries, aliases | the command registry |
| which reference explains a command | the `topic` of its help entry |
| task modes | `task.TaskModes` |
| annotation kinds and aliases | `task.AnnotationKinds` |
| title limits | `task.TitleTargetLength`, `task.TitleWarningLength`, `task.TitleMaxLength` |
| due date forms | `dueDateKeywords` and `dueDateLayout` in `internal/cli/plan.go` |
| runtime flags, variables, defaults | `config.AppOptions` tags and the `config` constants |

Guidance text for each mode and each annotation kind lives in
`internal/cli/skill.go`, keyed by the catalog entry.

## Guarantees

Rendering fails, with an `ACTION:`, when:

- a visible command has no topic, or its topic has no reference;
- a task mode or an annotation kind has no guidance.

The tests verify that:

- the hub starts with the skill frontmatter and covers onboard, focus,
  status, ponder, and help;
- every hub link resolves and every reference is routed from the hub;
- every visible command appears in its topic's reference and in the index;
- every mode, annotation kind and alias, title limit, due form, and runtime
  name appears in the reference that owns it;
- every command uses `jacazul-flow`, and no file exposes `jacazul flow`, `TODO`,
  or template syntax;
- schema upgrades are silent when unnecessary, announced before automatic
  application when pending, and rejected when the database is newer;
- `--out` writes a deterministic tree, drops stale references, and keeps
  unrelated files;
- **every `bash` block runs** on a fresh isolated project through `flow.Run`.
  `<first-uuid>` and `<second-uuid>` bind to the tasks the block's `plan`
  creates. An example the engine rejects fails the build.

Each rule was mutation-checked: an argument-less `focus ind`, an invalid due
keyword, a broken hub link, a mode or kind without guidance, a command
without a topic, disabled stale cleanup, and dropped aliases all fail the
suite.

There is no golden file:
[characterization-tests.md](characterization-tests.md) reserves goldens for
refactors of existing behavior. Prose changes are reviewed in the template
diff.

## Decisions

1. The skill is a complete operating contract with a lean hub. Syntax is
   delegated to `help`; the skill never duplicates the registry's
   prerequisites, effects, and examples.
2. Onboarding is deterministic: `jacazul-flow onboard` renders the pending
   session handoff, focus, context, and status or ponder, records native dump
   delivery without acknowledging it, and never starts work. Native dumps use
   fixed Focus, References, Actions, and Notes sections; explicit `session ack`
   releases the next dump.
3. Schema lifecycle is deterministic: commands opening SQLite check the
   embedded Goose version, announce and apply pending upgrades for existing
   databases, stay silent for fresh/current databases, and reject newer schemas
   with actionable guidance. `runtime.md` teaches `init` as the explicit way to
   settle the database, and warns that it never reads Taskwarrior data.
4. After `done`, agents re-anchor only to a ready task in the same initiative,
   or clear the focus (see [focus-advance-i-d.md](focus-advance-i-d.md)).
5. The skill is honest about unimplemented behavior. Gaps are tracked as
   non-rendered Pongo2 comment blocks marked `TODO(#26)`.
6. The command stays named `skill` so it is not confused with the launcher's
   `jacazul-hatch`.
7. Taskwarrior is a migration-time compatibility source only for existing
   `tw-flow` projects: the default migration preflights and invokes `task`
   directly, accepts an explicit binary and optional legacy prefix map from the
   launcher, and keeps green-field flow commands native.
8. Focus is smart about scope (#35): a session stays where it entered and
   flow tracks the scope of every session (schema v17). A session shares the
   project's global focus until `focus ind`, the only way out; `focus back`
   is the only way back. Handoffs are keyed by session and scope. `focus.md`
   teaches the rule and `sessions.md` its handoff and purge consequences; the
   skill contract test pins both.

The runtime reference distinguishes automatic Goose upgrades from
pre-Goose v2/v3 databases that need an intermediate release. The skill
contract test pins that distinction.

## Known gaps

### Metadata is modeled but not agent-writable

Initiative and task metadata (`internal/task/task.go`) is persisted and shown
in structured reports, but the CLI only writes the initiative goal through
`goal`; `amend` corrects only the description and ticket. Text `status` and
`context` show no task metadata except fixmes. Until the metadata commands
exist, the skill tells agents to record acceptance criteria as `AC`
annotations.

The write and read boundary belongs to the `[EXECUTE] Implement native flow
boundary required by skill and hatch` task:

- writable initiative fields: description, goal, scope, acceptance criteria,
  out of scope, risks, references, and fixmes;
- writable task fields: expected result, acceptance criteria, references, and
  fixmes;
- `context` and `status` render the task contract and an initiative contract
  summary before annotations;
- structured fields (contract approvals, relations, rejected paths) may follow
  in a second slice.

### Differences from taskwarrior-expert

| Legacy guidance | Native state | Direction |
|---|---|---|
| Plan spec tags such as `+research` | `parseTaskSpec` accepts the tag field and does not create stored task tags | The plan-spec tag field remains legacy-only; Taskwarrior stored tags are managed by migration and `amend +tag` |
| Mode `[PLAN]` | Read as `DESIGN` by the importer, task specs and the ponder MODE column | Covered in [cli.md](cli.md) |
| Mode `[PR-REVIEW]` | Not in the native mode catalog; the prefix stays in the description | Tracked as a new native mode with an awaiting-review state |
| `_archive` sub-projects | Native `backlog` and `activate` | Covered in `initiatives.md` |
| Priority H, M, L | `urgent` raises priority | Covered in `tasks.md` under the cool-down rule |
| `PROJECT_ID`, `TASKDATA`, `JACAZUL_SESSION_ID` | `JACAZUL_PROJECT`, `JACAZUL_HOME`, `JACAZUL_SESSION` | Covered in `runtime.md` and [runtime-defaults.md](runtime-defaults.md) |
| Focus pre-seed through `JACAZUL_FOCUS_PLAN` and `JACAZUL_FOCUS_TASK` | Not a flow concern | Remains in the launcher bootstrap |
| Hierarchical project names with `:` | Initiatives are first-class objects | Dropped |

### Engine findings from writing the scenarios

The findings recorded here (a raw SQLite error on a repeated `block`, and an
invalid due date error that omitted `yesterday`) are fixed: a repeated `block`
is an idempotent no-op, and the due date error names every accepted form.

## Next steps

- Skill behavior evals beside the tree, outside the generated paths, so
  `--out` keeps them. Initial scenarios: closing without an outcome, a
  blocked next task after `done`, onboard then stop, `jacazul-flow` instead
  of `jacazul flow`, and a plan spec with a tag.
- The native `PR-REVIEW` mode and its awaiting-review state.
