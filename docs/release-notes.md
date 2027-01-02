# Release notes

Every release uses the same notes, written by hand from the template below.
They tell users what changed for them, one line per resolved ticket. Notes that
GitHub generates list merged pull requests, and much of the work reaches
`master` without one.

## Collect the tickets

List the tickets that the commits since the last release name:

```bash
git log v0.1.0..master --format='%(trailers:key=Fixes,key=Refs,key=Closes,valueonly)' \
  | grep -oE '#[0-9]+' | sort -Vu
```

- Keep the closed ones. A ticket that only advanced stays out.
- Add the tickets closed by a pull request whose commits do not name them.
- Read the commits without a ticket, and every `!` or `BREAKING CHANGE`, for
  anything users must know.

## Template

- Write each line as what changed for the user, then the ticket number.
- Credit an outside contributor at the end of the line: `#44, by @login`.
- Breaking changes say what to do, not only what changed: a renamed command, a
  new install path, a database an older program can no longer open.
- Remove a section that has no lines.

```markdown
# What's new with Jacazul Flow X.Y.Z

## Mon DD, YYYY

We are pleased to announce the release of Jacazul Flow X.Y.Z.

One short paragraph with the theme of the release. Requires Go X.Y or newer.

    go install github.com/jacazul-ai/flow/cmd/jacazul-flow@vX.Y.Z

Here are the highlights:

### Breaking Changes

- What changed, and what to do about it #N

### Features

- Summary #N

### Bug Fixes

- Summary #N

### Documentation

- Summary #N
```
