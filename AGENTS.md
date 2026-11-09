# AGENTS.md

`ocp` is a Go CLI that manages multiple isolated [OpenCode](https://opencode.ai)
profiles: each profile gets its own agents, skills, commands, plugins and
`opencode.json`, and sees no other profile's configuration.

Read [`README.md`](README.md) for the user guide and
[`CONTRIBUTING.md`](CONTRIBUTING.md) for the workflow. This file carries only
what an agent needs before editing code: the canonical vocabulary, the
invariants that keep the profiles isolated, the package map, the definition of
done, and the conventions that are easy to get wrong.

## Vocabulary

Use the term in the first column in code, comments, commits, issues and output.
The middle column is where it lives; the last one is what not to call it.

| Term | In code | Never call it |
| --- | --- | --- |
| profile | `profile.Store.Path` — a directory under the profiles root (`internal/profile/profile.go`) | workspace, environment, context, "working context", HOME sombra |
| profiles root | `profile.Store.Root`, `$OCP_PROFILES_DIR`, default `~/.config/opencode-profiles` | config directory, store root, profiles dir |
| shadow HOME | `sandbox.Home`, `sandbox.Build` (`internal/sandbox/home.go`), `profile.Store.HomePath` (`internal/profile/profile.go`) | HOME sombra, fake HOME, sandbox home |
| kind | `profile.Kind`, `kindSpecs` (`internal/profile/kind.go`) | category, type, resource |
| entry | `profile.Entry` — an agent, skill, command or plugin | item, asset, config item |
| marker | `marker` in `internal/profile/marker.go`; `.ocp-strict`, `.ocp-bin`, `.ocp-engine`, `.ocp-data` | flag file, dotfile, config file |
| binding | `profile.Binding`, `.ocp`, `profile.FindBinding` (`internal/profile/bind.go`) | project profile, link, association |
| engine | `profile.EngineV1`, `profile.EngineV2`, `launch.Engine` (`internal/launch/launch.go`) | version, release, channel |
| strict mode | `profile.StrictMarker` (`.ocp-strict`), `launch.EnvStrict` (`$OCP_STRICT`), `profile.StrictEnvFor` | clean mode, isolated mode, sandbox mode |
| data isolation | `profile.DataMarker` (`.ocp-data`), `profile.Store.DataPath`, `DataIsolated` (`internal/profile/data.go`) | account isolation, private mode, separate profile |

## Invariants

Each of these is load-bearing: dropping one breaks isolation instead of
degrading it. Two already shipped as regressions — the shadow HOME cycle and the
V2 port collision — and `CHANGELOG.md` records both. Do not trade one away for a
smaller diff.

- **Isolation comes from `$HOME`, not `OPENCODE_CONFIG_DIR`.** The variable
  *adds* a configuration directory; it does not replace the global one. That is
  why `sandbox.Build` creates a shadow HOME and why `launch.Environ` leaves
  `OPENCODE_CONFIG_DIR` out in isolated mode. Do not "simplify" isolation back
  into that variable.
- **A shadow HOME never links its own ancestor.** `sandbox.ancestorSkip` removes
  the real-home entry that contains the shadow. Without it, the shadow contains
  itself and any scan of `~/.config` recurses until it runs out of memory.
- **A V2 profile needs private state and its own service port.**
  `launch.configureV2` points `XDG_STATE_HOME` at `profile.Store.StatePath` and
  `profile.Store.EnsureServicePort` writes the port into `service.json`. A
  private state root alone is not enough: on OpenCode's `latest` channel the
  server's default port is fixed at 49374, so a second profile either fails to
  bind or attaches to the machine-wide server and inherits its global
  configuration.
- **Hidden profile entries are ocp markers.** OpenCode reads a profile as if it
  were `~/.config/opencode`, so anything visible at the profile root becomes
  configuration; `marker` files start with a dot and `profile.scanEntry` ignores
  dot-prefixed entries. Never add a visible file at the profile root.
- **Ambiguous same-named skills require an explicit source.**
  `profile.ResolveSkills` refuses to guess when a name exists in more than one
  global skill root; the user disambiguates with `ocp skills add --from <path>`
  (`internal/cli/skilladd.go`). Never pick the first match.
- **Shared data is the default.** A profile shares `XDG_DATA_HOME` — account,
  sessions, history and database — until `.ocp-data` turns isolation on
  (`internal/profile/data.go`). Isolation is opt-in and its cost is real: a new
  login, a separate history and re-done downloads.

## Layout

```text
cmd/ocp/          binary entry point
internal/cli/     cobra commands, prompts, terminal output
internal/launch/  binary lookup, launch environment, engine, V2 service
internal/profile/ profiles, kinds, entries, markers, bindings, data isolation
internal/sandbox/ shadow HOME
internal/term/    terminal window identification
internal/vcs/     repository-root lookup
internal/xdg/     XDG and HOME environment handling
scripts/          documentation and action-pin checkers (not imported)
```

Domain packages — `profile`, `sandbox`, `launch`, `term`, `vcs`, `xdg` — never
import `cobra`. Inside `internal/` only `internal/cli` does; `scripts/check-docs`
imports it too.

## Definition of done

Locally:

```bash
make build
make test
make lint
```

Before a pull request, run what CI runs:

```bash
make lint
make fix-check
make docs
go test -race -shuffle=on -count=2 ./...
go build -trimpath -buildvcs=false ./...
go mod tidy
```

CI additionally runs `staticcheck`, `govulncheck`, `zizmor` on the workflows,
`gitleaks` on the history and `gosec` on the Go, a 70% coverage floor, the
cross-build (`make release`), the pinned-action check
(`scripts/check-action-pins`), the fuzz targets, and `scripts/e2e-opencode.sh
assert` against a real OpenCode binary.

Enable the hooks once with `git config core.hooksPath .githooks`: the pre-commit
hook runs `make fix`, `make docs`, then `make test`; the pre-push hook runs
`make install`.

## Conventions that bite

- **The domain returns data; the CLI writes sentences.** `internal/profile`
  returns typed errors (`NotFoundError`, `EntriesNotFoundError`); the wording
  lives in `internal/cli/text.go`. Do not format user-facing prose in a domain
  package.
- **`--json` is a contract.** The human-readable output may change whenever it
  improves; the shapes in `internal/cli/jsonout.go` are consumed by scripts and
  statuslines, so changing a field is a breaking change.
- **A new kind is one `kindSpecs` entry and one `kindTexts` line.** Add an entry
  to `kindSpecs` (`internal/profile/kind.go`) and a label to `kindTexts`
  (`internal/cli/text.go`); if you edit more, fix the registry instead.
- **Claims about OpenCode behaviour are measured.** Cite the OpenCode version
  next to the claim, as the strict-mode notes do in `internal/profile/options.go`
  and `internal/sandbox/home.go`. A guess in a comment becomes a bug later.
- **English everywhere.** Code, comments, commits, issues and CLI output are in
  English; `README.md` is canonical and `README.pt-BR.md` is kept in sync with
  it.
- **Tests live next to the code.** Extend the package's tests with the
  behaviour change instead of describing it only in the pull request.
- **New dependencies need a reason.** The module intentionally carries few:
  `cobra`, `huh` and `yaml.v3` today (`go.mod`).
- **GitHub Actions stay SHA-pinned** with the release as a trailing
  `# vX.Y.Z` comment. `scripts/check-action-pins` rejects tags and branches.
