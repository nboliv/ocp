[← README](../README.md)

# Commands

The [command table](../README.md#commands) is the complete surface; this page
carries what a one-line description cannot — the flags, the output and the
mistake each command prevents. Where the detail belongs to another subject
(binding, isolation, the shape of a profile), the section points at that page
instead of repeating it.


## `ocp` and `ocp open`

With no command at all, `ocp` uses the [project binding](project-binding.md),
then `OCP_PROFILE`, and only then shows a menu. `ocp open --shared` and
`ocp open --strict` change how the profile is opened; the
[isolation page](isolation.md) explains both.

### Passing arguments through to OpenCode

Everything after the profile name goes straight to `opencode`, with `ocp`
interpreting none of it — which is why `open` is the command that takes it:

```bash
ocp open backend run "explain the billing module"
ocp open backend --model anthropic/claude-opus-5
```


## `ocp list`

One line per profile under the profiles root; `*` marks the one used last.
Alias: `ls`. With `--json` it returns `root`, `current` and one object per
profile carrying `name`, `current`, `strict`, `data_isolated` and `engine`.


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


## `ocp bind`

Writes a `.ocp` file holding the profile name so a bare `ocp` opens that profile
from here and any subdirectory. With no argument it prints the binding in
effect; `--rm` removes this directory's binding. The search, the precedence and
the commit-or-ignore decision live on the
[project binding page](project-binding.md).


## `ocp new`

Creates the profile directory with `opencode.json`, `agent/<profile>.md`,
`skills/`, `command/` and `plugin/`. With no name and a terminal it asks for the
name and the options; without a terminal it refuses instead of prompting.

```console
$ ocp new backend --engine v2 --isolate-data
```

- `--engine v1|v2` picks the release line; the default is detected from the
  binary `ocp` will run.
- `--isolate-data` gives the profile its own credentials, sessions and history;
  the default shares them with the real home, so switching profiles changes the
  agents and skills, not the account.
- `--strict` starts the profile in [strict mode](isolation.md#strict-mode-closing-the-gap).


## `ocp import`

Copies OpenCode's global configuration (`~/.config/opencode`) into a new
profile. `--from <dir>` reads another directory instead; `node_modules` and
`.git` are skipped because OpenCode reinstalls plugin dependencies by itself and
copying them costs megabytes per profile.

`--engine`, `--isolate-data` and `--strict` behave as they do for `ocp new`; with
`--isolate-data` the profile inherits the login already in the real home. With
no name and a terminal it asks for the name, the source and the options.


## `ocp clone`

Copies `<source>` to `<new>`, renames `agent/<source>.md` to `agent/<new>.md`,
and updates the frontmatter `name:` and `default_agent`. The clone keeps the
source's engine, strict mode and data mode; `--engine`, `--strict`,
`--no-strict`, `--isolate-data` and `--share-data` decide any of them on the
spot. Cloning an isolated profile copies its credentials but not its history.

The worked example is on the [profile page](profiles.md#ocp-clone).


## `ocp mv`

Renames the profile and everything indexed by its name: the main agent,
`default_agent`, the isolated data and the current-profile record. The old
shadow HOME is discarded and rebuilt on the next launch.

A `.ocp` file pointing at the old name is **not** rewritten — bindings can be
anywhere on disk. `--fix-bindings <dir>...` rewrites the matching ones under the
given directories; `ocp` also warns when it opens a project whose binding is
stale.

The worked example is on the [profile page](profiles.md#ocp-mv).


## `ocp rm`

Deletes the profile directory and its shadow HOME, and with them the isolated
data — credentials, sessions and history exist only there. It accepts several
profiles at once, lists every target first, and asks before deleting; `-f`
skips the question.

```console
$ ocp rm personal --dry-run
would be deleted:
  /Users/you/.config/opencode-profiles/personal
  /Users/you/.config/opencode-profiles/.data/personal  (the profile's credentials, sessions and history)
nothing was deleted (--dry-run)
```

`--dry-run` prints the targets and deletes nothing — the way to check from a
script, where the confirmation cannot be answered. Aliases: `remove`, `delete`.


## `ocp clear`

Empties the profile — agents, skills, commands and plugins — while keeping the
directory and its `opencode.json`, so the profile survives with no content.
`--only agents,skills` limits it to the kinds named. It shows what it will
delete and asks first; `-f` skips the question and `--dry-run` stops before the
deletion.

To delete the profile itself, use [`ocp rm`](#ocp-rm).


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


## `ocp exec`

Runs any command with the profile's shadow HOME. This is how a machine-wide
installer is pointed at one profile: `npx skills` resolves its global directory
from `$HOME`, so it writes into the profile instead of the real home.

```bash
ocp exec backend -- npx skills add mattpocock/skills -g
ocp exec backend -- env
```

The caveat is in the name: the whole HOME is shadowed, not only the skills
directory. `ocp exec backend -- claude` would run Claude Code against an empty
`~/.claude`. The [isolation page](isolation.md#skills-installed-with-npx-skills)
explains the mechanism and what it does and does not cover.


## `ocp activate`

Runs a command with the effective profile — the binding, then `OCP_PROFILE`,
with no menu. Flags for the wrapped command go after `--`, or after the first
argument that is not one of ocp's own, so `ocp activate -- gh pr list` passes
`--` sensibly. It needs an active profile; without one it asks for
`ocp bind <profile>`.

- `ocp activate --shell` prints the environment as `export` lines for a shell to
  evaluate, and `ocp activate --json` prints the same as
  `{profile, config_dir, home, strict, shared}`. Neither can be combined with a
  command.

```console
$ eval "$(ocp activate --shell)"
```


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


## `ocp agents`, `ocp skills`, `ocp commands`, `ocp plugins`

Each lists one kind of entry from a profile, printing the entry name and the
`description:` from its frontmatter so the list is readable without opening the
files. Empty kinds say `no <kind> in <dir>` rather than printing nothing.

```console
$ ocp agents backend
backend  Main agent of the backend profile
```

All four accept `--json`; the shapes are in the [README's JSON
contract](../README.md#commands). Plugins are the `.js`/`.ts` files under the
profile; skills, commands and agents are the directories and files under
`skills/`, `command/` and `agent/`.

### `ocp skills add`

Copies one or more skills from the global roots a profile cannot see
(`~/.config/opencode`, `~/.opencode`, `~/.claude`, `~/.agents`) into the
profile's `skills/`. A skill is identified by its directory name; the
frontmatter `name:` is accepted too.

```bash
ocp skills add backend graphify
ocp skills add backend graphify --from ~/.claude/skills/graphify
ocp skills add backend --force graphify
```

When the same name exists in more than one root the command refuses to guess and
prints the paths: pick one with `--from <path>`. A skill the profile already has
is skipped unless `--force` replaces it. With no name and a terminal it offers a
picker.

### `ocp <kind> rm`

Removes entries from a profile by frontmatter name or by file name:

```console
$ ocp skills rm backend graphify
```

No entry is removed if any of the names is missing — the command resolves every
target before deleting anything. With no name and a terminal it offers a picker;
every removal asks for confirmation, and `-f` skips the question. Without a
terminal, pass `-f` as well: the confirmation would read an end of input, count
as no, and delete nothing. `--dry-run` lists the targets and stops.


## `ocp current`

Prints the profile used last, which is what the menu preselects and what the `*`
in [`ocp list`](#ocp-list) marks. It fails with `no profile used yet` until a
profile has been opened.


## `ocp path`

Prints the profile's absolute directory, for scripts that need to read its
files:

```console
$ cd "$(ocp path backend)/agent"
```


## `ocp completion`

Generates the autocompletion script for `bash`, `zsh`, `fish` or
`powershell` — `ocp completion zsh`, for example. The
[README](../README.md#autocomplete) carries the line to add to each shell's
configuration.


## `ocp help`

`ocp -h`, `ocp --help` and `ocp help` print the command list and the global
description; `ocp help <command>` prints one command's usage, flags and
examples, the same output as `ocp <command> --help`.
