package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

const opencodeStubScript = `#!/bin/sh
set -eu
if [ "${1:-}" = "--version" ]; then
	printf 'opencode %s\n' "${OCP_STUB_VERSION:-1.19.0}"
	exit 0
fi
if [ -n "${OCP_STUB_LOG:-}" ]; then
	printf 'called %s\n' "$*" >>"$OCP_STUB_LOG"
fi
if [ "${OCP_STUB_EXIT:-0}" -ne 0 ]; then
	exit "$OCP_STUB_EXIT"
fi
IFS='|'
printf 'STUB_ARGS=%s\n' "$*"
printf 'STUB_HOME=%s\n' "${HOME:-}"
printf 'STUB_XDG_CONFIG_HOME=%s\n' "${XDG_CONFIG_HOME:-}"
printf 'STUB_XDG_DATA_HOME=%s\n' "${XDG_DATA_HOME:-}"
printf 'STUB_XDG_STATE_HOME=%s\n' "${XDG_STATE_HOME:-}"
printf 'STUB_OPENCODE_PROFILE=%s\n' "${OPENCODE_PROFILE:-}"
printf 'STUB_OPENCODE_CONFIG_DIR=%s\n' "${OPENCODE_CONFIG_DIR-<unset>}"
printf 'STUB_DISABLE_EXTERNAL_SKILLS=%s\n' "${OPENCODE_DISABLE_EXTERNAL_SKILLS-<unset>}"
printf 'STUB_DISABLE_PROJECT_CONFIG=%s\n' "${OPENCODE_DISABLE_PROJECT_CONFIG-<unset>}"
link=$(readlink "${HOME:-}/.config/opencode" 2>/dev/null || true)
printf 'STUB_CONFIG_LINK=%s\n' "$link"
`

type subResult struct {
	stdout   string
	stderr   string
	code     int
	launched bool
	stub     map[string]string
}

type subHarness struct {
	t         *testing.T
	ocpBin    string
	stubBin   string
	stubLog   string
	profiles  string
	home      string
	xdgConfig string
	xdgData   string
	xdgCache  string
	xdgState  string
	cwd       string
	binDir    string
}

var (
	contractBinDir  string
	buildOCPOnce    sync.Once
	builtOCPBinPath string
	buildOCPBinErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if contractBinDir != "" {
		_ = os.RemoveAll(contractBinDir)
	}
	os.Exit(code)
}

func buildOCPBinary(t *testing.T) string {
	t.Helper()
	buildOCPOnce.Do(func() {
		contractBinDir, buildOCPBinErr = os.MkdirTemp("", "ocp-contract-bin-*")
		if buildOCPBinErr != nil {
			return
		}
		builtOCPBinPath = filepath.Join(contractBinDir, "ocp")
		cmd := exec.Command("go", "build", "-o", builtOCPBinPath, "github.com/nboliv/ocp/cmd/ocp")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildOCPBinErr = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if buildOCPBinErr != nil {
		t.Fatalf("go build cmd/ocp: %v", buildOCPBinErr)
	}
	return builtOCPBinPath
}

func newSubHarness(t *testing.T, ocpBin string) *subHarness {
	t.Helper()
	work := t.TempDir()
	h := &subHarness{
		t:         t,
		ocpBin:    ocpBin,
		stubLog:   filepath.Join(work, "stub.log"),
		profiles:  filepath.Join(work, "profiles"),
		home:      filepath.Join(work, "home"),
		xdgConfig: filepath.Join(work, "xdg-config"),
		xdgData:   filepath.Join(work, "xdg-data"),
		xdgCache:  filepath.Join(work, "xdg-cache"),
		xdgState:  filepath.Join(work, "xdg-state"),
		cwd:       filepath.Join(work, "cwd"),
		binDir:    filepath.Join(work, "bin"),
	}
	for _, dir := range []string{h.home, h.xdgConfig, h.xdgData, h.xdgCache, h.xdgState, h.cwd, h.binDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.stubBin = filepath.Join(h.binDir, "opencode")
	if err := os.WriteFile(h.stubBin, []byte(opencodeStubScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(ocpBin, filepath.Join(h.binDir, "ocp")); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *subHarness) baseEnv(overrides map[string]string) []string {
	envMap := map[string]string{
		"PATH":                 h.binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME":                 h.home,
		"XDG_CONFIG_HOME":      h.xdgConfig,
		"XDG_DATA_HOME":        h.xdgData,
		"XDG_CACHE_HOME":       h.xdgCache,
		"XDG_STATE_HOME":       h.xdgState,
		profile.EnvProfilesDir: h.profiles,
		launch.EnvBin:          h.stubBin,
		"OCP_STUB_LOG":         h.stubLog,
		"NO_COLOR":             "1",
	}
	for k, v := range overrides {
		if v == "<unset>" {
			delete(envMap, k)
			continue
		}
		envMap[k] = v
	}
	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}
	return env
}

func (h *subHarness) run(overrides map[string]string, args ...string) subResult {
	h.t.Helper()
	_ = os.Remove(h.stubLog)

	cmd := exec.Command(h.ocpBin, args...)
	cmd.Dir = h.cwd
	cmd.Env = h.baseEnv(overrides)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			h.t.Fatalf("exec %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}

	logBytes, _ := os.ReadFile(h.stubLog)
	stub := map[string]string{}
	for line := range strings.SplitSeq(stdout.String(), "\n") {
		if key, val, ok := strings.Cut(line, "="); ok && strings.HasPrefix(key, "STUB_") {
			stub[key] = val
		}
	}
	return subResult{
		stdout:   stdout.String(),
		stderr:   stderr.String(),
		code:     code,
		launched: len(logBytes) > 0,
		stub:     stub,
	}
}

func (h *subHarness) assertHostDirsUntouched(context string) {
	h.t.Helper()
	for name, dir := range map[string]string{
		"HOME":            h.home,
		"XDG_CONFIG_HOME": h.xdgConfig,
		"XDG_DATA_HOME":   h.xdgData,
		"XDG_CACHE_HOME":  h.xdgCache,
		"XDG_STATE_HOME":  h.xdgState,
	} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			h.t.Fatalf("%s: read %s: %v", context, name, err)
		}
		if len(entries) != 0 {
			var names []string
			for _, e := range entries {
				names = append(names, e.Name())
			}
			h.t.Fatalf("%s: unexpected entries in %s (%s): %v", context, name, dir, names)
		}
	}
}

func TestCLIContractCommandAndFlagPlacements(t *testing.T) {
	ocpBin := buildOCPBinary(t)
	h := newSubHarness(t, ocpBin)

	// 1. Terminal root flags (--help, -h, --version, -v) alone and with trailing tokens.
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"--help", "open", "backend"},
		{"--version"},
		{"-v"},
		{"-v", "list"},
	} {
		res := h.run(nil, args...)
		if res.code != 0 {
			t.Fatalf("ocp %v: code = %d, stderr = %q", args, res.code, res.stderr)
		}
		if !strings.Contains(res.stdout, "ocp") {
			t.Errorf("ocp %v: stdout = %q, want 'ocp'", args, res.stdout)
		}
		if res.stderr != "" {
			t.Errorf("ocp %v: unexpected stderr = %q", args, res.stderr)
		}
		if res.launched {
			t.Errorf("ocp %v: must not launch opencode", args)
		}
	}
	h.assertHostDirsUntouched("after terminal root flags")

	// 2. Create a profile and verify file effects are confined to OCP_PROFILES_DIR.
	if res := h.run(nil, "new", "backend"); res.code != 0 {
		t.Fatalf("ocp new backend: code = %d, stderr = %q", res.code, res.stderr)
	}
	for _, rel := range []string{"opencode.json", filepath.Join("agent", "backend.md"), "skills", "plugin"} {
		if _, err := os.Stat(filepath.Join(h.profiles, "backend", rel)); err != nil {
			t.Errorf("missing %s after ocp new: %v", rel, err)
		}
	}
	h.assertHostDirsUntouched("after ocp new backend")

	// 3. First token must always be a command — even when a profile with that name exists.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"backend"}, `unknown command "backend"`},
		{[]string{"lst"}, `did you mean "list"?`},
		{[]string{"shw"}, `did you mean "show"?`},
	} {
		res := h.run(nil, tc.args...)
		if res.code != 1 {
			t.Errorf("ocp %v: code = %d, want 1", tc.args, res.code)
		}
		if !strings.Contains(res.stderr, tc.want) {
			t.Errorf("ocp %v: stderr = %q, want %q", tc.args, res.stderr, tc.want)
		}
		if res.launched {
			t.Errorf("ocp %v: must not launch opencode", tc.args)
		}
	}

	// 4. Ambiguous profile name matching a command ("open"):
	// "ocp new open" creates a profile named "open", and "ocp open open --model x"
	// opens that profile and forwards "--model x" to opencode.
	if res := h.run(nil, "new", "open"); res.code != 0 {
		t.Fatalf("ocp new open: code = %d, stderr = %q", res.code, res.stderr)
	}
	resOpenNamed := h.run(nil, "open", "open", "--model", "sonnet")
	if resOpenNamed.code != 0 || !resOpenNamed.launched {
		t.Fatalf("ocp open open: code = %d, launched = %v, stderr = %q", resOpenNamed.code, resOpenNamed.launched, resOpenNamed.stderr)
	}
	if got := resOpenNamed.stub["STUB_OPENCODE_PROFILE"]; got != "open" {
		t.Errorf("STUB_OPENCODE_PROFILE = %q, want open", got)
	}
	if got := resOpenNamed.stub["STUB_ARGS"]; got != "--model|sonnet" {
		t.Errorf("STUB_ARGS = %q, want --model|sonnet", got)
	}
	if res := h.run(nil, "rm", "open", "-f"); res.code != 0 {
		t.Fatalf("ocp rm open -f: code = %d, stderr = %q", res.code, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(h.profiles, "open")); !os.IsNotExist(err) {
		t.Errorf("profile 'open' still exists after ocp rm: %v", err)
	}

	// 5. Subcommand vs positional disambiguation on kind commands (agents / skills).
	if res := h.run(nil, "agents", "backend"); res.code != 0 || !strings.Contains(res.stdout, "backend") {
		t.Errorf("ocp agents backend: code = %d, stdout = %q, stderr = %q", res.code, res.stdout, res.stderr)
	}
	if res := h.run(nil, "agents", "backend", "extra"); res.code != 1 {
		t.Errorf("ocp agents backend extra: code = %d, want 1", res.code)
	}
	// Without -f on non-TTY stdin, confirmation reads EOF and keeps the file intact.
	if res := h.run(nil, "agents", "rm", "backend", "backend"); res.code != 0 {
		t.Fatalf("ocp agents rm without -f: code = %d, stderr = %q", res.code, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(h.profiles, "backend", "agent", "backend.md")); err != nil {
		t.Errorf("agent/backend.md should survive aborted removal without -f: %v", err)
	}
	if res := h.run(nil, "agents", "rm", "backend", "backend", "-f"); res.code != 0 {
		t.Fatalf("ocp agents rm backend backend -f: code = %d, stderr = %q", res.code, res.stderr)
	}
	if _, err := os.Stat(filepath.Join(h.profiles, "backend", "agent", "backend.md")); !os.IsNotExist(err) {
		t.Errorf("agent/backend.md still exists after ocp agents rm -f: %v", err)
	}
	if res := h.run(nil, "agents", "rm", "backend", "backend", "-f"); res.code != 1 || !strings.Contains(res.stderr, "not found") {
		t.Errorf("removing missing agent: code = %d, stderr = %q", res.code, res.stderr)
	}
	if res := h.run(nil, "skills", "add"); res.code != 1 {
		t.Errorf("ocp skills add without args: code = %d, want 1", res.code)
	}

	// 6. Invalid flag placements before subcommand or before profile.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--shared", "open", "backend"}, `belongs to "ocp open", before the profile name`},
		{[]string{"--strict", "open", "backend"}, `belongs to "ocp open", before the profile name`},
		{[]string{"--no-rename", "open", "backend"}, `belongs to "ocp open", before the profile name`},
		{[]string{"--shared", "list"}, `belongs to "ocp open", before the profile name`},
		{[]string{"--model", "opus"}, `opencode's flags go after the profile name`},
		{[]string{"open", "--model", "opus", "backend"}, `opencode's flags go after the profile name`},
		{[]string{"list", "--nope"}, `unknown flag: --nope`},
	} {
		res := h.run(nil, tc.args...)
		if res.code != 1 {
			t.Errorf("ocp %v: code = %d, want 1 (stderr = %q)", tc.args, res.code, res.stderr)
		}
		if !strings.Contains(res.stderr, tc.want) {
			t.Errorf("ocp %v: stderr = %q, want %q", tc.args, res.stderr, tc.want)
		}
		if res.launched {
			t.Errorf("ocp %v: must not launch opencode", tc.args)
		}
	}

	// 7. Launch flags before profile vs ambiguous ocp flags after profile on "ocp open".
	resBefore := h.run(nil, "open", "--shared", "--strict", "--no-rename", "backend", "--model", "opus")
	if resBefore.code != 0 || !resBefore.launched {
		t.Fatalf("ocp open flags before profile: code = %d, stderr = %q", resBefore.code, resBefore.stderr)
	}
	if got, want := resBefore.stub["STUB_OPENCODE_CONFIG_DIR"], filepath.Join(h.profiles, "backend"); got != want {
		t.Errorf("STUB_OPENCODE_CONFIG_DIR = %q, want %q", got, want)
	}
	if resBefore.stub["STUB_DISABLE_EXTERNAL_SKILLS"] != "1" || resBefore.stub["STUB_DISABLE_PROJECT_CONFIG"] != "1" {
		t.Errorf("strict env not applied when --strict precedes profile: %+v", resBefore.stub)
	}
	if got := resBefore.stub["STUB_ARGS"]; got != "--model|opus" {
		t.Errorf("STUB_ARGS = %q, want --model|opus", got)
	}

	// Ambiguous placement: ocp's own flags (--shared, --strict, --no-rename, --help, -v)
	// placed AFTER the profile name belong to opencode, not ocp.
	resAfter := h.run(nil, "open", "backend", "--shared", "--strict", "--no-rename", "--help", "-v")
	if resAfter.code != 0 || !resAfter.launched {
		t.Fatalf("ocp open flags after profile: code = %d, stderr = %q", resAfter.code, resAfter.stderr)
	}
	if got := resAfter.stub["STUB_OPENCODE_CONFIG_DIR"]; got != "<unset>" {
		t.Errorf("STUB_OPENCODE_CONFIG_DIR = %q, want <unset> (isolated mode)", got)
	}
	if resAfter.stub["STUB_DISABLE_EXTERNAL_SKILLS"] != "<unset>" || resAfter.stub["STUB_DISABLE_PROJECT_CONFIG"] != "<unset>" {
		t.Errorf("flags after profile must not turn strict mode on: %+v", resAfter.stub)
	}
	if got := resAfter.stub["STUB_ARGS"]; got != "--shared|--strict|--no-rename|--help|-v" {
		t.Errorf("STUB_ARGS = %q, want --shared|--strict|--no-rename|--help|-v", got)
	}

	// "--help" before the profile on "ocp open" prints help and does not launch.
	resOpenHelp := h.run(nil, "open", "--help", "backend")
	if resOpenHelp.code != 0 || resOpenHelp.launched {
		t.Errorf("ocp open --help backend: code = %d, launched = %v", resOpenHelp.code, resOpenHelp.launched)
	}

	// 8. "activate" and "exec" flag placements,including ambiguous flags after the command.
	if res := h.run(nil, "bind", "backend"); res.code != 0 {
		t.Fatalf("ocp bind backend: code = %d, stderr = %q", res.code, res.stderr)
	}
	resActJSON := h.run(nil, "activate", "--json")
	if resActJSON.code != 0 || resActJSON.launched {
		t.Fatalf("ocp activate --json: code = %d, stderr = %q", resActJSON.code, resActJSON.stderr)
	}
	var actPayload activation
	if err := json.Unmarshal([]byte(resActJSON.stdout), &actPayload); err != nil || actPayload.Profile != "backend" {
		t.Errorf("ocp activate --json = %q, err = %v", resActJSON.stdout, err)
	}
	for _, badArgs := range [][]string{
		{"bind", "--rm", "backend"},
		{"activate", "--json", "opencode"},
		{"activate", "--shell", "opencode"},
		{"activate"},
		{"activate", "--"},
		{"exec"},
		{"exec", "backend"},
		{"exec", "backend", "--"},
	} {
		res := h.run(nil, badArgs...)
		if res.code != 1 || res.launched {
			t.Errorf("ocp %v: code = %d, launched = %v, want exit 1 without launch", badArgs, res.code, res.launched)
		}
	}

	for _, passArgs := range [][]string{
		{"activate", "--", "opencode", "--json", "--shell", "-h"},
		{"activate", "opencode", "--json", "--shell", "-h"},
		{"exec", "backend", "--", "opencode", "--strict", "--help", "-f"},
		{"exec", "backend", "opencode", "--strict", "--help", "-f"},
	} {
		res := h.run(nil, passArgs...)
		if res.code != 0 || !res.launched {
			t.Fatalf("ocp %v: code = %d, launched = %v, stderr = %q", passArgs, res.code, res.launched, res.stderr)
		}
		if res.stub["STUB_ARGS"] == "" {
			t.Errorf("ocp %v: expected target flags passed through, got empty STUB_ARGS", passArgs)
		}
	}

	// 9. Exit code propagation from the launched child process.
	for _, launchArgs := range [][]string{
		{"open", "backend"},
		{"exec", "backend", "--", "opencode"},
		{"activate", "--", "opencode"},
	} {
		res := h.run(map[string]string{"OCP_STUB_EXIT": "23"}, launchArgs...)
		if res.code != 23 {
			t.Errorf("ocp %v with OCP_STUB_EXIT=23: code = %d, want 23", launchArgs, res.code)
		}
	}

	h.assertHostDirsUntouched("at end of CLI contract suite")
}

func TestCLIContractIsolatedLaunchDropsInheritedConfig(t *testing.T) {
	ocpBin := buildOCPBinary(t)
	h := newSubHarness(t, ocpBin)

	if res := h.run(nil, "new", "selected"); res.code != 0 {
		t.Fatalf("new selected: %s", res.stderr)
	}
	if res := h.run(nil, "new", "decoy"); res.code != 0 {
		t.Fatalf("new decoy: %s", res.stderr)
	}
	// Open "decoy" first so .current points at decoy and decoy's shadow home exists.
	if res := h.run(nil, "open", "decoy"); res.code != 0 {
		t.Fatalf("open decoy: %s", res.stderr)
	}

	selectedDir := filepath.Join(h.profiles, "selected")
	selectedShadow := filepath.Join(h.profiles, ".homes", "selected")
	decoyDir := filepath.Join(h.profiles, "decoy")
	decoyShadow := filepath.Join(h.profiles, ".homes", "decoy")

	pollutedEnv := func(configDirVal string) map[string]string {
		return map[string]string{
			profile.EnvConfigDir:               configDirVal,
			profile.EnvProfile:                 "decoy",
			profile.EnvSelect:                  "decoy",
			"XDG_CONFIG_HOME":                  filepath.Join(decoyShadow, ".config"),
			"OPENCODE_DISABLE_EXTERNAL_SKILLS": "1",
			"OPENCODE_DISABLE_PROJECT_CONFIG":  "1",
		}
	}

	assertIsolatedSelected := func(t *testing.T, label string, res subResult) {
		t.Helper()
		if res.code != 0 || !res.launched {
			t.Fatalf("%s: code = %d, launched = %v, stderr = %q", label, res.code, res.launched, res.stderr)
		}
		if got := res.stub["STUB_HOME"]; got != selectedShadow {
			t.Errorf("%s: HOME = %q, want %q", label, got, selectedShadow)
		}
		if got, want := res.stub["STUB_XDG_CONFIG_HOME"], filepath.Join(selectedShadow, ".config"); got != want {
			t.Errorf("%s: XDG_CONFIG_HOME = %q, want %q", label, got, want)
		}
		if got := res.stub["STUB_CONFIG_LINK"]; got != selectedDir {
			t.Errorf("%s: .config/opencode -> %q, want %q", label, got, selectedDir)
		}
		if got := res.stub["STUB_OPENCODE_PROFILE"]; got != "selected" {
			t.Errorf("%s: OPENCODE_PROFILE = %q, want selected", label, got)
		}
		if got := res.stub["STUB_OPENCODE_CONFIG_DIR"]; got != "<unset>" {
			t.Errorf("%s: OPENCODE_CONFIG_DIR = %q, want <unset>", label, got)
		}
		if got := res.stub["STUB_DISABLE_EXTERNAL_SKILLS"]; got != "<unset>" {
			t.Errorf("%s: OPENCODE_DISABLE_EXTERNAL_SKILLS = %q, want <unset>", label, got)
		}
		if got := res.stub["STUB_DISABLE_PROJECT_CONFIG"]; got != "<unset>" {
			t.Errorf("%s: OPENCODE_DISABLE_PROJECT_CONFIG = %q, want <unset>", label, got)
		}
	}

	// 1. Explicit profile on "ocp open selected" and "ocp exec selected" beats
	// .ocp binding (decoy), OCP_PROFILE (decoy), .current (decoy), and drops
	// both non-empty and empty OPENCODE_CONFIG_DIR plus inherited strict vars.
	if res := h.run(nil, "bind", "decoy"); res.code != 0 {
		t.Fatalf("bind decoy: %s", res.stderr)
	}
	for _, cfgVal := range []string{decoyDir, ""} {
		assertIsolatedSelected(t, "open selected (cfg="+cfgVal+")", h.run(pollutedEnv(cfgVal), "open", "selected"))
		assertIsolatedSelected(t, "exec selected (cfg="+cfgVal+")", h.run(pollutedEnv(cfgVal), "exec", "selected", "--", "opencode"))
	}

	// 2. Project .ocp binding ("selected") beats inherited OCP_PROFILE="decoy"
	// and .current="decoy" across bare "ocp", "ocp open", "ocp activate",
	// "ocp activate --shell", and the installed "~/.local/bin/opencode" launcher.
	if res := h.run(nil, "bind", "selected"); res.code != 0 {
		t.Fatalf("bind selected: %s", res.stderr)
	}
	for _, cfgVal := range []string{decoyDir, ""} {
		assertIsolatedSelected(t, "bare ocp with binding (cfg="+cfgVal+")", h.run(pollutedEnv(cfgVal)))
		assertIsolatedSelected(t, "ocp open with binding (cfg="+cfgVal+")", h.run(pollutedEnv(cfgVal), "open"))
		assertIsolatedSelected(t, "ocp activate with binding (cfg="+cfgVal+")", h.run(pollutedEnv(cfgVal), "activate", "--", "opencode"))

		shellRes := h.run(pollutedEnv(cfgVal), "activate", "--shell")
		if shellRes.code != 0 {
			t.Fatalf("activate --shell: %s", shellRes.stderr)
		}
		for _, wantLine := range []string{
			"export HOME='" + selectedShadow + "'",
			"export XDG_CONFIG_HOME='" + filepath.Join(selectedShadow, ".config") + "'",
			"export OPENCODE_PROFILE='selected'",
			"unset OPENCODE_CONFIG_DIR",
			"unset OPENCODE_DISABLE_EXTERNAL_SKILLS",
			"unset OPENCODE_DISABLE_PROJECT_CONFIG",
		} {
			if !strings.Contains(shellRes.stdout, wantLine+"\n") {
				t.Errorf("activate --shell (cfg=%q) missing %q in:\n%s", cfgVal, wantLine, shellRes.stdout)
			}
		}
	}

	// Installed wrapper (~/.local/bin/opencode) under polluted inherited environment.
	if res := h.run(nil, "install"); res.code != 0 {
		t.Fatalf("ocp install: %s", res.stderr)
	}
	wrapperPath := filepath.Join(h.home, ".local", "bin", "opencode")
	for _, cfgVal := range []string{decoyDir, ""} {
		cmd := exec.Command(wrapperPath, "--model", "opus")
		cmd.Dir = h.cwd
		overrides := pollutedEnv(cfgVal)
		overrides["PATH"] = h.binDir + string(os.PathListSeparator) + filepath.Join(h.home, ".local", "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
		overrides["OCP_OPENCODE_REAL"] = h.stubBin
		cmd.Env = h.baseEnv(overrides)
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("wrapper (cfg=%q): %v\n%s", cfgVal, err, errBuf.String())
		}
		stub := map[string]string{}
		for line := range strings.SplitSeq(out.String(), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && strings.HasPrefix(k, "STUB_") {
				stub[k] = v
			}
		}
		assertIsolatedSelected(t, "installed wrapper (cfg="+cfgVal+")", subResult{
			stdout:   out.String(),
			stderr:   errBuf.String(),
			code:     0,
			launched: true,
			stub:     stub,
		})
	}

	// 3. Without a .ocp binding, OCP_PROFILE="selected" beats .current="decoy".
	if res := h.run(nil, "bind", "--rm"); res.code != 0 {
		t.Fatalf("bind --rm: %s", res.stderr)
	}
	if res := h.run(nil, "open", "decoy"); res.code != 0 {
		t.Fatalf("open decoy to reset .current: %s", res.stderr)
	}
	envSelect := pollutedEnv(decoyDir)
	envSelect[profile.EnvSelect] = "selected"
	assertIsolatedSelected(t, "ocp open via OCP_PROFILE", h.run(envSelect, "open"))
	assertIsolatedSelected(t, "ocp activate via OCP_PROFILE", h.run(envSelect, "activate", "--", "opencode"))

	// 4. V2 state isolation and data isolation override inherited XDG_STATE_HOME / XDG_DATA_HOME.
	if res := h.run(nil, "rm", "selected", "-f"); res.code != 0 {
		t.Fatalf("rm selected: %s", res.stderr)
	}
	if res := h.run(nil, "new", "selected", "--isolate-data"); res.code != 0 {
		t.Fatalf("new selected --isolate-data: %s", res.stderr)
	}
	store := profile.NewStore(h.profiles)
	v2Overrides := pollutedEnv(decoyDir)
	v2Overrides["OCP_STUB_VERSION"] = "2.0.27"
	v2Overrides["XDG_STATE_HOME"] = store.StatePath("decoy")
	v2Overrides["XDG_DATA_HOME"] = store.DataPath("decoy")
	v2Res := h.run(v2Overrides, "open", "--strict", "selected")
	if v2Res.code != 0 || !v2Res.launched {
		t.Fatalf("open V2 strict selected: code = %d, stderr = %q", v2Res.code, v2Res.stderr)
	}
	if got, want := v2Res.stub["STUB_XDG_STATE_HOME"], store.StatePath("selected"); got != want {
		t.Errorf("V2 XDG_STATE_HOME = %q, want %q", got, want)
	}
	if got, want := v2Res.stub["STUB_XDG_DATA_HOME"], store.DataPath("selected"); got != want {
		t.Errorf("isolated XDG_DATA_HOME = %q, want %q", got, want)
	}
	if got := v2Res.stub["STUB_DISABLE_PROJECT_CONFIG"]; got != "1" {
		t.Errorf("V2 strict OPENCODE_DISABLE_PROJECT_CONFIG = %q, want 1", got)
	}
	if got := v2Res.stub["STUB_DISABLE_EXTERNAL_SKILLS"]; got != "<unset>" {
		t.Errorf("V2 strict OPENCODE_DISABLE_EXTERNAL_SKILLS = %q, want <unset>", got)
	}
}
