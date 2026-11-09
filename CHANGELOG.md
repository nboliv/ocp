# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-11-08

First public release: a beta on OpenCode's V2 line. The release page carries the
platform and V2 caveats in [`RELEASE_NOTES.md`](RELEASE_NOTES.md).

### Fixed

- Isolated profiles no longer inherit `OPENCODE_CONFIG_DIR` from the caller.
  `ocp open`, `ocp exec`, `ocp activate` and the installed launcher remove it
  before OpenCode starts, so a value exported globally can no longer add a
  global configuration directory to a profile; `--shared` still sets it.
- A V2 binary is no longer silently treated as V1. The engine now follows the
  binary unless the profile pins one with `.ocp-engine`; skipping V2 handling
  made the profile attach to the machine-wide V2 server and inherit its global
  agents and skills. V2 profiles also receive a private `service.json` port,
  without which their server collides with the running global one and fails to
  start.
- The shadow HOME no longer links its own ancestor (`~/.config/opencode-profiles`)
  back into itself. The link made the shadow contain itself — an infinite
  symlink cycle that crashed watchers scanning `~/.config` or the home (VSCode's
  renderer died with OOM, "window terminated unexpectedly, code 5"). Existing
  shadows self-heal: the stale link is pruned on the next launch of each profile.
- The installed `opencode` launcher now applies the profile bound to the
  directory. `ocp activate` failed to parse its own `--shell`, `--json` and
  `--help` flags, so the wrapper's activation call exited 1 and `opencode`
  started with the machine's real `HOME`. The version probe also disables the
  launcher (`OCP_DISABLE`) instead of recursing through it.

### Added

- Explicit per-profile OpenCode V1/V2 engine selection; V2 profiles use private
  service state, and `ocp doctor` checks engine/binary mismatches and warns
  about shared data and unverified V2 behavior.
- Isolated profiles through a shadow `$HOME`, so a profile sees only its own
  agents, skills, commands and plugins.
- Optional per-profile data isolation (`--isolate-data`): separate credentials,
  sessions and database.
- Optional strict mode (`--strict`), closing the working-directory discovery
  gap.
- Project binding (`ocp bind`), tying a directory to a profile through an `.ocp`
  file.
- Profile management: `new`, `import`, `clone`, `mv`, `rm`, `clear`.
- Listings per kind (`agents`, `skills`, `commands`, `plugins`) with per-item
  removal.
- `ocp skills add`, copying a skill from the global roots a profile cannot see
  (`~/.config/opencode`, `~/.opencode`, `~/.claude`, `~/.agents`) into the
  profile. A name found in more than one root always requires an explicit
  `--from`; with no name and a terminal it shows a picker.
- `ocp <kind> rm` shows a picker when no name is given and a terminal is
  present, and asks for confirmation before every removal — the same protocol
  as `ocp rm` and `ocp clear`, `--force` and `--dry-run` included.
- `ocp show` and `ocp doctor`, both with `--json`.
- `ocp exec`, to run a command under a profile's shadow HOME.
- `ocp install`, a transparent `opencode` launcher that applies the profile
  bound to the current directory; `OCP_DISABLE=1` bypasses it and deleting the
  wrapper and `~/.local/bin/.opencode-real` uninstalls it.
- `ocp cleanup`, deleting shadow HOMEs and isolated data left behind by removed
  profiles, with the same confirmation protocol (`-f`, `--dry-run`, plus
  `--json` on a dry run).
- Shell completion for bash and zsh, discovering profiles at run time.
- Per-profile opencode binary through `.ocp-bin`.
- Open-source project files: `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`,
  `SECURITY.md`, issue and pull request templates, Dependabot, a `govulncheck`
  CI job and a tag-triggered release workflow publishing checksummed tarballs.

### Changed

- **Breaking:** the first token of every invocation is now a command. Opening a
  profile is `ocp open <profile> [args...]` instead of `ocp <profile> [args...]`,
  and the launch flags moved with it: `ocp open --shared <profile>`,
  `ocp open --strict <profile>`, `ocp open --no-rename <profile>`. An unknown
  first token is an error that names it and suggests the closest command,
  instead of being read as a profile name.
- `ocp <kind> rm <profile> <name>` no longer deletes silently: it asks for
  confirmation, so a non-interactive caller must pass `-f` (or answer the
  fallback prompt).
- The CLI, the source comments and the tests are now in English. The Portuguese
  documentation lives on in [`README.pt-BR.md`](README.pt-BR.md).
- The `rm`/`clear` confirmation prompt reads `[y/N]` and accepts `y`/`yes` (it
  previously accepted the Portuguese `s`/`sim`).
- `ocp doctor` levels in `--json` output are `ok`/`warn`/`error`, and its
  sections are `environment`/`profiles`.
- Kind aliases in Portuguese (`agente`, `agentes`, `comando`, `comandos`) were
  dropped; the singular and plural English forms were already accepted.
- `make release` now builds with `-trimpath`, bundles `LICENSE` and `README.md`
  into each tarball, and writes a `SHA256SUMS` file.
- The build requires Go 1.26.10, the patched line CI and the release workflow
  use; `govulncheck` runs clean under it.
- The release workflow builds with the latest `1.26.x` patch instead of the
  exact version `go.mod` declares, and publishes [`RELEASE_NOTES.md`](RELEASE_NOTES.md)
  as the release body.

[Unreleased]: https://github.com/nboliv/ocp/compare/v0.1.0...master
[0.1.0]: https://github.com/nboliv/ocp/releases/tag/v0.1.0
