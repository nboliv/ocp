# The isolation contract, modeled

`ocp` isolates a profile by handing OpenCode a different environment: a shadow
`HOME`, XDG roots of its own, and the variables that decide which configuration
directories are visible. That environment is small enough to state as a formal
contract, so this repository carries a TLA+ model of it under
`model/isolation/`. TLC checks the contract over every combination of the
inputs; a cross-check test compares representative cases with the environment
the real binary produces.

The model is an evaluation artifact. It is visible in CI and it is not a merge
gate, and it is not a proof of the program.

## What it models

The environment ocp hands to OpenCode for one launch, as six named fields with
enumerated values:

| field | isolated | shared (`--shared`) |
| --- | --- | --- |
| `home` | `shadow` | `real` |
| `configHome` (`XDG_CONFIG_HOME`) | `shadow` | inherited |
| `configDir` (`OPENCODE_CONFIG_DIR`) | `absent` | `profile` |
| `dataHome` (`XDG_DATA_HOME`) | `profile` with `.ocp-data`, otherwise inherited | same |
| `stateHome` (`XDG_STATE_HOME`) | `profile` on V2, otherwise inherited | same |
| `strictVars` | what the engine documents, and nothing inherited | same |

The inputs are the axes the model quantifies over:

- **launch path** — `open`, `exec`, `activate --shell`, and the installed
  launcher (which runs `activate --shell`);
- **mode** — isolated (the default) or shared;
- **engine** — V1 or V2;
- **data isolation** — whether the profile carries `.ocp-data`;
- **strict mode** — whether `.ocp-strict`, `--strict` or `$OCP_STRICT` asked for
  it, plus whatever strict-mode variables the parent shell exported (an
  inherited value never reaches a profile that did not ask for strict mode);
- **inherited `OPENCODE_CONFIG_DIR`** — whatever the parent shell left there.

`exec` is always isolated: it has no `--shared` flag, passes no launch options,
and so it ignores `OCP_SHARED_HOME`. The model states that as
`EffectiveMode(exec, mode) = isolated`.

## The invariants TLC checks

- `IsolatedDropsInheritedConfigDir` — an isolated launch never passes an
  inherited `OPENCODE_CONFIG_DIR` to OpenCode. Inside the shadow HOME the
  profile already *is* `~/.config/opencode`; keeping the variable would add a
  global configuration directory to it.
- `IsolatedInScope` — an isolated launch keeps every root it sets inside the
  profile scope: the shadow `HOME`, its configuration root, the V2 service
  state, and the data root when data isolation is on.
- `SharedOnlyDocumentedException` — shared mode is the documented exception: the
  real home stays visible so the global configuration is still discovered,
  `OPENCODE_CONFIG_DIR` names the profile, and nothing else moves.
- `StrictMatchesEngine` — strict mode adds exactly the variables its engine
  documents, and nothing inherited from the parent shell survives it.

The invariants are stated independently of the pipeline that computes the
outcome, so a bug in the pipeline shows up as a violated invariant instead of a
green run.

## What it does not model

- The Go implementation. The model is the specification; the cross-check test is
  the evidence about the code.
- What OpenCode does with the environment it receives. A correct environment is
  necessary for isolation, not sufficient by itself.
- The filesystem behind the shadow HOME: the symlinks, the directories it
  mirrors, the profile link target. Those are covered by the Go tests around
  `internal/sandbox` and by `scripts/e2e-opencode.sh` against a real binary.
- The operating system: permissions, mounts, symlink races.
- The rest of the program. Nothing outside the launch environment is in scope.

It also does not replace the concrete contract tests in `internal/cli`; it
covers combinations they enumerate one at a time.

## The deliberate-leak configs

A model whose invariants cannot fail proves nothing. Two configs relax the model
the way the real regressions did, and TLC must find a counterexample:

| config | relaxation | expected failure |
| --- | --- | --- |
| `MCLeakConfig.cfg` | isolated mode keeps an inherited `OPENCODE_CONFIG_DIR` | `IsolatedDropsInheritedConfigDir` |
| `MCLeakState.cfg` | a V2 profile keeps its service state outside the profile scope | `IsolatedInScope` |

Each run must print the violated invariant and the behavior that reaches it. The
runner treats a clean leak run as a failure, so the self-check cannot rot.

## Representative cases, cross-checked

`model/isolation/cases.json` holds representative cases — one per interesting
combination of the axes — with the environment each path is expected to produce.
`internal/cli/isolation_model_test.go` runs them through the real binary:

- `open` and `exec` are checked through the stub OpenCode binary's report of its
  own environment;
- `activate --shell` output is applied the way the launcher applies it;
- the installed launcher is run for real, after `ocp install`.

The test also holds the table itself to the invariants, so a wrong expectation
cannot quietly become the reference, and it checks that all four entry points
and every axis value are covered.

## Running it

```console
$ make model                    # clean run, then both leak checks
$ ./scripts/tla-isolation.sh    # the same thing, without make
$ ./scripts/tla-isolation.sh clean
$ ./scripts/tla-isolation.sh leak
```

Java is required. The script downloads `tla2tools.jar` 1.7.4 from its release
page into `$XDG_CACHE_HOME/ocp` (or `$TLA2TOOLS_CACHE`), verifies its SHA-256,
and accepts `$TLA2TOOLS_JAR` for an existing copy. The latest run's runtime and,
for a leak, its counterexample trace are printed; under GitHub Actions they are
also written to the job summary.

## In CI

`.github/workflows/isolation-model.yml` runs the clean model, both leak checks
and the cross-check test. The job is marked `continue-on-error`, so it never
fails a pull request while the model is being evaluated for runtime and
usefulness, and it is not a required check. Read it when you touch
`internal/launch`, `internal/sandbox` or `internal/cli`'s activation, and look
at the step summary for runtime and traces rather than at a pass/fail badge.
