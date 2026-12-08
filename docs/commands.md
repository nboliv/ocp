[← README](../README.md)

# Commands

The [command table](../README.md#commands) stays in the README; the detail behind each command lives here.

## Passing arguments through to OpenCode

Everything after the profile name goes straight to `opencode`, with `ocp`
interpreting none of it — which is why `open` is the command that takes it:

```bash
ocp open backend run "explain the billing module"
ocp open backend --model anthropic/claude-opus-5
```


## `ocp show`

Gathers on one screen what is scattered across the other commands:

```console
$ ocp show backend
profile        backend  (current profile)
directory      /Users/you/.config/opencode-profiles/backend
shadow HOME    /Users/you/.config/opencode-profiles/.homes/backend
data           shared with the real home (/Users/you/.local/share)
strict mode    off (opencode still reads .claude, .agents and .opencode from the cwd)
default agent  backend
agents         3
skills         2
commands       1
plugins        1
```

With `--json`, the same information comes out structured — including `strict`,
`bin` and the per-kind counts.


## `ocp doctor`

Checks what usually breaks without warning: `opencode` off the `PATH`, an
invalid `opencode.json`, isolated data with no credentials, a pinned binary that
is gone, a [project binding](project-binding.md#project-binding) pointing at a profile that no
longer exists, directories left over from profiles deleted by hand, and the
[working directory](isolation.md#the-gap-the-working-directory) poking a hole in the
isolation.

```console
$ ocp doctor
environment:
  [ok]    opencode at /opt/homebrew/bin/opencode
  [ok]    2 profiles in /Users/you/.config/opencode-profiles
  [ok]    current profile: backend
  [ok]    the working directory does not reach the real home

profiles:
  [ok]    backend — 3 agents, 2 skills, 1 command, 1 plugin; shared data
  [warn]  personal — 1 agent, 0 skills, 0 commands, 0 plugins; isolated data, still without credentials
          authenticate when opening it: ocp open personal

diagnosis: no errors, 1 warning
```

Only **errors** fail (exit code 1); warnings describe situations that may well
be intentional.


## `ocp install`

Installs a transparent `opencode` launcher in `~/.local/bin`, so a plain
`opencode` started in a bound directory runs with that profile:

```console
$ ocp install
installed OpenCode launcher:
  wrapper: /Users/you/.local/bin/opencode
  real binary: /opt/homebrew/bin/opencode
  add to PATH: export PATH="$HOME/.local/bin:$PATH"
```

The launcher **replaces `opencode` for every shell where `~/.local/bin` comes
before the real binary in `PATH`** — that is the point, and the reason the
message reminds you to put it there. The real binary is recorded in
`~/.local/bin/.opencode-real` at install time, because once the wrapper shadows
it, `PATH` alone cannot find it again; moving the real binary is picked up by
the next `ocp install`.

An existing ocp wrapper is simply replaced. Any other file at that path is only
overwritten with `--force`.

One invocation without the launcher:

```bash
OCP_DISABLE=1 opencode
```

To uninstall, delete the wrapper and its record — the real binary is untouched:

```bash
rm ~/.local/bin/opencode ~/.local/bin/.opencode-real
```


## `ocp cleanup`

Removing a profile deletes its shadow HOME and its isolated data. Directories
left behind when the store is edited by hand — or when a profile directory is
deleted outside `ocp` — survive that, credentials, sessions and history among
them. `ocp cleanup` finds them:

```console
$ ocp cleanup --dry-run
the following orphaned directories would be deleted:
  /Users/you/.config/opencode-profiles/.data/gone  (credentials, sessions and history)
  /Users/you/.config/opencode-profiles/.homes/gone  (shadow HOME — only symlinks)
nothing was deleted (--dry-run)
```

Without `--dry-run` it lists the same targets and asks for confirmation before
deleting anything; `--force` skips the question. `ocp cleanup --dry-run --json`
prints the targets as objects carrying `path` and `kind` (`home` or `data`), and
a store with no orphans prints `nothing to clean`.
