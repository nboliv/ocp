#!/bin/sh
# Runs the TLA+/TLC isolation model and its deliberate-leak counterexamples.
#
#   scripts/tla-isolation.sh          run the clean model and both leak checks
#   scripts/tla-isolation.sh clean    run the shipped model (must pass)
#   scripts/tla-isolation.sh leak     run the leak configs (must fail with a trace)
#
# The clean run proves the invariants hold for every modeled combination. The
# leak runs are the self-check: a constant relaxes the model the way the
# regression did, and TLC has to find the counterexample — a clean run on a
# model that cannot fail would prove nothing.
#
# It downloads nothing but the pinned TLC jar and verifies its checksum. CI
# (.github/workflows/isolation-model.yml) calls this script; the job is
# non-blocking while the model is evaluated, so a red trace is information, not
# a merge gate.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
model=$root/model/isolation

TLA2TOOLS_VERSION=1.7.4
TLA2TOOLS_SHA256=936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88
TLA2TOOLS_URL=https://github.com/tlaplus/tlaplus/releases/download/v${TLA2TOOLS_VERSION}/tla2tools.jar

summary=${GITHUB_STEP_SUMMARY:-/dev/null}

usage() {
	printf '%s\n' "usage: $0 [clean|leak|all]" >&2
}

case "${1:-all}" in
all) mode=all ;;
clean | leak) mode=$1 ;;
-h | --help) usage; exit 0 ;;
*) usage; exit 2 ;;
esac

checksum() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	else
		shasum -a 256 "$1" | awk '{print $1}'
	fi
}

jar=${TLA2TOOLS_JAR:-}
if [ -z "$jar" ]; then
	cache=${TLA2TOOLS_CACHE:-${XDG_CACHE_HOME:-"$HOME/.cache"}/ocp}
	jar=$cache/tla2tools-$TLA2TOOLS_VERSION.jar
	if [ ! -f "$jar" ]; then
		mkdir -p "$cache"
		printf 'downloading %s\n' "$TLA2TOOLS_URL"
		curl -fsSL -o "$jar.tmp" "$TLA2TOOLS_URL"
		mv "$jar.tmp" "$jar"
	fi
fi
if [ ! -f "$jar" ]; then
	printf 'TLA2TOOLS_JAR does not exist: %s\n' "$jar" >&2
	exit 1
fi
got=$(checksum "$jar")
if [ "$got" != "$TLA2TOOLS_SHA256" ]; then
	printf 'tla2tools.jar checksum mismatch: %s (want %s)\n' "$got" "$TLA2TOOLS_SHA256" >&2
	exit 1
fi

command -v java >/dev/null 2>&1 || {
	printf 'java is required to run TLC\n' >&2
	exit 1
}

# run_tlc <config> <pass|fail> — runs TLC and returns 0 only when the outcome
# matches. The runtime line and the trace reach the step summary.
run_tlc() {
	cfg=$1
	want=$2
	output=$model/$cfg.out
	set +e
	java -XX:+UseParallelGC -jar "$jar" -nowarning -config "$model/$cfg" \
		"$model/Isolation.tla" >"$output" 2>&1
	code=$?
	set -e

	states=$(grep -E 'states generated' "$output" | tail -n 1 || true)
	runtime=$(grep -E '^Finished in ' "$output" | tail -n 1 || true)
	{
		printf '### %s\n\n' "$cfg"
		printf '`%s` `%s` (exit %d)\n\n' "${states:-no state count}" "${runtime:-no runtime}" "$code"
	} >>"$summary"

	case "$want:$code" in
	pass:0)
		if ! grep -q 'Model checking completed. No error has been found.' "$output"; then
			printf '%s: exit 0 but no completion line\n' "$cfg" >&2
			sed -n '1,40p' "$output" >&2
			rm -f "$output"
			return 1
		fi
		printf 'model: %s passed (%s)\n' "$cfg" "${runtime:-unknown runtime}"
		rm -f "$output"
		;;
	fail:*)
		if ! grep -q 'is violated' "$output" || ! grep -q 'The behavior up to this point is:' "$output"; then
			printf '%s: expected a violated invariant and a trace\n' "$cfg" >&2
			sed -n '1,40p' "$output" >&2
			rm -f "$output"
			return 1
		fi
		violated=$(grep -m 1 'is violated' "$output")
		printf 'model: %s produced the expected counterexample (%s)\n' "$cfg" "$violated"
		printf 'counterexample from %s:\n' "$cfg"
		sed -n '/Error: The behavior up to this point is:/,$p' "$output" | sed -n '1,60p'
		{
			printf 'violated: %s\n\n```\n' "$violated"
			sed -n '/Error: The behavior up to this point is:/,$p' "$output" | sed -n '1,60p'
			printf '```\n\n'
		} >>"$summary"
		rm -f "$output"
		;;
	pass:*)
		printf '%s: expected no violation, TLC exited %d\n' "$cfg" "$code" >&2
		sed -n '/Error/,$p' "$output" | sed -n '1,40p' >&2
		rm -f "$output"
		return 1
		;;
	esac
}

# The clean model first: a counterexample in a leak config means nothing when
# the shipped model itself is red.
if [ "$mode" = all ] || [ "$mode" = clean ]; then
	run_tlc MCClean.cfg pass
fi
if [ "$mode" = all ] || [ "$mode" = leak ]; then
	run_tlc MCLeakConfig.cfg fail
	run_tlc MCLeakState.cfg fail
fi
