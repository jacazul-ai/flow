---
name: jacazul-flow
description: Native Jacazul workflow engine for initiatives, tasks, focus, sessions, structured context, handoffs, and outcomes through jczl-flow. Use this when orienting a session, planning work, executing or closing tasks, recording decisions, or handing work to another session.
---

# jacazul-flow

`flow` is the workflow engine. It keeps initiatives, tasks, focus, sessions,
annotations, handoffs, and outcomes for one project. Always call it as:

```text
jczl-flow <command>
```

`jacazul-flow` is the name of this skill, not a command.

When in doubt, ask the engine instead of guessing:
`jczl-flow help` lists every command and `jczl-flow help <command>`
gives its syntax, prerequisites, effects, examples, and next action.

## Onboard

At bootstrap, and whenever the operator asks for onboarding, run exactly
`jczl-flow onboard`. It is deterministic and observational: it shows the
pending session handoff, the focus and its context, then the focused status
or the project ponder view. Native dump delivery is recorded separately from
acknowledgement; run `jczl-flow session ack` explicitly before creating the
next dump. It never starts a task. Present a short summary and wait for the
operator's direction.

## Orient

| Command | Answers |
|---|---|
| `jczl-flow focus` | Where am I anchored? The focus is the session's single mission state. |
| `jczl-flow status` | What is pending in the focused initiative? |
| `jczl-flow ponder` | What does the whole project look like? |

Use `status` while working and `ponder` for the project landscape. A
`[cached]` signal means nothing changed: reason from the last full report.

## Work

```text
focus → execute → note → outcome → done → re-anchor
```

- Execute only a ready task: a pending task can still be blocked.
- Record decisions, research, blockers, and lessons as they happen.
- Record an `OUTCOME` before `done`; the engine refuses to close without it.
- Ask the operator before completing a task.
- After `done`, focus a ready task of the same initiative, or clear the focus.

## Rules

- Never call raw `task` or `taskp` from the agent; flow is the only workflow interface. The migration command may invoke `task` internally through its controlled subprocess boundary.
- Refer to tasks by the UUID flow shows, short by default; a full UUID also works. Never refer to a task by its number in a list. List positions change as tasks are added, completed, or reordered. Pass `--uuid-display=full` or set `JACAZUL_FLOW_UUID_DISPLAY=full` for full display.
- Treat an `ACTION:` line in an error as the next valid move.
- Project and session are isolation boundaries; never cross them.
- Store task data in English.

## Learn more

| Reference | Read it to |
|---|---|
| [initiatives](references/initiatives.md) | create and organize initiatives (plans, inis) and their contract |
| [tasks](references/tasks.md) | write task specs, pick modes, run the task lifecycle |
| [focus](references/focus.md) | anchor, stack, and re-anchor the session focus |
| [sessions](references/sessions.md) | onboard, hand off, and resume sessions |
| [context](references/context.md) | record annotations and read inherited context |
| [reports](references/reports.md) | read status, ponder, and the other reports, cache, and errors |
| [runtime](references/runtime.md) | understand project, home, and session identity |
| [commands](references/commands.md) | find any command by name |
