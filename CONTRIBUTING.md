# Contributing to ocp

Thanks for taking the time. `ocp` is a small Go CLI with a short dependency
list — `cobra`, `huh` and `yaml.v3` directly, plus what they pull in — so
getting started is quick.

## Language

The code, comments, commit messages, issues and CLI output are in **English**.

The documentation exists in two versions: [`README.md`](README.md) (English, the
canonical one) and [`README.pt-BR.md`](README.pt-BR.md) (Portuguese). A change
that alters user-visible behaviour should update both — if you are not
comfortable writing the Portuguese one, say so in the pull request and it will
be handled.

The detailed documentation in `docs/` is **English-only**: translating all of it
would double the work for material that changes often. The pt-BR README links to
those pages.

## Getting set up

Requires **Go 1.26.10**. The module declares `go 1.26.10`, so an older local Go
downloads that toolchain automatically when `GOTOOLCHAIN` is `auto` (the
default). The build uses `CGO_ENABLED=0`, so there is no C toolchain to install.

```bash
git clone https://github.com/nboliv/ocp.git
cd ocp
make build      # builds ./ocp
make test       # go test ./...
make lint       # gofmt -l + go vet
```

`make help` lists every target.

## Local Git hooks

Enable the hooks once:

```bash
git config core.hooksPath .githooks
```

Before each commit, the pre-commit hook runs `make fix`, then `make docs`, then
`make test`.
On a feature branch, `make fix` applies modernizers only to packages containing
staged Go files, while `make fix-check` covers every package changed on the
branch, committed or staged; on `master`, both check the whole module. Rewritten
files are restaged, but the hook refuses to rewrite a file with unstaged edits. Run
`make fix` directly to apply modernizers or `make fix-check` to check without
editing. Before each push, the pre-push hook runs `make install` from the current
worktree. A failed command blocks the commit or push.

## Before opening a pull request

Run what CI runs:

```bash
make lint
make fix-check
make docs
./scripts/test-linked-issue.sh
./scripts/test-retry.sh
go run ./scripts/check-action-pins -pinact ""
go test -race -shuffle=on -count=2 ./...
go build -trimpath -buildvcs=false ./...
go mod tidy
go run github.com/zricethezav/gitleaks/v8@v8.30.1 detect --redact -v
go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -exclude=G104,G204,G301,G304,G306,G703 -exclude-dir=.worktree -exclude-generated ./...
```

CI checks Go modernizers in packages changed by a pull request (and across the
whole module on pushes to `master`). It additionally checks module consistency,
runs `staticcheck`, `govulncheck`, `zizmor` over the workflows, `gitleaks` over
the commit history and `gosec` over the Go, enforces at least 70% test coverage,
builds on Linux and macOS, and cross-compiles for `darwin/linux` on
`amd64/arm64` (`make release`). The release workflow repeats the formatting,
vet, build, race and vulnerability checks before publishing, so a broken tag
cannot ship.

`gosec` excludes the six structural rules that fire on the program's shape
rather than on a defect — `G104` unhandled errors, `G204` subprocess from a
variable, `G301`/`G306` file modes, `G304` path from a variable and `G703`
traversal by concatenation — so it gates on the rest of the catalogue. zizmor
needs Python and therefore runs in CI only: install it with `pipx` or a venv as
the job does, and run
`zizmor --persona=auditor --min-severity=medium .github/workflows`. The
`auditor` persona is what surfaces the `artipacked` finding; the default
`regular` persona suppresses it even at informational severity.

The CLI runs one command per process and keeps no shared mutable state between
invocations, so there is no concurrency surface to test today; that changes the
moment a command starts spawning workers, and the test should land with it.

## Documentation

`make docs` fails when the Markdown disagrees with the code: a `` `path:line` ``
citation that resolves to nothing, a block marked `<!-- docs:scaffold ... -->`
that no longer matches what `ocp new` writes, or an `ocp` command line naming a
command or flag the CLI does not have. Every `ocp` line starts with a command,
so there is nothing to exempt: the first token is checked against the cobra
tree, and `open` is the only command whose arguments after the profile name
belong to opencode. Both `README.md` and `README.pt-BR.md` are checked, so a
change that updates one language and not the other fails.

## Pinned tool and action versions

The Go tools CI installs are pinned by version (`staticcheck@2025.1.1`,
`govulncheck@v1.8.0`, `pinact@v5.0.0`, `gitleaks@v8.30.1`, `gosec@v2.30.0`) and
so is the Python one (`zizmor==1.32.0`), so an upstream release cannot change
the result overnight. GitHub Actions are pinned the same way, to an immutable
reference: a full-length commit SHA with the release kept next to it as a
trailing `# vX.Y.Z` comment.

```yaml
- uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
```

The comment is not decoration: it is the contract with the weekly Dependabot
pull requests (`.github/dependabot.yml`), which read the version from it and
move the SHA and the comment together in one review. The `pins` CI job runs
`scripts/check-action-pins`, which rejects flow-style action declarations
(`- {uses: ...}`) that pinact cannot inspect, enforces SHA pins with `# vX.Y.Z`
comments, least-privilege `permissions`, `persist-credentials: false` on
`actions/checkout`, and positive `timeout-minutes` on every job, then invokes
[`pinact`](https://github.com/suzuki-shunsuke/pinact) with
`run --check --verify-comment`. A tag or branch reference
(`actions/checkout@v4`), or a version comment that does not match its SHA,
fails the build without modifying files. Use block-style `uses:` entries as
shown above. Pass `-pinact ""` locally (or rely on `go test ./...`) to run the
structural and pin checks offline; the `pins` job additionally runs the online
regression fixtures against the pinned pinact binary. Raising a tool or an
action pin is a normal, reviewable change — never revert to `@latest` or a tag
reference.

Required CI checks must be enabled in GitHub branch protection for `master`
(repository setting; it cannot be expressed in the workflow files). The
repository should require the Linux and macOS test jobs, `staticcheck`,
`govulncheck`, module consistency, cross-build, Go modernizer, pinned-action,
`zizmor`, `secrets`, `gosec`, and `linked issue` checks before merging.

### A job cancelled before it ran

A job can come back `cancelled` without executing a single step. That is not a
test failure and no timeout can prevent it: GitHub could not place the job on a
hosted macOS arm64 runner within about 15 minutes and gave up (`The job was not
acquired by Runner of type hosted even after multiple attempts`). `timeout-minutes`
plays no part — it only starts counting once a runner is assigned, which is why
the jobs that do run finish the e2e in under a minute.

`.github/workflows/retry.yml` re-queues those jobs automatically, twice. It acts
only on queue starvation: a run with any genuinely failed job, or with a
cancelled job that executed a step, is left to a human, because re-queueing its
collateral cancellations would not make it pass. The retry creates attempts 2
and 3 and stops there, so re-run the job by hand from attempt 3 on. A pull
request from a fork is never retried
automatically — it needed a person's approval to run, so a person re-runs it.
`scripts/test-retry.sh` replays the rule against canned job listings, so the
workflow does not need a starved runner to be exercised.

### Linked issue

Every human-authored pull request must close an open issue in this repository,
so the work stays traceable after the merge. The `linked issue` job reads the
same list GitHub closes issues from, so a `Closes #<n>` line in the body and a
link made from the pull request sidebar count the same; a pull request with no
link, or whose only links point at closed issues, fails. Bot-authored pull
requests — Dependabot's weekly bumps — are exempt.

The gate lives in its own workflow and re-runs whenever the pull-request body
changes, so adding the `Closes #<n>` line after opening is enough. A link made
only from the sidebar does not fire an event: re-run the `linked issue` check
once after adding one.

The check name is an interface: the merge gate is a ruleset on `master` that
requires `linked issue`, so renaming the job or its `name:` silently un-gates
merges. Enable it under *Settings → Rules → New branch ruleset*, targeting
`master` and adding `linked issue` as a required status check. Rulesets have no
per-user bypass; the bypass list accepts repository roles, so add the
**administrator** role — the one path the owner keeps to merge anyway. Until
the check is required the job is advisory: it turns red and says why, but
nothing stops the merge. This repository is private on a plan without rulesets
or branch protection today (both endpoints answer `403`), so enabling the
ruleset is one settings change once it becomes public or gains a paid plan.

## Conventions

- **Tests come with the change.** Every package has tests next to the code;
  behaviour changes should extend them rather than only be described in the pull
  request.
- **Comments explain why, not what.** The existing comments are written that way
  on purpose — they carry decisions and measurements (which opencode version a
  behaviour was verified against, why a knob exists). Keep that tone.
- **The domain returns data; the CLI writes sentences.** `internal/profile`
  returns typed errors carrying the facts (`NotFoundError`,
  `EntriesNotFoundError`); the wording lives in `internal/cli/text.go`. Do not
  format user-facing prose inside the domain packages.
- **`--json` is a contract.** The human-readable output can change whenever it
  improves; the JSON shapes in `internal/cli/jsonout.go` are consumed by scripts
  and statuslines, so changing a field is a breaking change worth calling out.
- **New configuration kinds are one line.** Adding a kind (`mcp/`, `theme/`, …)
  means one entry in `kindSpecs` (`internal/profile/kind.go`) plus a label in
  `kindTexts` (`internal/cli/text.go`) — the commands, completions and listings
  come for free. If you find yourself editing more than that, something in the
  registry needs fixing first.

## Anything that touches isolation

The shadow HOME (`internal/sandbox`), the launch environment
(`internal/launch`) and the data isolation (`internal/profile/data.go`) are the
delicate parts: a mistake there can leak global configuration into a profile, or
write into the user's real home.

Changes in those areas should say **how they were verified**, and against which
opencode version. The existing comments cite measurements (for example, 37
skills loaded without strict mode versus 2 with it, on opencode 1.18.10) — a new
claim deserves the same treatment.

## Reporting bugs

Open an issue with the output of:

```bash
ocp doctor
ocp --version
opencode --version
```

`ocp doctor` is designed to surface exactly the states that break silently, so
it is usually the fastest path to a diagnosis.

## Security

Do not open a public issue for a vulnerability. See [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contributions are licensed under the
project's [MIT License](LICENSE).
