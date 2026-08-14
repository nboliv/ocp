# Security Policy

## Supported versions

`ocp` is developed on `master`, and fixes land there. Only the latest release is
supported.

## Reporting a vulnerability

**Please do not open a public issue for a security problem.**

Use GitHub's private vulnerability reporting:
<https://github.com/nboliv/ocp/security/advisories/new>

Include what you have — a description, the steps to reproduce, and the affected
version (`ocp --version`). You can expect an acknowledgement within a few days;
this is a small project maintained in spare time, so please be patient with the
fix timeline.

## What is in scope

`ocp` runs locally and handles configuration directories and, for profiles with
isolated data, OpenCode credentials. The interesting classes of bug are:

- **Isolation escapes.** A profile that reads or writes global configuration it
  should not see (`~/.config/opencode`, `~/.opencode`, `~/.claude`,
  `~/.agents`), or a profile that reads another profile's data.
- **Writes into the real home.** The shadow HOME contains only symlinks;
  anything that makes `ocp` delete or overwrite a real file in `$HOME` is a bug.
- **Credential exposure.** `auth.json` and `account.json` are copied with the
  source's permissions and never overwritten. A path that widens permissions,
  leaks a credential into another profile, or prints one is a bug.
- **Path traversal.** Profile names become directories under the profiles root;
  a name that escapes that root is a bug (`profile.ValidateName` is the guard).
- **Argument injection into the launched process.** `ocp` builds the environment
  and `exec`s `opencode`; anything that lets a profile's files inject arguments
  or environment into that call is a bug.

## What is not in scope

- The behaviour of `opencode` itself — report those to
  [the OpenCode project](https://github.com/sst/opencode).
- `ocp exec` running an arbitrary command you asked it to run. It deliberately
  executes what you pass it, under the profile's shadow HOME.
- An attacker who already has write access to your profiles directory or your
  home. `ocp` trusts the local filesystem; the trust boundary is the user
  account.
- Configuration that a user deliberately points at a hostile directory
  (`OCP_PROFILES_DIR`, `--from`, `.ocp-bin`).

## Security properties worth knowing

- A project's `.ocp` file names a profile and nothing else. The name is
  validated (`profile.ValidateName`) and must resolve to an existing profile
  under the profiles root, so cloning a hostile repository cannot make `ocp`
  read configuration from, or execute a binary at, an arbitrary path. The
  per-profile binary (`.ocp-bin`) lives inside the profile, never in the
  project.
- Shadow HOMEs (`.homes/`) and isolated-data directories (`.data/`) are created
  with mode `0700`. The profile directories themselves are `0755`: on a shared
  machine other users can read a profile's agents and skills, but not its
  credentials or sessions.
- Credential files keep the source's permissions when copied — OpenCode's
  `auth.json` is `0600` and stays that way.
- `ocp rm` deletes a profile's isolated data along with the profile, and says so
  in the confirmation. `--dry-run` shows what would go without deleting.
- The shadow HOME's pruning only ever removes symlinks it would have created
  itself, never real files or directories.
