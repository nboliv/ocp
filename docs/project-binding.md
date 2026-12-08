[← README](../README.md)

# Project binding

The "current profile" (`.current`) is global state: two tabs in different
projects fight over the same record, and whoever opened last decides what a bare
`ocp` is going to do. An `.ocp` file at the project root ties the profile to
**where you work**, not to the clock:

```console
$ cd ~/projects/api
$ ocp bind backend
/Users/you/projects/api bound to profile "backend" (/Users/you/projects/api/.ocp)

$ cd src/billing
$ ocp                      # no menu, no ambiguity
ocp: profile "backend" (binding in /Users/you/projects/api/.ocp)
```

The search walks up from the current directory and stops at the repository root,
so the `.ocp` at the root applies to the whole project. Commit it to share the
profile with your team, or add it to `.gitignore` to keep it to yourself.

The full order of selection, when the command carries no name:

1. the project's `.ocp`;
2. the `OCP_PROFILE` variable;
3. the interactive menu, with the last used profile as the default.

A binding pointing at a profile that no longer exists becomes an explicit error
— both at launch and in `ocp doctor` — instead of silently falling back to the
menu.
