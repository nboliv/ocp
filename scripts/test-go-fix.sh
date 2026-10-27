#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
repo=$tmp/repo
mkdir -p "$repo/scripts" "$repo/pkg-a" "$repo/pkg-b" "$tmp/bin"
cp "$root/Makefile" "$repo/Makefile"
cp "$root/scripts/go-fix.sh" "$repo/scripts/go-fix.sh"
cat > "$repo/pkg-a/a.go" <<'EOF'
package a
EOF
cat > "$repo/pkg-b/b.go" <<'EOF'
package b
EOF

git -C "$repo" init -q -b master
git -C "$repo" config user.name test
git -C "$repo" config user.email test@example.invalid
git -C "$repo" add .
git -C "$repo" commit -qm base
git -C "$repo" update-ref refs/remotes/origin/master HEAD
git -C "$repo" switch -qc feature

cat > "$tmp/bin/go" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$GOFIX_CALLS"
if [ "$1" = fix ] && [ "$2" = -diff ]; then
	shift 2
	for pkg do
		if [ "${FAKE_PENDING_PACKAGE:-}" = "$pkg" ] || { [ "$pkg" = ./... ] && [ -n "${FAKE_PENDING_PACKAGE:-}" ]; }; then
			printf '%s\n' "--- $PWD/${FAKE_PENDING_FILE:-pkg-a/a.go} (old)" '+++ changed (new)' '@@ -1 +1 @@' '-old' '+new'
			break
		fi
	done
fi
EOF
chmod +x "$tmp/bin/go"
export PATH="$tmp/bin:$PATH" GOFIX_CALLS="$tmp/calls"

echo change >> "$repo/pkg-a/a.go"
git -C "$repo" add pkg-a/a.go
: > "$GOFIX_CALLS"
(cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a make -s fix)
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"
grep -Fxq 'fix ./pkg-a' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && make -s fix-check)
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a make -s fix-check); then
	echo 'expected pending fixes to fail fix-check' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"
git -C "$repo" commit -qm 'change package a'

: > "$GOFIX_CALLS"
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-b GITHUB_EVENT_NAME=pull_request make -s fix-check); then
	:
else
	echo 'untouched PR package should not fail fix-check' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"
if grep -q 'pkg-b' "$GOFIX_CALLS"; then
	echo 'PR check included an untouched package' >&2
	exit 1
fi

: > "$GOFIX_CALLS"
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a GITHUB_EVENT_NAME=pull_request make -s fix-check); then
	echo 'expected pending PR fix to fail' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/master make -s fix-check)
grep -Fxq 'fix -diff ./...' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/master make -s fix-check); then
	echo 'expected pending master fix to fail' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./...' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a GITHUB_EVENT_NAME=push GITHUB_REF=refs/heads/master make -s fix)
grep -Fxq 'fix -diff ./...' "$GOFIX_CALLS"
grep -Fxq 'fix ./...' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && git switch -q master && make -s fix-check)
grep -Fxq 'fix -diff ./...' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && git switch -q feature && git reset -q)
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-a make -s fix-check); then
	echo 'expected a committed branch change with pending fixes to fail fix-check' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./pkg-a' "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && make -s fix)
test ! -s "$GOFIX_CALLS"

: > "$GOFIX_CALLS"
(cd "$repo" && git switch -q master && git switch -qc empty-branch && echo note > note.txt && git add note.txt && make -s fix-check)
test ! -s "$GOFIX_CALLS"

(cd "$repo" && git switch -q master)
mkdir -p "$repo/pkg-e"
printf 'package e\n' > "$repo/pkg-e/e.go"
printf 'package e\n' > "$repo/pkg-e/e2.go"
git -C "$repo" add pkg-e
git -C "$repo" commit -qm 'add package e'
git -C "$repo" update-ref refs/remotes/origin/master HEAD
git -C "$repo" switch -qc deletion-only
git -C "$repo" rm -q pkg-e/e2.go

: > "$GOFIX_CALLS"
if (cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-e make -s fix-check); then
	echo 'expected a deletion-only change to check the surviving package' >&2
	exit 1
fi
grep -Fxq 'fix -diff ./pkg-e' "$GOFIX_CALLS"

git -C "$repo" rm -qr pkg-e
: > "$GOFIX_CALLS"
(cd "$repo" && FAKE_PENDING_PACKAGE=./pkg-e make -s fix-check)
if grep -q 'pkg-e' "$GOFIX_CALLS"; then
	echo 'a fully deleted package should be skipped' >&2
	exit 1
fi

grep -q 'go 1\.26\.0' "$root/CONTRIBUTING.md"
grep -q 'make fix-check' "$root/CONTRIBUTING.md"
grep -q 'Go modernizer' "$root/CONTRIBUTING.md"
grep -q 'pinned-action' "$root/CONTRIBUTING.md"
grep -q 'Go 1\.26 toolchain' "$root/README.md"
grep -q 'toolchain Go 1\.26' "$root/README.pt-BR.md"

echo 'go-fix scope tests passed'
