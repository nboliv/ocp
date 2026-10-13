---
name: pull-request
description: Open a pull request in the ocp repository that follows .github/PULL_REQUEST_TEMPLATE.md. Use whenever asked to create, open, or file a pull request or PR, or to push a branch up for review. Takes the issue number from the branch, refuses when that issue does not exist, derives feat vs fix from the issue label, and enforces a feat|fix(sub-problem) title, an all-English body, and the linked issue.
---

# Pull request

Open a pull request against `nboliv/ocp` that follows the repository's
`.github/PULL_REQUEST_TEMPLATE.md`.

## Rules (non-negotiable)

1. **The issue number comes from the branch, always.** The branch is
   `{type}/issue-{n}` (e.g. `feat/issue-39`). If the branch does not match that
   shape, stop and ask the user — never invent an issue or guess one from the
   commits.
2. **Verify the issue exists, or refuse.** Run
   `gh issue view <n> --repo nboliv/ocp`. If it does not resolve, refuse to
   create the pull request and tell the user the issue is missing. No issue, no
   pull request.
3. **`{type}` is the affected area of the change** (the scope, as in the commit
   history: `profile`, `cli`, `sandbox`, `docs`, …).
4. **Title** must start with `{feat|fix}(sub-problem): {short description of
   what was done}` — for example `fix(profile): keep the old skill when a
   --force replace fails`. The `feat`/`fix` prefix is decided by the issue
   label (see below), not by the branch prefix.
5. **The body is always in English**, whatever language the conversation used.
6. **Always name the issue this closes**, from this repository only, as
   `Closes #<n>`.
7. **The body is the repository's template, always.** Read
   `.github/PULL_REQUEST_TEMPLATE.md` at run time and fill it — never invent a
   body from memory. That file is the single source of truth: a change to it
   needs no change to this skill.

## Decide feat vs fix (issue label)

Read the labels the same way as the worktree skill and pick:

| Issue labels | Prefix |
| --- | --- |
| `enhancement`, no `bug` | `feat` |
| `bug`, no `enhancement` | `fix` |
| neither, or **both** | **stop and ask the user** whether it is a feature or a bug fix |

```sh
n=39                              # from the branch {type}/issue-{n}
labels=$(gh issue view "$n" --repo nboliv/ocp --json labels -q '.labels[].name' | tr 'A-Z' 'a-z')
has_enhan=$(printf '%s\n' "$labels" | grep -qx enhancement && echo 1)
has_bug=$(printf '%s\n' "$labels" | grep -qx bug && echo 1)

if   [ "$has_enhan" ] && [ -z "$has_bug" ]; then prefix=feat
elif [ "$has_bug" ] && [ -z "$has_enhan" ]; then prefix=fix
else echo "ask the user whether this is a feature or a bug fix" >&2; exit 1; fi
```

## Workflow

1. **Resolve the issue from the branch** and verify it (rules 1–2), then derive
   `prefix` from the label (above). Stop and ask on any mismatch.
2. **Read the diff** so the body describes what actually changed:
   `git diff master...HEAD --stat` and `git log master..HEAD`.
3. **Run the checks** the template asks for, at minimum `make lint` and
   `go test -race ./...`.
4. **Push the branch**: `git push -u origin <branch>`.
5. **Fill the template** from `.github/PULL_REQUEST_TEMPLATE.md` verbatim,
   removing only the sections that do not apply, and open the pull request:

   ```bash
   gh pr create --repo nboliv/ocp --base master \
     --title "$prefix(<sub-problem>): <short description>" \
     --body-file <filled-body.md>
   ```

Do not merge. Hand the pull request URL back to the user.

## Template

The body is not defined here. It comes from the repository:
read `.github/PULL_REQUEST_TEMPLATE.md` and use it verbatim, filling every
section with the real change — keep `Closes #<n>`, tick the checkboxes that
hold, and delete only the sections that explicitly do not apply.

If that file is missing, stop and tell the user: the pull request cannot be
opened without the repository's template.
