#!/bin/sh
# End-to-end checks for ocp against a real opencode binary.
#
# Deterministic and secret-free: it never talks to a model. It proves, against
# whatever `opencode` is on PATH, the isolation ocp exists for:
#
#   scripts/e2e-opencode.sh assert            run every check (default)
#   scripts/e2e-opencode.sh version v1 pr     print the version to install
#   scripts/e2e-opencode.sh version v2 nightly
#
# CI (.github/workflows/e2e.yml) installs a pinned opencode and calls `assert`.
# The nightly installs the floating `latest` of the line instead — that is why
# version resolution lives here rather than in the workflow.
#
# The checks are engine-aware: V1 and V2 differ both in how agents are listed
# and in whether listing them needs the managed background service.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)

# Pinned versions per engine line. The nightly floats past them; a PR is
# deterministic. Bumping one is a normal, reviewable change.
V1_VERSION=${OPENCODE_V1_VERSION:-1.19.0}
V2_VERSION=${OPENCODE_V2_VERSION:-2.0.27}

usage() {
	printf '%s\n' \
		"usage: $0 [assert|version <v1|v2> [pr|nightly]]" >&2
}

# version <engine> [pr|nightly|event] — the opencode version CI should install.
# `latest` is reserved for the scheduled nightly canary; every other trigger
# (pull_request, workflow_dispatch, push) gets the deterministic pin.
resolve_version() {
	engine=$1
	event=${2:-pr}
	case "$event" in
	schedule | nightly) printf 'latest\n' ;;
	*)
		case "$engine" in
		v1) printf '%s\n' "$V1_VERSION" ;;
		v2) printf '%s\n' "$V2_VERSION" ;;
		*)
			printf 'unknown engine: %s\n' "$engine" >&2
			exit 2
			;;
		esac
		;;
	esac
}

# major <version string> — "1.19.0" and "opencode v2.0.27" both give 1 and 2.
major_of() {
	printf '%s' "$1" | sed -n 's/[^0-9]*\([0-9][0-9]*\).*/\1/p'
}

# The agent listing used by AC-2. Only V1 surfaces custom agents here.
list_agents() {
	opencode agent list
}

list_profile_agents() {
	"$ocp_bin" open "$1" agent list
}

run_assertions() {
	version=$(opencode --version 2>/dev/null)
	engine=
	case "$(major_of "$version")" in
	1) engine=v1 ;;
	2) engine=v2 ;;
	*)
		printf 'FAIL: cannot tell the opencode engine from %s\n' "$version" >&2
		exit 1
		;;
	esac

	# Build ocp unless the caller provided one. HOME is swapped below, so the
	# build must happen first (Go writes its cache under HOME).
	ocp_bin=${OCP_BIN:-}
	if [ -z "$ocp_bin" ]; then
		ocp_bin=$(mktemp -d)/ocp
		(cd "$root" && go build -o "$ocp_bin" ./cmd/ocp)
	fi

	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	export OCP_PROFILES_DIR="$work/profiles"
	export HOME="$work/home"
	# Pin every XDG root into the workspace instead of inheriting one: an
	# inherited XDG_CONFIG_HOME would both hide the seeded agent and let
	# opencode write outside the temporary home (see ci.yml's smoke test).
	export XDG_CONFIG_HOME="$work/home/.config"
	export XDG_DATA_HOME="$work/home/.local/share"
	export XDG_CACHE_HOME="$work/home/.cache"
	export XDG_STATE_HOME="$work/home/.local/state"
	mkdir -p "$XDG_CONFIG_HOME/opencode/agent" "$work/cwd"

	# A global agent the profile must never see.
	printf -- '---\ndescription: seeded by the ocp e2e\nmode: primary\n---\n' \
		>"$XDG_CONFIG_HOME/opencode/agent/e2e-global.md"

	# V2 lists agents through a background service; give it a port of its own so
	# it cannot clash with the profile's (see the issue's isolation notes).
	if [ "$engine" = v2 ]; then
		opencode service set port "$((40000 + $$ % 10000))" >/dev/null 2>&1 || true
	fi

	"$ocp_bin" new demo >/dev/null

	fail=0
	ok() {
		printf 'ok:   %s\n' "$1"
	}
	bad() {
		printf 'FAIL: %s\n' "$1" >&2
		fail=1
	}

	printf 'opencode %s (%s)\n' "$version" "$engine"

	# AC-1: the profile's config root is the shadow HOME, inside the store.
	# Pinned to `demo`'s own shadow: `.homes/*` alone would pass if `demo`
	# resolved to some other profile's home.
	cfg=$("$ocp_bin" open demo debug paths | awk '$1 == "config" { print $2 }')
	case "$cfg" in
	"$OCP_PROFILES_DIR"/.homes/demo/*) ok "config inside store ($cfg)" ;;
	*) bad "config escaped demo's shadow home: $cfg" ;;
	esac

	# AC-2: a seeded global agent must be visible globally and hidden from the
	# profile. Only V1 surfaces custom agents in a listing command — V2's
	# `debug agents` returns its built-ins and ignores ~/.config/opencode/agent
	# (observed on 2.0.27), so the positive control cannot hold there. V2's
	# isolation is covered by AC-1's config-root assertion instead.
	if [ "$engine" = v1 ]; then
		global_out=$(list_agents 2>/dev/null || true)
		profile_out=$(list_profile_agents demo 2>/dev/null || true)
		if printf '%s\n' "$global_out" | grep -q e2e-global; then
			ok "global sees the seeded agent"
		else
			bad "global run did not list the seeded agent"
		fi
		if ! printf '%s\n' "$profile_out" | grep -q .; then
			bad "could not list the profile's agents"
		elif printf '%s\n' "$profile_out" | grep -q e2e-global; then
			bad "profile leaked the global agent"
		else
			ok "seeded agent hidden from the profile"
		fi
	else
		printf 'skip: agent visibility is V1-only (V2 does not list custom agents)\n'
	fi

	# AC-3: ocp propagates opencode's exit code.
	set +e
	opencode debug nonexistent >/dev/null 2>&1
	want=$?
	"$ocp_bin" open demo debug nonexistent >/dev/null 2>&1
	got=$?
	set -e
	if [ "$want" -ne 0 ] && [ "$got" -eq "$want" ]; then
		ok "exit code propagated ($got)"
	else
		bad "exit code not propagated (opencode=$want ocp=$got)"
	fi

	# AC-4: doctor is clean from a directory with no project binding.
	if (cd "$work/cwd" && "$ocp_bin" doctor >/dev/null 2>&1); then
		ok "doctor clean"
	else
		bad "doctor reported errors"
	fi

	# AC-5: activate parses ocp's own flags even though the wrapped command's
	# flags pass through, and the launcher installed by "ocp install" applies
	# the bound profile. The wrapper is pointed at a stub real binary, so no
	# opencode starts here.
	shadow="$OCP_PROFILES_DIR/.homes/demo"
	if (cd "$work/cwd" && "$ocp_bin" bind demo >/dev/null); then
		if shell_out=$(cd "$work/cwd" && "$ocp_bin" activate --shell); then
			case "$shell_out" in
			*"export HOME='$shadow'"*) ok "activate --shell exports the bound profile" ;;
			*) bad "activate --shell did not export HOME=$shadow" ;;
			esac
		else
			bad "activate --shell failed"
		fi
	else
		bad "could not bind the scratch cwd to demo"
	fi

	# AC-6: an inherited OPENCODE_CONFIG_DIR must not reach the isolated child.
	# It adds a global configuration directory to the profile, which is the
	# leak the shadow HOME exists to close.
	if direct_env=$(cd "$work/cwd" &&
		OPENCODE_CONFIG_DIR="$work/injected" "$ocp_bin" exec demo -- env); then
		case "$direct_env" in
		*OPENCODE_CONFIG_DIR=*) bad "direct launch leaked the inherited OPENCODE_CONFIG_DIR" ;;
		*"HOME=$shadow"*) ok "inherited OPENCODE_CONFIG_DIR dropped from the direct launch" ;;
		*) bad "direct launch did not run in the shadow HOME" ;;
		esac
	else
		bad "ocp exec failed"
	fi

	# The stub mirrors the two variables the wrapper must hand over: the stub
	# prints the variable only when it is defined, so a surviving inherited
	# value changes the output.
	mkdir -p "$work/stub"
	cat >"$work/stub/opencode" <<'EOF'
#!/bin/sh
printf 'HOME=%s\n' "$HOME"
if [ -n "${OPENCODE_CONFIG_DIR+set}" ]; then
	printf 'OPENCODE_CONFIG_DIR=%s\n' "$OPENCODE_CONFIG_DIR"
fi
EOF
	chmod +x "$work/stub/opencode"
	ocp_dir=$(CDPATH= cd -- "$(dirname -- "$ocp_bin")" && pwd)
	if "$ocp_bin" install >/dev/null; then
		# An exported empty value is defined too, so both must disappear.
		for inherited in "$work/injected" ""; do
			launcher_out=$(cd "$work/cwd" &&
				PATH="$ocp_dir:$HOME/.local/bin:$PATH" \
					OCP_OPENCODE_REAL="$work/stub/opencode" \
					OPENCODE_CONFIG_DIR="$inherited" \
					"$HOME/.local/bin/opencode") || launcher_out=''
			if [ "$launcher_out" = "HOME=$shadow" ]; then
				ok "installed launcher applies the bound profile (OPENCODE_CONFIG_DIR=${inherited:-empty})"
			else
				bad "installed launcher output = $launcher_out, want HOME=$shadow"
			fi
		done
	else
		bad "ocp install failed"
	fi

	if [ "$fail" -eq 0 ]; then
		printf 'e2e: all checks passed\n'
	else
		printf 'e2e: failures above\n' >&2
		exit 1
	fi
}

case "${1:-assert}" in
assert) run_assertions ;;
version)
	shift
	[ $# -ge 1 ] || {
		usage
		exit 2
	}
	resolve_version "$@"
	;;
*)
	usage
	exit 2
	;;
esac
