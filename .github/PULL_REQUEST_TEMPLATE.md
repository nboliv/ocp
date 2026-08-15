<!-- Thanks for the pull request. Keep this short; delete what does not apply. -->

## What this changes

<!-- One or two sentences. Link the issue if there is one. -->

## Why

<!-- The problem behind the change. -->

## Checklist

- [ ] `make lint` passes (gofmt + go vet)
- [ ] `go test -race ./...` passes
- [ ] Tests cover the change
- [ ] User-visible behaviour is reflected in `README.md` (and `README.pt-BR.md`,
      or noted below if you would like help with it)
- [ ] `CHANGELOG.md` updated under `Unreleased` if the change is user-visible

## If this touches isolation

<!--
Delete this section unless the change touches internal/sandbox, internal/launch,
or profile data isolation. Otherwise, say how it was verified and against which
opencode version — for example "opencode 1.18.10, `ocp <profile> debug skill |
jq length` before and after".
-->
