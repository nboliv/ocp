[← README](../README.md)

# How the isolation works

This is the heart of `ocp`, and the obvious route **does not work**.

## Why `OPENCODE_CONFIG_DIR` is not enough

`OPENCODE_CONFIG_DIR` *adds* a configuration directory — it does not replace the
global one. Measured on opencode 1.18.5, with the variable pointing at an
**empty** directory:

```console
$ OPENCODE_CONFIG_DIR=$(mktemp -d) opencode agent list | grep -cE '^\S+ \('
26        # the 26 global agents are still there
```

The agents in `~/.config/opencode`, those in `~/.opencode` and the skills
brought in by globally installed plugins all keep loading. `--pure` does not fix
it either: it turns external plugins off, but not the configuration directories.

The only knob that moves all those roots at once is **`$HOME`**.

## The shadow HOME

By default, `ocp` builds a synthetic `$HOME` for each profile in
`$OCP_PROFILES_DIR/.homes/<profile>/`. It mirrors the real home through symlinks
— so `git`, `ssh`, `gh` and the rest keep working normally — but swaps exactly
the roots the leak comes from:

```
.homes/backend/
├── .gitconfig -> ~/.gitconfig          # mirrored
├── .ssh       -> ~/.ssh                # mirrored
├── .local     -> ~/.local              # mirrored
├── .agents    -> <the profile>/.agents # SWAPPED
└── .config/
    ├── gh     -> ~/.config/gh          # mirrored
    └── opencode -> <the profile>       # SWAPPED
                                        # .opencode and .claude: absent
```

Data and cache still point at the real directories through `XDG_DATA_HOME` and
`XDG_CACHE_HOME` — authentication, sessions and the OpenCode database are
shared across profiles by default. V1 also shares state; V2 overrides
`XDG_STATE_HOME` with a profile-private service root so it cannot connect to
the global V2 server. Use [isolated data](#isolated-data-one-account-per-profile)
to separate V2 sessions and database as well.

The shadow HOME is rebuilt on every run (new links come in, stale ones go out),
so it never drifts out of sync with your real home. V2's private service state
is also stored under that path; deleting it does not touch the real home.

## Isolated data: one account per profile

Sharing is the default: switching profiles changes the agents, the skills and
the plugins — not your account nor what you have already discussed. For the
cases where that is not enough (a work account and a personal one on the same
machine, say), a profile can ask for data of its own:

```bash
ocp new personal --isolate-data     # new profile, new account
ocp import work --isolate-data      # imports the global config and inherits the current login
ocp clone work experiment           # the clone inherits the source's mode
```

The profile gets an `XDG_DATA_HOME` of its own in
`$OCP_PROFILES_DIR/.data/<profile>`, and with it separate credentials, sessions,
history and database:

```console
$ ocp exec personal -- opencode auth list
┌  Credentials ~/.config/opencode-profiles/.data/personal/opencode/auth.json
└  0 credentials

$ ocp exec backend -- opencode auth list
┌  Credentials ~/.local/share/opencode/auth.json
└  1 credentials
```

What changes in each mode:

| | Shared (default) | Isolated (`--isolate-data`) |
| --- | --- | --- |
| Account / `auth.json` | the usual one | the profile's alone |
| Sessions and history | common to every profile | the profile's alone |
| Agents, skills, plugins | already isolated by the shadow HOME | same |
| Cost | none | a new login, a separate history and re-done downloads |

`import` and `clone` copy the source's credentials (only `auth.json` and
`account.json` — never the history) so the profile is not born logged out.
Nothing is overwritten: a profile that already has a credential keeps its own.

To turn it off, delete the `.ocp-data` file inside the profile (or clone with
`--share-data`). The data stays in `.data/<profile>`, waiting. `ocp rm`, on the
other hand, deletes all of it — and says so in the confirmation, because it is a
profile's only irreplaceable content:

```console
$ ocp rm personal
the following will be deleted:
  /Users/you/.config/opencode-profiles/personal
  /Users/you/.config/opencode-profiles/.data/personal  (the profile's credentials, sessions and history)
delete? [y/N]:
```

## The result

```console
$ opencode debug skill | jq length          # global install
24

$ ocp open new-profile debug skill | jq length   # isolated profile
1                                           # only the built-in skill
```

A new profile does not see superpowers, ponytail, the Claude Code skills, nor
anything from `~/.opencode`. It is exactly what you want in order to install
different plugins in each profile and test them without interference:

```bash
ocp new test-plugin-x
# edit the profile's opencode.json to install only plugin X
ocp open test-plugin-x
```

## Skills installed with `npx skills`

[Vercel's skills CLI](https://github.com/vercel-labs/skills) installs with `-g`
into `~/.agents/skills/`, and OpenCode reads that root as
`~/.agents/**/SKILL.md` — even if you did not mark opencode as a target agent at
install time. It is the convention shared between agents.

That is why `.agents` is isolated like the other three roots, but with one
difference: instead of disappearing, it **points inside the profile**. Since the
installer resolves the global directory from `$HOME` (verified: with `HOME`
swapped it answers *"No global skills found"*), running it under the shadow HOME
installs into the profile:

```console
$ ocp exec backend -- npx skills add mattpocock/skills -g -a opencode -s code-review -y
ocp: npx skills add mattpocock/skills -g ... (HOME of profile "backend")
  ✓ code-review (copied)
    → ~/.agents/skills/code-review          # = <profile>/.agents/skills/

$ ocp open backend debug skill | grep location
"location": ".../.homes/backend/.agents/skills/code-review/SKILL.md"

$ ocp open other-profile debug skill | grep -c location
0                                            # no other profile sees it
```

The real directory lives in `<profile>/.agents/`, not in the shadow HOME — so
`ocp clone` carries the skills along, `ocp rm` deletes them with the profile,
and the shadow HOME stays nothing but disposable symlinks.

Two things `ocp exec` does **not** do:

- **It does not isolate skills alone.** The shadow HOME applies to the whole
  command: `ocp exec X -- claude` would run Claude Code with an empty
  `~/.claude`. And if you ask `skills` to install into agents such as Cursor or
  Copilot (`-a cursor`), it really does write into `~/.cursor/skills` — those
  folders are mirrored, because they have nothing to do with OpenCode.
- **It does not feed `ocp skills`.** `ocp skills <profile>` lists the profile's
  `skill/` and `skills/`; what comes from `npx skills` lives in `.agents/skills/`
  and is managed by that CLI itself
  (`ocp exec <profile> -- npx skills list -g`). `ocp clear` does not touch it
  either.

## Bringing a global skill into a profile

A profile does not see the machine's skills — that is the point of the
isolation. `ocp skills add` copies one from the global roots into the profile:

```console
$ ocp skills add backend graphify
added graphify: ~/.claude/skills/graphify -> ~/.config/opencode-profiles/backend/skills/graphify

$ ocp skills backend
graphify   Builds a knowledge graph from any input
```

The four roots a profile cannot see are searched (`~/.config/opencode`,
`~/.opencode`, `~/.claude`, `~/.agents`). A name that exists in more than one is
never guessed: the command lists the candidate paths and asks for
`--from <path>`. With no name and a terminal it shows a picker. The whole
directory is copied, and `ocp skills`, `ocp skills rm` and `ocp clear` treat it
like any other profile skill.

## The gap: the working directory

The shadow HOME closes everything OpenCode looks for starting at `$HOME`. But
there is a second discovery path, **anchored on the working directory**: walking
up from the `cwd`, OpenCode reads `.claude/skills/**/SKILL.md` and
`.agents/**/SKILL.md` from every directory along the way, plus the `.opencode/`
at the project root. Because those directories are found by a relative path,
swapping `$HOME` does not hide them.

In practice it only bites in one case: **opening opencode from inside your
home**. Then the home becomes "the project", and `~/.claude/skills` and
`~/.opencode` come in as project skills. Measured on opencode 1.18.10:

| Where you open `ocp` | Skills loaded |
| --- | --- |
| A git repository | only the built-in one — full isolation |
| Anywhere outside the home | only the built-in one |
| `~`, or a folder inside the home with no git repo above it | your global skills leak in |

The walk stops at the directory containing `.git` — and only there; a lone
`.opencode/` does not stop it. In other words: **working inside a versioned
project, there is no leak**. When `ocp` detects the bad case, it warns before
opening:

```console
$ cd ~ && ocp open backend
ocp: warning: the current directory is your home.
ocp: opencode will treat /Users/you as the project root and load ~/.claude,
ocp: ~/.agents and ~/.opencode from there,
ocp: breaking the profile isolation. Open ocp from inside the project.
```

To silence it: `export OCP_NO_CWD_WARNING=1`. To **close** it, use
[strict mode](#strict-mode-closing-the-gap).

## Strict mode: closing the gap

In V1, `OPENCODE_DISABLE_PROJECT_CONFIG=1` on its own removes only `.opencode/`, which
is why it was not enough. But it has a companion:
`OPENCODE_DISABLE_EXTERNAL_SKILLS=1` turns off reading `.claude/skills` **and**
`.agents/skills`, whether they come from the `cwd` or from the home. Together,
the two close every path anchored on the working directory.

A strict V1 profile opens with both on. Measured on opencode 1.18.10, in the worst
case — a directory inside the home, with no git repository above it:

```console
$ ocp open measure debug skill | jq length    # ordinary profile
37

$ ocp open strict debug skill | jq length     # strict profile
1                                        # only the built-in one
```

Turn it on per profile, per run, or for everything:

```bash
ocp new review --strict      # the profile is born strict (.ocp-strict marker)
ocp open --strict backend    # just this once
export OCP_STRICT=1          # for every profile
```

The mode is orthogonal to the shadow HOME: one closes what OpenCode looks for
starting at `$HOME`, the other what it looks for walking up from the `cwd`. It
applies in `--shared` mode too.

The following behavior and cost table are V1-specific. **The cost is real**, and
that is why the mode is opt-in:

| | Ordinary profile | Strict profile |
| --- | --- | --- |
| `.claude`, `.agents`, `.opencode` from the `cwd` | load | ignored |
| The project's `.opencode/` (legitimate config) | applies | ignored |
| The profile's skills in `.agents/skills` (via `npx skills`) | load | **ignored** |
| The profile's `agent/`, `skills/`, `command/`, `plugin/` | load | load |

The third row is the one that stings: the OpenCode key does not tell the sources
apart, so it turns off the skills the profile itself installed along with the
rest. `ocp show` and `ocp doctor` warn when that is happening:

```console
$ ocp doctor
profiles:
  [warn]  review — 1 agent, 0 skills, 0 commands, 0 plugins; strict; shared data
          strict mode ignores 1 skill from .agents/skills
          code-review
          move them into the profile's skills/, or turn strict mode off
```

Whoever uses strict mode and wants skills of their own should keep them in
`<profile>/skills/`, which keeps loading normally.

That behavior is V1-specific. V2 only receives the documented
`OPENCODE_DISABLE_PROJECT_CONFIG`; its docs do not confirm the external-skills
variable, so `ocp doctor` warns when strict mode is enabled for V2.

## Going back to the old mode

If you want the layering behaviour — the profile added on top of the global
configuration, with no shadow `HOME`:

```bash
ocp open --shared backend   # one-off
export OCP_SHARED_HOME=1    # permanent
```

In that mode `ocp` only sets `OPENCODE_CONFIG_DIR`, as it used to.

## About the process

`ocp` builds the environment and **replaces its own process** with `opencode`
(`syscall.Exec`), so signals, `stdin`/`stdout` and the exit code behave as if
you had called `opencode` directly — `ocp` does not sit in the middle. If the
`exec` fails, there is a fallback through `os/exec` that propagates the exit
code.

Per-project configuration (`opencode.json` or `.opencode/` at the repository
root) still applies on top of the profile, in both modes — except in
[strict mode](#strict-mode-closing-the-gap), which is precisely what ignores it.
The full precedence is at <https://opencode.ai/docs/config/>.

## Labelling the window

Before opening, `ocp` puts the profile name on the window — four open tabs stop
being a riddle. Where it writes matters: OpenCode itself manages the terminal
title while it runs, so a title written by `ocp` would be replaced right
afterwards. That is why the primary path is the **tmux window name**
(`tmux rename-window`), which is a different channel and survives; outside tmux,
`ocp` writes the ANSI title as a best effort.

It is all optional and silent: any failure is ignored, because renaming a window
must never keep a profile from opening. To turn it off: `--no-rename` or
`export OCP_NO_RENAME=1`.
