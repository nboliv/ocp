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

# Fixtures model the Actions jobs API shape measured on run 42838323431
# attempt 1 (job 129906400693) and run 44123283147 (job 134200967535): a
# starved job reports status "completed", conclusion "cancelled", runner_id 0
# (or null), and steps []; an assigned runner populates step objects with
# status, conclusion, number, started_at, and completed_at.
setup_step='{"name":"Set up job","status":"completed","conclusion":"success","number":1,"started_at":"2026-11-10T14:51:21Z","completed_at":"2026-11-10T14:51:23Z"}'
pass_step='{"name":"go test","status":"completed","conclusion":"success","number":2,"started_at":"2026-11-10T14:51:23Z","completed_at":"2026-11-10T14:52:10Z"}'
fail_step='{"name":"go test","status":"completed","conclusion":"failure","number":2,"started_at":"2026-11-10T14:51:23Z","completed_at":"2026-11-10T14:52:10Z"}'
cancel_step='{"name":"go test","status":"completed","conclusion":"cancelled","number":2,"started_at":"2026-11-10T14:51:23Z","completed_at":"2026-11-10T14:53:00Z"}'
queued_step='{"name":"Set up job","status":"queued","conclusion":null,"number":1,"started_at":null,"completed_at":null}'
skipped_step='{"name":"go test","status":"completed","conclusion":"skipped","number":2,"started_at":"2026-11-10T14:51:23Z","completed_at":"2026-11-10T14:51:23Z"}'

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
		{"id":11,"name":"build & test (ubuntu-latest)","status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","started_at":"2026-11-10T14:51:21Z","completed_at":"2026-11-10T14:52:10Z","steps":['"$setup_step,$pass_step"']},
		{"id":12,"name":"build & test (macos-latest)","status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","started_at":"2026-11-10T14:51:17Z","completed_at":"2026-11-10T15:06:20Z","steps":[]},
		{"id":13,"name":"staticcheck","status":"completed","conclusion":"success","runner_id":1000001100,"runner_name":"GitHub Actions 1000001100","started_at":"2026-11-10T14:51:22Z","completed_at":"2026-11-10T14:52:10Z","steps":['"$setup_step,$pass_step"']},
		{"id":14,"name":"e2e (v2 / macos)","status":"completed","conclusion":"cancelled","runner_id":null,"runner_name":null,"started_at":"2026-11-17T16:13:30Z","completed_at":"2026-11-17T16:28:31Z","steps":[]}]}'
	;;
# Starved jobs spread across two API pages: both pages must be re-queued.
starved-paged)
	payload='{"jobs":[
		{"id":11,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":12,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	page2='{"jobs":[
		{"id":43,"status":"completed","conclusion":"success","runner_id":1000001100,"runner_name":"GitHub Actions 1000001100","steps":['"$setup_step,$pass_step"']},
		{"id":44,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	;;
# A cancelled job whose listed steps were only queued or skipped never ran a step.
unexecuted-steps)
	payload='{"jobs":[
		{"id":11,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":15,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":['"$queued_step,$skipped_step"']}]}'
	;;
# Skipped and neutral jobs alongside a starved job are still eligible.
skipped-and-neutral)
	payload='{"jobs":[
		{"id":61,"status":"completed","conclusion":"skipped","runner_id":0,"runner_name":"","steps":[]},
		{"id":62,"status":"completed","conclusion":"neutral","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step"']},
		{"id":63,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":64,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	;;
# No cancelled job at all: nothing to retry.
no-cancelled)
	payload='{"jobs":[
		{"id":71,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":72,"status":"completed","conclusion":"skipped","runner_id":0,"runner_name":"","steps":[]}]}'
	;;
# A real failure: re-queueing the jobs it collateral-cancelled would not help.
failed)
	payload='{"jobs":[
		{"id":21,"status":"completed","conclusion":"failure","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$fail_step"']},
		{"id":22,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	;;
# A real failure on the second page must prevent re-queueing page 1's starved job.
failed-second-page)
	payload='{"jobs":[
		{"id":11,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":12,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	page2='{"jobs":[
		{"id":21,"status":"completed","conclusion":"failure","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$fail_step"']}]}'
	;;
# A job that timed out after it started is a real failure too, whatever
# conclusion it carries.
timed-out)
	payload='{"jobs":[
		{"id":51,"status":"completed","conclusion":"timed_out","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$cancel_step"']},
		{"id":52,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	;;
# Cancelled mid-step: a human pressed the button, the runner did exist.
all-ran)
	payload='{"jobs":[
		{"id":31,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":32,"status":"completed","conclusion":"cancelled","runner_id":1000001165,"runner_name":"GitHub Actions 1000001165","steps":['"$setup_step,$cancel_step"']}]}'
	;;
# One job lost the queue beside one that was cancelled after it started: the
# retry only applies when every cancelled job never started.
mixed)
	payload='{"jobs":[
		{"id":41,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]},
		{"id":42,"status":"completed","conclusion":"cancelled","runner_id":1000001165,"runner_name":"GitHub Actions 1000001165","steps":['"$setup_step,$cancel_step"']},
		{"id":43,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']}]}'
	;;
# A cancelled job on the second page that executed a step must reject the run.
started-second-page)
	payload='{"jobs":[
		{"id":11,"status":"completed","conclusion":"success","runner_id":1000001103,"runner_name":"GitHub Actions 1000001103","steps":['"$setup_step,$pass_step"']},
		{"id":12,"status":"completed","conclusion":"cancelled","runner_id":0,"runner_name":"","steps":[]}]}'
	page2='{"jobs":[
		{"id":42,"status":"completed","conclusion":"cancelled","runner_id":1000001165,"runner_name":"GitHub Actions 1000001165","steps":['"$setup_step,$cancel_step"']}]}'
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

run_case "cancelled job whose listed steps were only queued or skipped" unexecuted-steps nboliv/ocp "re-queueing job 15"
expect_requeued "cancelled job whose listed steps were only queued or skipped" 1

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
