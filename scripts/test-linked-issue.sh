#!/usr/bin/env bash
# Replays the `linked issue` check against canned `closingIssuesReferences`
# pages, so the pull-request gate can be exercised without opening a pull
# request. The step script is extracted from the workflow, exactly as the job
# runs it.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
step=$tmp/step.sh
log=$tmp/calls

awk '
	/^        run: \|$/ { capture = 1; next }
	capture && /^          / { sub(/^          /, ""); print; next }
	capture && /^[[:space:]]*$/ { print ""; next }
	capture { exit }
' "$root/.github/workflows/linked-issue.yml" >"$step"
if [ ! -s "$step" ]; then
	echo "could not extract the step script from linked-issue.yml" >&2
	exit 1
fi

mkdir -p "$tmp/bin"
cat >"$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
# Replay one page of `closingIssuesReferences`; LINKED_FIXTURE picks which.
set -euo pipefail
printf '%s\n' "$*" >>"$GH_STUB_LOG"

after=""
jq_filter=""
while [ $# -gt 0 ]; do
	case "$1" in
	-f|--field|-F|--field-file)
		case "$2" in after=*) after=${2#after=} ;; esac
		shift 2
		;;
	--jq)
		jq_filter=$2
		shift 2
		;;
	*) shift ;;
	esac
done

closed_page() { # 50 closed references, with a next page behind them
	local i sep=""
	printf '{"data":{"repository":{"pullRequest":{"closingIssuesReferences":{"pageInfo":{"hasNextPage":true,"endCursor":"c1"},"nodes":['
	for i in $(seq 100 149); do
		printf '%s{"number":%d,"state":"CLOSED","repository":{"nameWithOwner":"nboliv/ocp"}}' "$sep" "$i"
		sep=","
	done
	printf ']}}}}}\n'
}

case "${LINKED_FIXTURE:-open-first}" in
open-first)
	payload='{"data":{"repository":{"pullRequest":{"closingIssuesReferences":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[{"number":77,"state":"OPEN","repository":{"nameWithOwner":"nboliv/ocp"}}]}}}}}'
	;;
open-second)
	if [ -n "$after" ]; then
		payload='{"data":{"repository":{"pullRequest":{"closingIssuesReferences":{"pageInfo":{"hasNextPage":false,"endCursor":"c2"},"nodes":[{"number":77,"state":"OPEN","repository":{"nameWithOwner":"nboliv/ocp"}}]}}}}}'
	else
		payload=$(closed_page)
	fi
	;;
closed-only)
	payload='{"data":{"repository":{"pullRequest":{"closingIssuesReferences":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[{"number":149,"state":"CLOSED","repository":{"nameWithOwner":"nboliv/ocp"}}]}}}}}'
	;;
none)
	payload='{"data":{"repository":{"pullRequest":{"closingIssuesReferences":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[{"number":5,"state":"OPEN","repository":{"nameWithOwner":"other/repo"}}]}}}}}'
	;;
*)
	echo "unknown LINKED_FIXTURE: $LINKED_FIXTURE" >&2
	exit 1
	;;
esac

if [ -n "$jq_filter" ]; then
	printf '%s' "$payload" | jq -r "$jq_filter"
else
	printf '%s\n' "$payload"
fi
EOF
chmod +x "$tmp/bin/gh"

fails=0
last_out=""
run_case() { # name fixture author want_exit want_text
	local name=$1 fixture=$2 author=$3 want_exit=$4 want=$5
	local out status
	: >"$log"
	set +e
	out=$(PATH="$tmp/bin:$PATH" GH_REPO=nboliv/ocp PR=72 AUTHOR_TYPE="$author" \
		LINKED_FIXTURE="$fixture" GH_STUB_LOG="$log" bash "$step" 2>&1)
	status=$?
	set -e
	last_out=$out
	if [ "$status" -ne "$want_exit" ]; then
		echo "FAIL $name: expected exit $want_exit, got $status" >&2
		printf '%s\n' "$out" >&2
		fails=$((fails + 1))
		return
	fi
	case "$out" in
	*"$want"*) ;;
	*)
		echo "FAIL $name: expected output containing: $want" >&2
		printf '%s\n' "$out" >&2
		fails=$((fails + 1))
		return
		;;
	esac
	echo "ok   $name"
}

run_case "open issue on the first page" open-first User 0 "linked open issue(s): 77"
run_case "open issue past the first page" open-second User 0 "linked open issue(s): 77"
if ! grep -q 'after=c1' "$log"; then
	echo "FAIL open issue past the first page: the next page was never requested" >&2
	fails=$((fails + 1))
fi
run_case "closed references only" closed-only User 1 "closes only closed issues"
rows=$(printf '%s\n' "$last_out" | awk '/^  #/ { n++ } END { print n + 0 }')
if [ "$rows" -ne 1 ]; then
	echo "FAIL closed references only: expected one listed reference, got $rows" >&2
	printf '%s\n' "$last_out" >&2
	fails=$((fails + 1))
fi
run_case "no reference in this repository" none User 1 "no issue is linked"
run_case "bot author" open-first Bot 0 "no linked issue required"
if [ -s "$log" ]; then
	echo "FAIL bot author: the check queried the API" >&2
	fails=$((fails + 1))
fi

if [ "$fails" -ne 0 ]; then
	echo "$fails case(s) failed" >&2
	exit 1
fi
echo 'linked-issue tests passed'
