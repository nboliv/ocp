#!/usr/bin/env bash
set -euo pipefail

fail() {
	echo "go-fix: $*" >&2
	exit 1
}

[[ $# == 1 ]] || fail "usage: $0 apply|check"
mode=$1
[[ $mode == apply || $mode == check ]] || fail "unknown mode: $mode"

root=$(git rev-parse --show-toplevel)
cd "$root"

scope=staged
if [[ ${GITHUB_EVENT_NAME:-} == pull_request ]]; then
	base=$(git merge-base origin/master HEAD) || fail "cannot find merge-base with origin/master; fetch full history"
	changed=$(git diff --no-renames --name-only --diff-filter=ACMRD "$base" HEAD -- '*.go') || fail "cannot list pull request changes"
	scope=diff
elif [[ ${GITHUB_EVENT_NAME:-} == push && ${GITHUB_REF:-} == refs/heads/master ]] ||
	[[ ${GITHUB_EVENT_NAME:-} != pull_request && $(git branch --show-current) == master ]]; then
	packages=(./...)
	scope=all
else
	changed=$(git diff --cached --no-renames --name-only --diff-filter=ACMRD -- '*.go') || fail "cannot list staged changes"
	# A staged-only scope reports success once the change is committed, so check
	# also covers the branch's merge-base range. Apply keeps the staged scope: it
	# restages what the commit touches and must not rewrite committed files.
	if [[ $mode == check ]] && base=$(git merge-base origin/master HEAD 2>/dev/null); then
		branch_changed=$(git diff --no-renames --name-only --diff-filter=ACMRD "$base" HEAD -- '*.go') || fail "cannot list branch changes"
		changed=$(printf '%s\n%s\n' "$changed" "$branch_changed" | sort -u)
	fi
fi

if [[ $scope != staged && $scope != diff ]]; then
	:
elif [[ -z ${changed:-} ]]; then
	echo "go-fix: no changed Go packages"
	exit 0
else
	dirs=$(printf '%s\n' "$changed" | while IFS= read -r path; do
		[[ -n $path ]] || continue
		dir=${path%/*}
		[[ $dir == "$path" ]] && dir=.
		printf '%s\n' "$dir"
	done | sort -u)
	packages=()
	while IFS= read -r dir; do
		[[ -n $dir ]] || continue
		# A deletion can leave no package behind; `go fix` fails on a dir with no Go files.
		ls "$dir"/*.go >/dev/null 2>&1 || continue
		packages+=("./$dir")
	done <<< "$dirs"
	((${#packages[@]})) || { echo "go-fix: no changed Go packages"; exit 0; }
fi

if [[ $mode == check ]]; then
	if ! output=$(go fix -diff "${packages[@]}"); then
		printf '%s\n' "$output" >&2
		exit 1
	fi
	if [[ -n $output ]]; then
		printf '%s\n' "$output"
		exit 1
	fi
	exit 0
fi

if ! preview=$(go fix -diff "${packages[@]}"); then
	printf '%s\n' "$preview" >&2
	exit 1
fi
[[ -n $preview ]] || exit 0

files=()
while IFS= read -r line; do
	[[ $line == ---\ *\ \(old\) ]] || continue
	path=${line#--- }
	path=${path% (old)}
	[[ $path == "$root"/* ]] || fail "unexpected go fix path: $path"
	file=${path#"$root"/}
	if ! git ls-files --error-unmatch -- "$file" >/dev/null 2>&1; then
		fail "refusing to stage untracked file $file"
	fi
	if ! git diff --quiet -- "$file"; then
		fail "refusing to rewrite $file because it has unstaged edits"
	fi
	files+=("$file")
done <<< "$preview"
((${#files[@]})) || fail "go fix reported changes but no files could be identified"

go fix "${packages[@]}"
git add -- "${files[@]}"
