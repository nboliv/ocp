# v0.1.0 — first public beta

`ocp` reaches its first public beta: one isolated OpenCode configuration per
profile, through a shadow `$HOME` instead of the `OPENCODE_CONFIG_DIR` layering
that isolates nothing.

This page is the release body. Update it before the next tag.

## Supported platforms

- macOS and Linux, on `amd64` and `arm64`.
- **Windows is not supported.** `make release` builds `darwin` and `linux` only,
  and the launcher is a POSIX `sh` script.

## OpenCode V2 is a beta surface too

- A V2 profile gets a private state root **and** its own service port. The
  private root alone is not enough: with the default port fixed, a second profile
  either fails to bind or attaches to the machine-wide server and inherits its
  global configuration.
- Strict mode on V2 receives only the documented
  `OPENCODE_DISABLE_PROJECT_CONFIG`; the external-skills variable it sets on V1
  is not documented for V2, and `ocp doctor` warns about that.
- Concurrent V2 servers on shared data have not been manually acceptance-tested.
  Use `--isolate-data` when credentials, sessions and history must stay separate
  — at the cost of a new login, a separate history and re-done downloads.
- V2 plugins use a new API and are not compatible with V1 plugins. Pin a profile
  to V1 with `--engine v1` when in doubt.

## Installing

`go install github.com/nboliv/ocp/cmd/ocp@latest`, or download the tarball for
your platform, verify it against `SHA256SUMS`, and put the binary on `PATH`.
`README.md` walks through both, `ocp install`, `ocp cleanup` and the rest of the
commands.
