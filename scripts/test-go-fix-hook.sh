#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
repo=$tmp/repo
mkdir -p "$repo/.githooks" "$repo/scripts" "$repo/pkg-a" "$repo/pkg-b"
cp "$root/Makefile" "$repo/Makefile"
cp "$root/.githooks/pre-commit" "$repo/.githooks/pre-commit"
cp "$root/scripts/go-fix.sh" "$repo/scripts/go-fix.sh"
cat > "$repo/go.mod" <<'EOF'
module example.com/hook

go 1.26.0
EOF
cat > "$repo/pkg-a/a.go" <<'EOF'
package a

func has(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}
EOF
sed 's/package a/package b/' "$repo/pkg-a/a.go" > "$repo/pkg-b/b.go"

git -C "$repo" init -q -b master
git -C "$repo" config user.name test
git -C "$repo" config user.email test@example.invalid
git -C "$repo" add .
git -C "$repo" commit -qm base
git -C "$repo" switch -qc feature

echo '// staged edit' >> "$repo/pkg-a/a.go"
git -C "$repo" add pkg-a/a.go
echo '// unstaged edit' >> "$repo/pkg-a/a.go"
staged_before=$(git -C "$repo" diff --cached --binary | shasum -a 256)
worktree_before=$(cat "$repo/pkg-a/a.go")
if (cd "$repo" && .githooks/pre-commit) >"$tmp/refused.log" 2>&1; then
	echo 'expected hook to refuse an unstaged target file' >&2
	exit 1
fi
test "$staged_before" = "$(git -C "$repo" diff --cached --binary | shasum -a 256)"
test "$worktree_before" = "$(cat "$repo/pkg-a/a.go")"
grep -q 'refusing to rewrite pkg-a/a.go because it has unstaged edits' "$tmp/refused.log"

git -C "$repo" restore --worktree -- pkg-a/a.go
(cd "$repo" && .githooks/pre-commit)
git -C "$repo" show :pkg-a/a.go | grep -q 'slices.Contains(names, want)'
git -C "$repo" diff --quiet -- pkg-b/b.go
git -C "$repo" diff --quiet
git -C "$repo" commit -qm 'feature fix'

echo '// already modern' >> "$repo/pkg-a/a.go"
git -C "$repo" add pkg-a/a.go
staged_before=$(git -C "$repo" diff --cached --binary | shasum -a 256)
(cd "$repo" && .githooks/pre-commit)
test "$staged_before" = "$(git -C "$repo" diff --cached --binary | shasum -a 256)"
git -C "$repo" commit -qm 'already modern'

git -C "$repo" switch -q master
echo docs > "$repo/README.md"
git -C "$repo" add README.md
(cd "$repo" && .githooks/pre-commit)
git -C "$repo" show :pkg-a/a.go | grep -q 'slices.Contains(names, want)'
git -C "$repo" show :pkg-b/b.go | grep -q 'slices.Contains(names, want)'
git -C "$repo" diff --quiet

echo 'go-fix hook tests passed'
