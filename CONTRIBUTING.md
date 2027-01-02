# Contributing to flow

Open an issue before a large change, so the contract is agreed before the code
is written. [AGENTS.md](AGENTS.md) holds the engineering rules and applies to
people and agents alike.

## Before you open a pull request

```bash
make fmt
make check
make vet
make test
```

- Keep one logical change per commit, with a
  [Conventional Commits](https://www.conventionalcommits.org) title.
- Update the documentation and the skill templates when behavior changes, then
  run `make skill`.
- Describe the change, and link its issue with `Closes #N`.

On your first pull request, a maintainer must approve the CI run before it
starts.

## Allow edits by maintainers

Keep **Allow edits by maintainers** turned on in the sidebar of the pull
request. GitHub turns it on by default for a fork in a personal account.

Maintainers use it to finish the work in the same pull request: they may rebase
your branch on `master`, force-push it, and add commits. Your commits keep you
as their author. The history of `master` is linear, so pull requests are merged
by rebase.

The `maintainer-edits` check fails while the option is off. Turn it on, then
edit the description or push a commit to run the check again. A fork owned by
an organization has no such option: say so in a comment, and a maintainer
decides how to take the change.

After a maintainer force-pushes your branch, update your copy before you commit
again. This discards local commits that you have not pushed:

```bash
git fetch origin
git reset --hard origin/<your-branch>
```
