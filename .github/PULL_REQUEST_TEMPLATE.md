<!--
Before opening this pull request:

- The issue is taken from the branch name, `{type}/issue-{n}`. It must exist in
  this repository, or the pull request is refused.
- Title: `{type}(sub-problem): {short description of what was done}`, where
  `{type}` is `fix` for a bug or `feat` for an enhancement, decided by the
  linked issue's label — for example `fix(profile): keep the old skill when a
  --force replace fails`.
- English only, whatever language the discussion used.
-->

## What this changes

<!-- One or two sentences: the observable behaviour before vs. after. -->

## Why

<!-- The problem behind the change. -->

Closes #  <!-- the {n} from the branch {type}/issue-{n}; must be an open issue in this repo -->

## Test plan

- [ ] `make lint` passes (gofmt + go vet)
- [ ] `go build -trimpath -buildvcs=false ./...` passes
- [ ] `go test -race -shuffle=on -count=2 ./...` passes, coverage ≥ 70%
- [ ] `go mod tidy` leaves `go.mod` and `go.sum` unchanged
- [ ] `staticcheck ./...` and `govulncheck ./...` pass
- [ ] Manual test: <!-- what you ran and what you observed -->

## Checklist

- [ ] Tests cover the change
- [ ] User-visible behaviour is reflected in `README.md` or `docs/` (and
      `README.pt-BR.md`, or noted below if you would like help with it)
- [ ] `make docs` passes (citations, scaffolds, documented commands and relative
      links still resolve)
- [ ] `CHANGELOG.md` updated under `Unreleased` if the change is user-visible

## If this touches isolation

<!--
Delete this section unless the change touches internal/sandbox, internal/launch,
or profile data isolation. Otherwise, say how it was verified and against which
opencode version — for example "opencode 1.18.10, `ocp <profile> debug skill |
jq length` before and after".
-->

## Notes for reviewers

<!-- Anything tricky, a design decision you made, or areas you'd like extra scrutiny on. -->
