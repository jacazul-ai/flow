# Tasks

Owner of: task specs, modes, readiness, and the task lifecycle.

A task belongs to one initiative and keeps a full UUID as its identity. Text defaults to short UUIDs; use `--uuid-display=full` or `JACAZUL_FLOW_UUID_DISPLAY=full` for full display without changing reference resolution. Short
UUIDs are presentation references and must be unambiguous. Never use a list position as a task reference: positions change as tasks are added, completed, or reordered. A reference only
matches tasks of the selected project; there are no wildcards.

## Spec

`plan` takes one spec per task:

```text
MODE|title|tag|due
```

- `MODE` is optional and sets what the agent may do (below).
- The title is concise and action-oriented: aim for 50 to 79
  characters. A shorter title is fine when it is already clear; never pad it.
- Above 79 and up to 120 characters a title is allowed but should
  be avoided: flow prints a `WARNING`, so shorten it with `amend`. Over
  120 it is rejected.
- Never truncate a title to make it fit: shorten it, then record the remaining
  context with `note` right after creating the task.
- The plan-spec tag field is accepted for legacy compatibility but is not the
  same as a stored Taskwarrior task tag; use `amend +tag` to manage stored tags.
- The due field accepts `YYYY-MM-DD`, `yesterday`, `today`, `tomorrow`.

`plan` creates every task or none: when one spec is invalid, correct it and run
the same command again.

Keep urgency cool: no due date unless the operator asks or it is logically
mandatory, default priority, and raise priority with `urgent` only for the
immediate focus or a blocker, never while planning.

```bash
jczl-flow plan parity 'DESIGN|Define schema' 'EXECUTE|Implement store||tomorrow'
```

## Stored tags

Taskwarrior stored tags are one-word labels. A task may have any number of
stored tags, which flow preserves, displays, and filters with `+tag` and `-tag`.
Use `amend <uuid> +tag -tag` to add and remove stored tags. Taskwarrior
virtual tags such as `BLOCKED`, `READY`, `ACTIVE`, and `TAGGED` are derived
predicates and are not persisted as stored tags. The legacy `DISCARDED` marker
maps to native `disposition=discarded` instead of becoming a native tag.

## Modes

| Mode | The agent |
|---|---|
| `DESIGN` | architecture, trade-offs, contracts, and task breakdown; no direct edits |
| `SPIKE` | time-boxed research or a disposable proof of concept |
| `INVESTIGATE` | read-only code exploration and de-risking |
| `GUIDE` | the operator codes; the agent gives steps and suggested diffs |
| `EXECUTE` | the agent edits code, tests, and required documentation |
| `REFINE` | polish and incremental improvement with direct edits |
| `TEST` | verification; add or update tests in scope |
| `DEBUG` | root-cause analysis; propose the fix before applying it |
| `REVIEW` | audit and critique; edits only on explicit escalation |

Without a mode, do not assume `EXECUTE`: infer from the request and ask
before direct edits.

Outputs show the mode beside the task: `[DESIGN] Close the contract`. Read
it from there instead of asking for the mode of a listed task.

## Readiness

A pending task is `READY`, `BLOCKED`, or `WAITING`, and every report uses the
same rule over the whole project:

- `BLOCKED`: a dependency is unfinished, in this or another initiative.
  `execute` refuses it.
- `WAITING`: only a future wait date holds it back. It counts as neither ready
  nor blocked, and `execute` still starts it when you ask for it by UUID.
- `READY`: nothing holds it back.

Dependencies express order; do not hide ordering in prose.

- `next` lists the ready tasks of an initiative; `tree` shows the marker of
  every task.
- `block` adds a dependency and `unblock` removes it.
- `wait` postpones a task until a date.

## Lifecycle

1. `execute` starts a ready task.
2. Work, recording context as it happens ([context](context.md)).
3. Validate against the acceptance criteria and the project's gates.
4. `outcome` records the result; `done` refuses a task without one.
5. Ask the operator, then `done`. It lists the tasks that became ready.
6. Re-anchor to a ready task of the same initiative ([focus](focus.md)).

```bash
jczl-flow plan parity 'DESIGN|Define schema' 'EXECUTE|Implement store'
jczl-flow next parity
jczl-flow execute <first-uuid>
jczl-flow outcome <first-uuid> 'Schema defined and covered by contract tests'
jczl-flow done <first-uuid>
jczl-flow execute <second-uuid>
```

- `reopen` returns a completed task to pending; `discard` drops a task and
  records why. Never close, discard, or mutate completed work silently.
- `amend` corrects a task's description, ticket, or tags in one step. It rejects
  an unknown field and then changes nothing.
- `commit` drafts a conventional commit message from the focus; it never
  stages or commits files.

## Commands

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

Run `jczl-flow help <command>` for the syntax of each one.
