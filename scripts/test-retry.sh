#!/usr/bin/env bash
# Replays the `retry` workflow's step against canned job listings, so the
# re-queue rule can be exercised without a run that lost the macOS queue. The
# step script is extracted from the workflow, exactly as the job runs it.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
workflow=$root/.github/workflows/retry.yml
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
step=$tmp/step.sh
log=$tmp/calls

awk '
	/^        run: \|$/ { capture = 1; next }
	capture && /^          / { sub(/^          /, ""); print; next }
	capture && /^[[:space:]]*$/ { print ""; next }
	capture { exit }
' "$workflow" >"$step"
if [ ! -s "$step" ]; then
	echo "could not extract the step script from retry.yml" >&2
	exit 1
fi

mkdir -p "$tmp/bin"
cat >"$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
# Serves the run's job listing and records the re-queue calls. RETRY_FIXTURE
# picks the listing.
set -euo pipefail
printf '%s\n' "$*" >>"$GH_STUB_LOG"

method=GET
jq_filter=""
url=""
paginate=0
while [ $# -gt 0 ]; do
	case "$1" in
	--jq)
		jq_filter=$2
		shift 2
		;;
	--method)
		method=$2
		shift 2
		;;
	--paginate)
		paginate=1
		shift
		;;
	*)
		url=$1
		shift
		;;
	esac
done

if [ "$method" = POST ]; then
	case "$url" in
	*/actions/jobs/*/rerun)
		# RETRY_REFUSE=1 makes the API reject the re-queue, as a run whose
		# attempt cap or permissions refuse the call would.
		if [ -n "${RETRY_REFUSE:-}" ]; then
			echo "gh: HTTP 403" >&2
			exit 1
		fi
		printf '{"id":1}\n'
		;;
	*)
		echo "unexpected POST: $url" >&2
		exit 1
		;;
	esac
	exit 0
fi

if [ "$paginate" -ne 1 ]; then
	echo "gh: expected --paginate on GET $url" >&2
	exit 1
fi

page2=""
case "${RETRY_FIXTURE:-starved}" in
# The API is down: the step must fail rather than report a quiet no-op.
api-error)
	echo "gh: HTTP 500" >&2
	exit 1
	;;
# The macOS jobs never got a runner; the Linux ones ran and passed.
starved)
	payload='{"jobs":[
		{"id":11,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":12,"conclusion":"cancelled","steps":[]},
		{"id":13,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":14,"conclusion":"cancelled","steps":[]}]}'
	;;
# Starved jobs spread across two API pages: both pages must be re-queued.
starved-paged)
	payload='{"jobs":[
		{"id":11,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":12,"conclusion":"cancelled","steps":[]}]}'
	page2='{"jobs":[
		{"id":43,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":44,"conclusion":"cancelled","steps":[]}]}'
	;;
# Skipped and neutral jobs alongside a starved job are still eligible.
skipped-and-neutral)
	payload='{"jobs":[
		{"id":61,"conclusion":"skipped","steps":[]},
		{"id":62,"conclusion":"neutral","steps":[{"name":"check"}]},
		{"id":63,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":64,"conclusion":"cancelled","steps":[]}]}'
	;;
# No cancelled job at all: nothing to retry.
no-cancelled)
	payload='{"jobs":[
		{"id":71,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":72,"conclusion":"skipped","steps":[]}]}'
	;;
# A real failure: re-queueing the jobs it collateral-cancelled would not help.
failed)
	payload='{"jobs":[
		{"id":21,"conclusion":"failure","steps":[{"name":"go test"}]},
		{"id":22,"conclusion":"cancelled","steps":[]}]}'
	;;
# A real failure on the second page must prevent re-queueing page 1's starved job.
failed-second-page)
	payload='{"jobs":[
		{"id":11,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":12,"conclusion":"cancelled","steps":[]}]}'
	page2='{"jobs":[
		{"id":21,"conclusion":"failure","steps":[{"name":"go test"}]}]}'
	;;
# A job that timed out after it started is a real failure too, whatever
# conclusion it carries.
timed-out)
	payload='{"jobs":[
		{"id":51,"conclusion":"timed_out","steps":[{"name":"go test"}]},
		{"id":52,"conclusion":"cancelled","steps":[]}]}'
	;;
# Cancelled mid-step: a human pressed the button, the runner did exist.
all-ran)
	payload='{"jobs":[
		{"id":31,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":32,"conclusion":"cancelled","steps":[{"name":"go test"}]}]}'
	;;
# One job lost the queue beside one that was cancelled after it started: the
# retry only applies when every cancelled job never started.
mixed)
	payload='{"jobs":[
		{"id":41,"conclusion":"cancelled","steps":[]},
		{"id":42,"conclusion":"cancelled","steps":[{"name":"go test"}]},
		{"id":43,"conclusion":"success","steps":[{"name":"go test"}]}]}'
	;;
# A cancelled job on the second page that executed a step must reject the run.
started-second-page)
	payload='{"jobs":[
		{"id":11,"conclusion":"success","steps":[{"name":"go test"}]},
		{"id":12,"conclusion":"cancelled","steps":[]}]}'
	page2='{"jobs":[
		{"id":42,"conclusion":"cancelled","steps":[{"name":"go test"}]}]}'
	;;
*)
	echo "unknown RETRY_FIXTURE: $RETRY_FIXTURE" >&2
	exit 1
	;;
esac

emit_page() {
	if [ -n "$jq_filter" ]; then
		printf '%s' "$1" | jq -r "$jq_filter"
	else
		printf '%s\n' "$1"
	fi
}

emit_page "$payload"
if [ -n "$page2" ]; then
	emit_page "$page2"
fi
EOF
chmod +x "$tmp/bin/gh"

fails=0
run_case() { # name fixture head_repo want_text [attempt]
	local name=$1 fixture=$2 head_repo=$3 want=$4 attempt=${5:-1}
	local out status
	: >"$log"
	set +e
	out=$(PATH="$tmp/bin:$PATH" GH_REPO=nboliv/ocp RUN_ID=99 RUN_ATTEMPT="$attempt" HEAD_REPO="$head_repo" \
		RETRY_FIXTURE="$fixture" GH_STUB_LOG="$log" bash "$step" 2>&1)
	status=$?
	set -e
	if [ "$status" -ne 0 ]; then
		echo "FAIL $name: expected exit 0, got $status" >&2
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

expect_requeued() { # name want_count
	local name=$1 want=$2 got
	got=$(awk '/actions\/jobs\/[0-9]+\/rerun/ { n++ } END { print n + 0 }' "$log")
	if [ "$got" -ne "$want" ]; then
		echo "FAIL $name: expected $want re-queue call(s), got $got" >&2
		cat "$log" >&2
		fails=$((fails + 1))
		return
	fi
	echo "ok   $name: $want re-queue call(s)"
}

run_case "jobs that never got a runner" starved nboliv/ocp "re-queueing job 12"
expect_requeued "jobs that never got a runner" 2
if ! grep -q 'actions/jobs/14/rerun' "$log"; then
	echo "FAIL jobs that never got a runner: job 14 was not re-queued" >&2
	fails=$((fails + 1))
fi

run_case "jobs that never got a runner across multiple pages" starved-paged nboliv/ocp "re-queueing job 44"
expect_requeued "jobs that never got a runner across multiple pages" 2
for job_id in 12 44; do
	if ! grep -q "actions/jobs/$job_id/rerun" "$log"; then
		echo "FAIL jobs across multiple pages: job $job_id was not re-queued" >&2
		fails=$((fails + 1))
	fi
done

run_case "starved job alongside skipped and neutral jobs" skipped-and-neutral nboliv/ocp "re-queueing job 64"
expect_requeued "starved job alongside skipped and neutral jobs" 1

run_case "no cancelled jobs" no-cancelled nboliv/ocp "no job was cancelled; nothing to retry"
expect_requeued "no cancelled jobs" 0

# A refused re-queue must be visible without turning the check red, and it must
# not stop the remaining jobs from being attempted.
: >"$log"
set +e
out=$(PATH="$tmp/bin:$PATH" GH_REPO=nboliv/ocp RUN_ID=99 HEAD_REPO=nboliv/ocp \
	RETRY_FIXTURE=starved RETRY_REFUSE=1 GH_STUB_LOG="$log" bash "$step" 2>&1)
status=$?
set -e
warnings=$(printf '%s\n' "$out" | grep -c '::warning::' || true)
if [ "$status" -ne 0 ]; then
	echo "FAIL a refused re-queue: expected exit 0, got $status" >&2
	printf '%s\n' "$out" >&2
	fails=$((fails + 1))
elif [ "$warnings" -ne 2 ]; then
	echo "FAIL a refused re-queue: expected one warning per job, got $warnings" >&2
	printf '%s\n' "$out" >&2
	fails=$((fails + 1))
else
	echo "ok   a refused re-queue warns and the loop continues"
fi
expect_requeued "a refused re-queue" 2

run_case "a run with a real failure" failed nboliv/ocp "leaving it to a human"
expect_requeued "a run with a real failure" 0

run_case "a real failure on the second page" failed-second-page nboliv/ocp "leaving it to a human"
expect_requeued "a real failure on the second page" 0

run_case "a run with a timeout" timed-out nboliv/ocp "leaving it to a human"
expect_requeued "a run with a timeout" 0

# An API error must not read as "nothing to retry": a quiet no-op would leave
# the starved job cancelled while this check reports success.
: >"$log"
set +e
out=$(PATH="$tmp/bin:$PATH" GH_REPO=nboliv/ocp RUN_ID=99 HEAD_REPO=nboliv/ocp \
	RETRY_FIXTURE=api-error GH_STUB_LOG="$log" bash "$step" 2>&1)
status=$?
set -e
if [ "$status" -eq 0 ]; then
	echo "FAIL an API error: expected a non-zero exit, got 0" >&2
	printf '%s\n' "$out" >&2
	fails=$((fails + 1))
else
	echo "ok   an API error fails the step (exit $status)"
fi

run_case "cancelled after it started" all-ran nboliv/ocp "ran a step"
expect_requeued "cancelled after it started" 0

run_case "one starved job beside one that ran" mixed nboliv/ocp "ran a step"
expect_requeued "one starved job beside one that ran" 0

run_case "a cancelled job on the second page that ran a step" started-second-page nboliv/ocp "ran a step"
expect_requeued "a cancelled job on the second page that ran a step" 0

run_case "a run from a fork" starved someone/ocp "a maintainer re-runs it by hand"
expect_requeued "a run from a fork" 0
if [ -s "$log" ]; then
	echo "FAIL a run from a fork: the check queried the API" >&2
	cat "$log" >&2
	fails=$((fails + 1))
fi

run_case "second attempt is still eligible" starved nboliv/ocp "re-queueing job 12" 2
expect_requeued "second attempt is still eligible" 2

for attempt in 3 4; do
	run_case "exhausted attempt $attempt" starved nboliv/ocp "attempt $attempt reached the retry limit" "$attempt"
	expect_requeued "exhausted attempt $attempt" 0
	if [ -s "$log" ]; then
		echo "FAIL exhausted attempt $attempt: the check queried the API" >&2
		cat "$log" >&2
		fails=$((fails + 1))
	fi
done

# The guards that GitHub itself evaluates are asserted on the workflow text:
# nothing local can run a GitHub expression, but a deleted guard or a raised
# attempt threshold must not pass the suite.
guard=$(awk '
	/^    if: >-$/ { capture = 1; next }
	capture && /^      / { print; next }
	capture { exit }
' "$workflow")
want_guard() {
	case "$guard" in
	*"$1"*) echo "ok   job guard: $1" ;;
	*)
		echo "FAIL job guard: missing $1" >&2
		fails=$((fails + 1))
		;;
	esac
}
want_guard "conclusion == 'failure'"
want_guard "run_attempt < 3"

# AC-5: the job consumes the payload and the jobs API only. An action would mean
# code from the triggering run; a head ref or an artifact would mean its content.
if grep -Eq '^[[:space:]]*uses:' "$workflow"; then
	echo "FAIL the retry job must not use an action:" >&2
	grep -En '^[[:space:]]*uses:' "$workflow" >&2
	fails=$((fails + 1))
else
	echo "ok   no action is used"
fi
for field in head_sha head_branch head_commit artifacts; do
	if grep -q "$field" "$workflow"; then
		echo "FAIL the retry job reads the triggering run's $field" >&2
		fails=$((fails + 1))
	fi
done
if ! grep -q 'github.event.workflow_run.id' "$workflow"; then
	echo "FAIL the retry job does not read the run id from the event payload" >&2
	fails=$((fails + 1))
fi

if [ "$fails" -ne 0 ]; then
	echo "$fails case(s) failed" >&2
	exit 1
fi
echo 'retry tests passed'
