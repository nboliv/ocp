package cli

// Cross-check of model/isolation/Isolation.tla against the environment the
// real binary hands to opencode.
//
// The TLA+ model states the isolation contract over abstract outcomes; this
// file runs the representative cases in model/isolation/cases.json through the
// four launch paths and compares the concrete environment. The model is the
// specification, the process is the ground truth: neither is treated as proof
// of the other, and the model is not a proof of the program.

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

const isolationCasesPath = "../../model/isolation/cases.json"

type isolationTable struct {
	Cases []isolationCase `json:"cases"`
}

type isolationCase struct {
	Name               string             `json:"name"`
	Path               string             `json:"path"`
	EffectiveMode      string             `json:"effectiveMode"`
	Engine             string             `json:"engine"`
	DataIso            bool               `json:"dataIso"`
	Strict             bool               `json:"strict"`
	InheritedConfigDir string             `json:"inheritedConfigDir"`
	Profile            string             `json:"profile"`
	Markers            []string           `json:"markers"`
	Args               []string           `json:"args"`
	Env                map[string]string  `json:"env"`
	Expect             map[string]*string `json:"expect"`
}

func loadIsolationTable(t *testing.T) isolationTable {
	t.Helper()
	data, err := os.ReadFile(isolationCasesPath)
	if err != nil {
		t.Fatalf("read the model cases: %v", err)
	}
	var table isolationTable
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatalf("parse %s: %v", isolationCasesPath, err)
	}
	if len(table.Cases) == 0 {
		t.Fatalf("%s has no cases", isolationCasesPath)
	}
	return table
}

// TestIsolationModelCases runs every representative case through its launch
// path and compares the environment with the model's expectation.
func TestIsolationModelCases(t *testing.T) {
	ocpBin := buildOCPBinary(t)
	for _, c := range loadIsolationTable(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			h := newSubHarness(t, ocpBin)
			prepareIsolationProfile(t, h, c)
			switch c.Path {
			case "open", "exec":
				res := h.runOrFail(t, isolationOverrides(c), expandIsolationArgs(h, c.Args)...)
				assertIsolationEnv(t, h, c, isolationStubEnv(res.stub))
			case "activate":
				res := h.runOrFail(t, isolationOverrides(c), "activate", "--shell")
				env := isolationEnvMap(h, isolationOverrides(c))
				applyActivationOutput(env, res.stdout)
				assertIsolationEnv(t, h, c, env)
			case "launcher":
				wrapper := installIsolationLauncher(t, h)
				env := h.baseEnv(isolationOverrides(c))
				cmd := exec.Command(wrapper)
				cmd.Dir = h.cwd
				cmd.Env = env
				var stdout, stderr bytes.Buffer
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				if err := cmd.Run(); err != nil {
					t.Fatalf("run the installed launcher: %v\n%s", err, stderr.String())
				}
				assertIsolationEnv(t, h, c, parseStubEnv(stdout.String()))
			default:
				t.Fatalf("unknown launch path %q", c.Path)
			}
		})
	}
}

// TestIsolationModelPaths checks that the table covers the four entry points
// and that every pair of cases with the same effective inputs expects the same
// environment — the property the model states as one contract.
func TestIsolationModelPaths(t *testing.T) {
	table := loadIsolationTable(t)
	paths := map[string]int{}
	type group struct {
		first isolationCase
	}
	groups := map[string]group{}
	for _, c := range table.Cases {
		paths[c.Path]++
		key := c.EffectiveMode + "/" + c.Engine + "/" + boolKey(c.DataIso) + "/" + boolKey(c.Strict)
		previous, seen := groups[key]
		if !seen {
			groups[key] = group{first: c}
			continue
		}
		names := map[string]bool{}
		for name := range previous.first.Expect {
			names[name] = true
		}
		for name := range c.Expect {
			names[name] = true
		}
		for name := range names {
			if !sameExpectation(previous.first.Expect[name], c.Expect[name]) {
				t.Errorf("%s and %s share inputs %s but disagree on %s", previous.first.Name, c.Name, key, name)
			}
		}
	}
	for _, path := range []string{"open", "exec", "activate", "launcher"} {
		if paths[path] == 0 {
			t.Errorf("no representative case covers the %q launch path", path)
		}
	}
}

// TestIsolationModelTable holds the case table itself to the contract, so a
// wrong expectation cannot quietly become the reference.
func TestIsolationModelTable(t *testing.T) {
	axes := map[string]map[string]bool{
		"effectiveMode": {}, "engine": {}, "dataIso": {}, "strict": {}, "inheritedConfigDir": {},
	}
	for _, c := range loadIsolationTable(t).Cases {
		axes["effectiveMode"][c.EffectiveMode] = true
		axes["engine"][c.Engine] = true
		axes["dataIso"][boolKey(c.DataIso)] = true
		axes["strict"][boolKey(c.Strict)] = true
		axes["inheritedConfigDir"][c.InheritedConfigDir] = true
		checkIsolationCaseContract(t, c)
		checkInheritedConfigLabel(t, c)
	}
	for name, want := range map[string][]string{
		"effectiveMode":      {"isolated", "shared"},
		"engine":             {profile.EngineV1, profile.EngineV2},
		"dataIso":            {"false", "true"},
		"strict":             {"false", "true"},
		"inheritedConfigDir": {"unset", "global"},
	} {
		for _, value := range want {
			if !axes[name][value] {
				t.Errorf("no case covers %s = %q", name, value)
			}
		}
	}
}

// checkIsolationCaseContract states the model's invariants over the table:
// the outcomes must already obey them before the binary is involved.
func checkIsolationCaseContract(t *testing.T, c isolationCase) {
	t.Helper()
	shadow := "$PROFILES/.homes/" + c.Profile
	profileDir := "$PROFILES/" + c.Profile
	wantState := "$XDG_STATE_HOME"
	if c.Engine == profile.EngineV2 {
		wantState = shadow + "/.ocp-state"
	}
	wantData := "$XDG_DATA_HOME"
	if c.DataIso {
		wantData = "$PROFILES/.data/" + c.Profile
	}
	want := map[string]*string{
		"XDG_DATA_HOME":    &wantData,
		"XDG_STATE_HOME":   &wantState,
		"OPENCODE_PROFILE": &c.Profile,
	}
	if c.EffectiveMode == "isolated" {
		home, configHome, absent := shadow, shadow+"/.config", (*string)(nil)
		want["HOME"], want["XDG_CONFIG_HOME"], want["OPENCODE_CONFIG_DIR"] = &home, &configHome, absent
	} else if c.EffectiveMode == "shared" {
		home, configHome, configDir := "$HOME", "$XDG_CONFIG_HOME", profileDir
		want["HOME"], want["XDG_CONFIG_HOME"], want["OPENCODE_CONFIG_DIR"] = &home, &configHome, &configDir
	}
	switch {
	case !c.Strict:
		want["OPENCODE_DISABLE_EXTERNAL_SKILLS"] = nil
		want["OPENCODE_DISABLE_PROJECT_CONFIG"] = nil
	case c.Engine == profile.EngineV2:
		one := "1"
		want["OPENCODE_DISABLE_PROJECT_CONFIG"] = &one
		want["OPENCODE_DISABLE_EXTERNAL_SKILLS"] = nil
	default:
		one := "1"
		want["OPENCODE_DISABLE_EXTERNAL_SKILLS"] = &one
		want["OPENCODE_DISABLE_PROJECT_CONFIG"] = &one
	}
	for name, expected := range want {
		got, ok := c.Expect[name]
		if !ok {
			got = nil
		}
		if !sameExpectation(expected, got) {
			t.Errorf("%s: %s = %v, the contract says %v", c.Name, name, describeExpectation(got), describeExpectation(expected))
		}
	}
}

// checkInheritedConfigLabel keeps the axis honest: the case must actually
// inject the value its label claims, or the table would count an axis it never
// exercises.
func checkInheritedConfigLabel(t *testing.T, c isolationCase) {
	t.Helper()
	value, injected := c.Env["OPENCODE_CONFIG_DIR"]
	switch c.InheritedConfigDir {
	case "global":
		if !injected || value == "" {
			t.Errorf("%s: inheritedConfigDir = global but the case injects no OPENCODE_CONFIG_DIR", c.Name)
		}
	case "unset":
		if injected {
			t.Errorf("%s: inheritedConfigDir = unset but the case injects %q", c.Name, value)
		}
	default:
		t.Errorf("%s: unknown inheritedConfigDir %q", c.Name, c.InheritedConfigDir)
	}
}

func sameExpectation(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func describeExpectation(v *string) string {
	if v == nil {
		return "unset"
	}
	return *v
}

func boolKey(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// prepareIsolationProfile creates the profile a case needs, with its markers.
func prepareIsolationProfile(t *testing.T, h *subHarness, c isolationCase) {
	t.Helper()
	if c.Profile == "" {
		t.Fatalf("%s: the case names no profile", c.Name)
	}
	if res := h.run(nil, "new", c.Profile); res.code != 0 {
		t.Fatalf("ocp new %s: code = %d, stderr = %q", c.Profile, res.code, res.stderr)
	}
	dir := filepath.Join(h.profiles, c.Profile)
	for _, m := range c.Markers {
		var file, content string
		switch m {
		case "strict":
			file, content = profile.StrictMarker, "1\n"
		case "data":
			file, content = profile.DataMarker, "1\n"
		case "v2":
			file, content = profile.EngineMarker, profile.EngineV2+"\n"
		default:
			t.Fatalf("%s: unknown marker %q", c.Name, m)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
			t.Fatalf("%s: write %s: %v", c.Name, file, err)
		}
	}
	if c.Path == "activate" || c.Path == "launcher" {
		if res := h.run(nil, "bind", c.Profile); res.code != 0 {
			t.Fatalf("ocp bind %s: code = %d, stderr = %q", c.Profile, res.code, res.stderr)
		}
	}
}

func installIsolationLauncher(t *testing.T, h *subHarness) string {
	t.Helper()
	if res := h.run(nil, "install"); res.code != 0 {
		t.Fatalf("ocp install: code = %d, stderr = %q", res.code, res.stderr)
	}
	wrapper := filepath.Join(h.home, ".local", "bin", "opencode")
	if _, err := os.Stat(wrapper); err != nil {
		t.Fatalf("the installed launcher is missing: %v", err)
	}
	return wrapper
}

func (h *subHarness) runOrFail(t *testing.T, overrides map[string]string, args ...string) subResult {
	t.Helper()
	res := h.run(overrides, args...)
	if res.code != 0 {
		t.Fatalf("ocp %v: code = %d, stderr = %q", args, res.code, res.stderr)
	}
	return res
}

func isolationOverrides(c isolationCase) map[string]string {
	overrides := map[string]string{}
	maps.Copy(overrides, c.Env)
	return overrides
}

func expandIsolationArgs(h *subHarness, args []string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = expandIsolationValue(h, arg)
	}
	return out
}

var isolationPlaceholders = []string{
	"$PROFILES", "$XDG_CONFIG_HOME", "$XDG_DATA_HOME", "$XDG_STATE_HOME", "$STUB", "$HOME",
}

func expandIsolationValue(h *subHarness, value string) string {
	replacements := map[string]string{
		"$PROFILES":        h.profiles,
		"$XDG_CONFIG_HOME": h.xdgConfig,
		"$XDG_DATA_HOME":   h.xdgData,
		"$XDG_STATE_HOME":  h.xdgState,
		"$STUB":            h.stubBin,
		"$HOME":            h.home,
	}
	for _, key := range isolationPlaceholders {
		value = strings.ReplaceAll(value, key, replacements[key])
	}
	return value
}

func isolationEnvMap(h *subHarness, overrides map[string]string) map[string]string {
	env := map[string]string{}
	for _, kv := range h.baseEnv(overrides) {
		key, value, _ := strings.Cut(kv, "=")
		env[key] = value
	}
	return env
}

func parseStubEnv(stdout string) map[string]string {
	env := map[string]string{}
	for line := range strings.SplitSeq(stdout, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if name, val, ok := stubEntry(key, value); ok {
			env[name] = val
		}
	}
	return env
}

func isolationStubEnv(stub map[string]string) map[string]string {
	env := map[string]string{}
	for key, value := range stub {
		if name, val, ok := stubEntry(key, value); ok {
			env[name] = val
		}
	}
	return env
}

// stubEntry maps one STUB_ line to the environment variable it reports. The
// stub prints OPENCODE_CONFIG_DIR with a <unset> marker and the strict-mode
// variables without the OPENCODE_ prefix.
func stubEntry(key, value string) (string, string, bool) {
	if !strings.HasPrefix(key, "STUB_") {
		return "", "", false
	}
	key = strings.TrimPrefix(key, "STUB_")
	if strings.HasPrefix(key, "DISABLE_") {
		key = "OPENCODE_" + key
	}
	if value == "<unset>" || value == "" {
		return "", "", false
	}
	return key, value, true
}

var (
	activationExport = regexp.MustCompile(`^export ([A-Za-z_][A-Za-z0-9_]*)='(.*)'$`)
	activationUnset  = regexp.MustCompile(`^unset ([A-Za-z_][A-Za-z0-9_]*)$`)
)

// applyActivationOutput applies `ocp activate --shell` to an environment the
// way the installed launcher does: eval, then exec.
func applyActivationOutput(env map[string]string, out string) {
	for line := range strings.SplitSeq(out, "\n") {
		if m := activationExport.FindStringSubmatch(line); m != nil {
			env[m[1]] = strings.ReplaceAll(m[2], `'\''`, `'`)
			continue
		}
		if m := activationUnset.FindStringSubmatch(line); m != nil {
			delete(env, m[1])
		}
	}
}

// isolationTrackedKeys is every variable the cross-check compares. A key the
// table omits is an assertion that the variable is unset, so a strict-mode or
// config-dir leak on any launch path fails here instead of being skipped.
var isolationTrackedKeys = []string{
	"HOME",
	"XDG_CONFIG_HOME",
	"OPENCODE_CONFIG_DIR",
	"XDG_DATA_HOME",
	"XDG_STATE_HOME",
	"OPENCODE_PROFILE",
	"OPENCODE_DISABLE_EXTERNAL_SKILLS",
	"OPENCODE_DISABLE_PROJECT_CONFIG",
}

func assertIsolationEnv(t *testing.T, h *subHarness, c isolationCase, got map[string]string) {
	t.Helper()
	for _, key := range isolationTrackedKeys {
		want := c.Expect[key]
		value, present := got[key]
		if want == nil {
			if present {
				t.Errorf("%s = %q, want unset", key, value)
			}
			continue
		}
		expected := expandIsolationValue(h, *want)
		if !present || value != expected {
			t.Errorf("%s = %q (present %v), want %q", key, value, present, expected)
		}
	}
}
