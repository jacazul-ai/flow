# Runtime

Owner of: project, home, and session identity.

Every command runs inside one project and one session:

| Concern | Flag | Environment | Default |
|---|---|---|---|
{% for row in runtime %}| {{ row.Concern|safe }} | `{{ row.Flag|safe }}` | `{{ row.Env|safe }}` | {{ row.Default|safe }} |
{% endfor %}
Precedence is flag, then environment, then default. A linked Git worktree
resolves to its shared repository root, so every worktree of one repository
is the same project.

The launcher owns these values: never export or override them by hand, and
never point flow at another project's state. Legacy Taskwarrior variables are
not read; `migrate` imports legacy state explicitly. It is only for existing
`tw-flow`/Taskwarrior projects; green-field projects start with native flow
commands. The default migration path checks for `task` and invokes it directly
with the resolved Taskwarrior data directory. Launchers may provide the resolved executable through
`--task-binary` or the embedding `flow.Env.TaskBinary`. An explicit `--source`
snapshot is the offline alternative. `--legacy-map` applies only explicit,
validated historical annotation and mode mappings; normal flow commands never
invoke Taskwarrior.

`info` shows the resolved values and where each one came from, without
opening storage.

```bash
jacazul-flow info
```

`init` creates or upgrades the project database on demand and writes no
workflow state. It reports a created or upgraded database and stays quiet when
the database is current; `--verbose` also reports the current state. `init`
never reads Taskwarrior data: a project with an unmigrated `tw-flow` silo must
migrate it first, because an empty database blocks that migration.

```bash
jacazul-flow init --verbose
```

## Schema upgrades

Commands that open SQLite check the embedded Goose schema before running.
Fresh and current databases stay silent. An existing older database announces
its version transition and applies pending migrations automatically. A database
newer than the binary fails with an `ACTION:` to upgrade the engine. Schema
upgrades do not require a separate `migrate up` command.

Pre-Goose v2/v3 databases with task lifecycle columns are not adopted
by the current binary. Back up the database and use a release that still
supports pre-Goose v2/v3 adoption before upgrading.

## Commands

| Command | Purpose |
|---|---|
{% for command in topics.runtime.Commands %}| `{{ command.Name|safe }}` | {{ command.Summary|safe }}{% if command.Aliases %} (alias: {{ command.Aliases|join:", "|safe }}){% endif %} |
{% endfor %}
Run `jacazul-flow help <command>` for the syntax of each one.
