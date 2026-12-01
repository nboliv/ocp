# Remote Profile Export and Import Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add local tarball export plus tarball, HTTPS, and gh-source import with validation and JSON reporting.

**Architecture:** Keep archive mechanics in `internal/profile`, where existing skip/copy rules live; keep source fetching and CLI presentation in `internal/cli`. Imports unpack into a temporary directory, validate profile shape, then reuse `Store.Import` for atomic destination creation and existing option handling.

**Tech Stack:** Go standard library tar/gzip/http/json/os/exec plus Cobra.

---

### Task 1: Archive primitives

**Files:**
- Create: `internal/profile/export.go`
- Modify: `internal/profile/profile.go`
- Test: `internal/profile/export_test.go`

- [ ] Add `Store.Export(name string, w io.Writer) error`, writing `ocp-export.json` and walking the profile while skipping `node_modules`, `.git`, `.homes`, and `.data`; preserve regular files, directories, and symlinks without following links.
- [ ] Add tar.gz extraction helper and profile validation requiring `opencode.json` or one recognized singular/plural kind directory.
- [ ] Test manifest, excluded paths, symlinks, malformed archives, and validation failure without destination changes.

### Task 2: CLI export

**Files:**
- Modify: `internal/cli/commands.go`
- Modify: `internal/cli/root.go`
- Test: `internal/cli/manage_test.go`

- [ ] Add `ocp export <profile> [-o path] [--json]`, defaulting to `<profile>.tar.gz`, writing archive bytes and reporting path/bytes as JSON when requested.
- [ ] Register command and test round-trip archive contents plus JSON output.

### Task 3: Remote/local import sources

**Files:**
- Modify: `internal/cli/manage.go`
- Modify: `internal/cli/manage_test.go`

- [ ] Resolve `--from` in order: local directory, local `.tar.gz`, HTTPS URL, then `gh:` shorthand via shallow `git clone` into a temporary directory; reject non-HTTPS URLs.
- [ ] Extract/validate archives before calling existing `Store.Import`; support gh subpaths and optional refs while cleaning temporary files.
- [ ] Preserve `--isolate-data`, `--share-data`, and `--strict`, duplicate detection, and existing directory imports.
- [ ] Test archive import, invalid archive, HTTPS via local test server, gh parsing with a fake git executable, and duplicate safety.

### Task 4: Verification

- [ ] Run focused profile and CLI tests.
- [ ] Run `go test ./...`, `go vet ./...`, inspect diff, and commit with `feat: add profile export and remote import`.
