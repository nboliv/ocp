package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/term"
)

// fakeLauncher records the call instead of running opencode.
type fakeLauncher struct {
	called bool
	bin    string
	args   []string
	env    []string
	err    error
}

func (f *fakeLauncher) Launch(bin string, args []string, env []string) error {
	f.called = true
	f.bin = bin
	f.args = args
	f.env = env
	return f.err
}

func (f *fakeLauncher) envValue(key string) string {
	prefix := key + "="
	value := ""
	for _, kv := range f.env {
		if after, ok := strings.CutPrefix(kv, prefix); ok {
			value = after
		}
	}
	return value
}

type harness struct {
	t        *testing.T
	store    *profile.Store
	launcher *fakeLauncher
	stdin    *bytes.Buffer
	// home is the fake real home the commands see. Empty falls back to the
	// process's own, which the tests that do not care about global roots use.
	home string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := filepath.Join(t.TempDir(), "profiles")
	// Needed by the completion functions, which open the Store from the
	// environment.
	t.Setenv(profile.EnvProfilesDir, root)
	// Avoids depending on opencode being installed.
	t.Setenv(launch.EnvBin, "/bin/echo")

	// The variables ocp itself reads must not leak in from the shell of
	// whoever runs the tests: with OCP_PROFILE set, for instance, the
	// interactive menu would never appear. TMUX is on the list because the
	// window rename would call the real tmux during the test.
	for _, key := range []string{
		profile.EnvSelect,
		launch.EnvSharedHome,
		launch.EnvStrict,
		term.EnvNoRename,
		launch.EnvNoCwdWarning,
		"OPENCODE_DISABLE_EXTERNAL_SKILLS",
		"OPENCODE_DISABLE_PROJECT_CONFIG",
		"OPENCODE_CLI_CONFIG_CONTENT",
		"TMUX",
	} {
		t.Setenv(key, "")
	}

	return &harness{
		t:        t,
		store:    profile.NewStore(root),
		launcher: &fakeLauncher{},
		stdin:    &bytes.Buffer{},
	}
}

// run executes ocp with args and returns the combined stdout+stderr and the
// error.
func (h *harness) run(args ...string) (string, error) {
	h.t.Helper()
	env := &Env{Store: h.store, Launcher: h.launcher}
	if h.home != "" {
		env.Home = func() (string, error) { return h.home, nil }
	}
	cmd := NewRootCmd(env)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(h.stdin)
	// A non-nil slice: with nil, cobra falls back to os.Args, which in a test
	// carries "go test"'s own flags.
	cmd.SetArgs(append([]string{}, args...))

	err := cmd.Execute()
	return out.String(), err
}

func (h *harness) mustRun(args ...string) string {
	h.t.Helper()
	out, err := h.run(args...)
	if err != nil {
		h.t.Fatalf("ocp %v: %v\n%s", args, err, out)
	}
	return out
}

func TestListEmptyProfilesDir(t *testing.T) {
	h := newHarness(t)
	out := h.mustRun("list")
	if !strings.Contains(out, "no profiles") || !strings.Contains(out, "ocp new") {
		t.Errorf("output = %q", out)
	}
}

func TestNewThenList(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	out := h.mustRun("list")
	if !strings.Contains(out, "backend") || !strings.Contains(out, "frontend") {
		t.Errorf("list = %q", out)
	}

	// The structure on disk.
	dir := h.store.Path("backend")
	for _, p := range []string{
		profile.ConfigFile,
		filepath.Join(profile.AgentDir, "backend.md"),
		profile.SkillsDir,
		profile.PluginDir,
	} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("%s is missing: %v", p, err)
		}
	}
}

func TestNewDuplicateFails(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if _, err := h.run("new", "backend"); err == nil {
		t.Fatal("expected an error when recreating the profile")
	}
}

func TestNewRejectsInvalidEngine(t *testing.T) {
	h := newHarness(t)
	if _, err := h.run("new", "backend", "--engine", "v3"); err == nil {
		t.Fatal("new accepted an unsupported engine")
	}
}

// A read-only profile root must fail loudly instead of silently creating a
// partial profile — and it must not escape the root looking for a writable
// spot.
func TestCreateOnReadOnlyRootFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses file permissions")
	}
	h := newHarness(t)
	root := h.store.Root
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })

	if _, err := h.run("new", "backend"); err == nil {
		t.Fatal("expected an error creating a profile in a read-only root")
	}
	if _, err := os.Stat(h.store.Path("backend")); !os.IsNotExist(err) {
		t.Errorf("a partial profile was left behind: %v", err)
	}
}

func TestProfileOptionLabels(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "isolated", "--isolate-data")
	h.mustRun("new", "stricter", "--strict")

	names, err := h.store.List()
	if err != nil {
		t.Fatal(err)
	}
	opts := optionsFromStore(h.store, names, "isolated")

	labels := make([]string, len(opts))
	for i, o := range opts {
		labels[i] = o.label()
	}
	want := []string{
		"backend (v1)",
		"isolated * current (v1, isolated)",
		"stricter (v1, strict)",
	}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Errorf("labels = %v, want %v", labels, want)
	}
}

func TestCreateCommandsNeedArgumentsWithoutTerminal(t *testing.T) {
	h := newHarness(t)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"new"}, "give the profile name"},
		{[]string{"import"}, "give the profile name"},
		{[]string{"clone"}, "give the source and the name"},
		{[]string{"clone", "backend"}, "give the source and the name"},
	} {
		_, err := h.run(tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ocp %v: error = %v, want %q", tc.args, err, tc.want)
		}
	}

	if names, _ := h.store.List(); len(names) != 0 {
		t.Errorf("a missing argument should create nothing, got %v", names)
	}
}

func TestListingCommandsOnEmptyProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out := h.mustRun("agents", "backend"); !strings.Contains(out, "backend") {
		t.Errorf("agents = %q", out)
	}
	if out := h.mustRun("skills", "backend"); !strings.Contains(out, "no skills") {
		t.Errorf("skills = %q", out)
	}
	if out := h.mustRun("plugins", "backend"); !strings.Contains(out, "no plugins") {
		t.Errorf("plugins = %q", out)
	}
}

func TestListingCommandsWithContent(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	dir := h.store.Path("backend")

	write(t, filepath.Join(dir, profile.AgentDir, "reviewer.md"),
		"---\nname: reviewer\ndescription: Reviews PRs\n---\n")
	write(t, filepath.Join(dir, profile.AgentDir, "no-fm.md"), "# raw\n")
	write(t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publishes the app\n---\n")
	write(t, filepath.Join(dir, profile.SkillsDir, "incomplete", "notes.md"), "x")
	write(t, filepath.Join(dir, profile.PluginDir, "hooks.ts"), "export default {}\n")

	agents := h.mustRun("agents", "backend")
	for _, want := range []string{"reviewer", "Reviews PRs", "no-fm", "(no description)"} {
		if !strings.Contains(agents, want) {
			t.Errorf("agents = %q, missing %q", agents, want)
		}
	}

	skills := h.mustRun("skills", "backend")
	for _, want := range []string{"deploy", "Publishes the app", "incomplete", "(no SKILL.md)"} {
		if !strings.Contains(skills, want) {
			t.Errorf("skills = %q, missing %q", skills, want)
		}
	}

	if plugins := h.mustRun("plugins", "backend"); !strings.Contains(plugins, "hooks") {
		t.Errorf("plugins = %q", plugins)
	}
}

func TestCommandsOnMissingProfileSuggest(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	for _, args := range [][]string{
		{"agents", "nope"},
		{"skills", "nope"},
		{"plugins", "nope"},
		{"path", "nope"},
		{"show", "nope"},
		{"clone", "nope", "new"},
	} {
		_, err := h.run(args...)
		if err == nil {
			t.Errorf("ocp %v should fail", args)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "not found") || !strings.Contains(msg, "backend") {
			t.Errorf("ocp %v: error = %q, should suggest the profiles", args, msg)
		}
	}
}

func TestCloneCommand(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("clone", "backend", "backend-v2")

	dst := h.store.Path("backend-v2")
	data, err := os.ReadFile(filepath.Join(dst, profile.AgentDir, "backend-v2.md"))
	if err != nil {
		t.Fatalf("renamed agent: %v", err)
	}
	if got := profile.ParseFrontmatter(data).String("name"); got != "backend-v2" {
		t.Errorf("name = %q, want backend-v2", got)
	}
	cfg, err := os.ReadFile(filepath.Join(dst, profile.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), `"default_agent": "backend-v2"`) {
		t.Errorf("opencode.json = %s", cfg)
	}
}

func TestPathAndCurrent(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if got := strings.TrimSpace(h.mustRun("path", "backend")); got != h.store.Path("backend") {
		t.Errorf("path = %q", got)
	}

	if _, err := h.run("current"); err == nil {
		t.Error("current with no prior use should fail")
	}

	h.mustRun("open", "backend")
	if got := strings.TrimSpace(h.mustRun("current")); got != "backend" {
		t.Errorf("current = %q", got)
	}
	if out := h.mustRun("list"); !strings.Contains(out, "* backend") {
		t.Errorf("list should mark the current profile: %q", out)
	}
}

func TestOpenIsolatesProfileWithShadowHome(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("open", "backend", "--model", "opus", "-x", "file.md")

	if !h.launcher.called {
		t.Fatal("the launcher was not called")
	}
	if got, want := strings.Join(h.launcher.args, " "), "--model opus -x file.md"; got != want {
		t.Errorf("args = %q, want %q", got, want)
	}

	// opencode runs in a shadow HOME, not in the real home.
	shadow := h.launcher.envValue("HOME")
	if want := h.store.HomePath("backend"); shadow != want {
		t.Errorf("HOME = %q, want %q", shadow, want)
	}
	if got, want := h.launcher.envValue("XDG_CONFIG_HOME"), filepath.Join(shadow, ".config"); got != want {
		t.Errorf("XDG_CONFIG_HOME = %q, want %q", got, want)
	}

	// And inside it, ~/.config/opencode IS the profile.
	target, err := os.Readlink(filepath.Join(shadow, ".config", "opencode"))
	if err != nil {
		t.Fatalf("link .config/opencode: %v", err)
	}
	if want := h.store.Path("backend"); target != want {
		t.Errorf(".config/opencode -> %q, want %q", target, want)
	}

	// OPENCODE_CONFIG_DIR is not set: in the sandbox it would cause a double
	// load.
	if got := h.launcher.envValue(profile.EnvConfigDir); got != "" {
		t.Errorf("%s = %q, should stay empty in isolated mode", profile.EnvConfigDir, got)
	}
}

func TestOpenSharedModeKeepsGlobalConfig(t *testing.T) {
	for _, args := range [][]string{{"open", "--shared", "backend"}, {"open", "--shared-home", "backend"}} {
		t.Run(args[1], func(t *testing.T) {
			h := newHarness(t)
			h.mustRun("new", "backend")
			h.mustRun(args...)

			if got, want := h.launcher.envValue(profile.EnvConfigDir), h.store.Path("backend"); got != want {
				t.Errorf("%s = %q, want %q", profile.EnvConfigDir, got, want)
			}
			if got := h.launcher.envValue("HOME"); got == h.store.HomePath("backend") {
				t.Error("shared mode should not build a shadow HOME")
			}
		})
	}
}

func TestOpenSharedModeViaEnv(t *testing.T) {
	h := newHarness(t)
	t.Setenv(launch.EnvSharedHome, "1")
	h.mustRun("new", "backend")
	h.mustRun("open", "backend")

	if got, want := h.launcher.envValue(profile.EnvConfigDir), h.store.Path("backend"); got != want {
		t.Errorf("%s = %q, want %q", profile.EnvConfigDir, got, want)
	}
}

// The first token is a command: a profile name there is a mistake, not a
// launch, and it never reaches opencode.
func TestUnknownCommandIsAnError(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out, err := h.run("lst")
	if err == nil {
		t.Fatalf("ocp lst should fail, got %q", out)
	}
	if msg := err.Error(); !strings.Contains(msg, `unknown command "lst"`) || !strings.Contains(msg, `"list"`) {
		t.Errorf("error = %q, want the unknown command and the closest one", msg)
	}

	if _, err := h.run("bakend"); err == nil || !strings.Contains(err.Error(), `unknown command "bakend"`) {
		t.Errorf("error = %v, want the unknown command named", err)
	}
	if h.launcher.called {
		t.Error("an unknown command should not have called opencode")
	}
}

// The suggestion is the closest command, not cobra's first candidate: "shw" is
// one edit from "show" and two from "new", which is registered first. Case does
// not change the answer, because the candidates come from a case-insensitive
// threshold.
func TestUnknownCommandSuggestsTheClosest(t *testing.T) {
	for _, typed := range []string{"shw", "SHW"} {
		h := newHarness(t)
		_, err := h.run(typed)
		if err == nil {
			t.Fatalf("ocp %s should fail", typed)
		}
		if !strings.Contains(err.Error(), `did you mean "show"?`) {
			t.Errorf("ocp %s: error = %v, want a suggestion of show", typed, err)
		}
	}
}

func TestOpenMissingProfileDoesNotLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if _, err := h.run("open", "nope"); err == nil {
		t.Fatal("expected an error")
	}
	if h.launcher.called {
		t.Error("it should not have called opencode")
	}
}

func TestOpenPropagatesExitCode(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.launcher.err = &launch.ExitError{Code: 42}

	_, err := h.run("open", "backend")
	exitErr, ok := err.(*launch.ExitError)
	if !ok {
		t.Fatalf("error = %T (%v), want *launch.ExitError", err, err)
	}
	if exitErr.Code != 42 {
		t.Errorf("code = %d, want 42", exitErr.Code)
	}
}

// Bare ocp and "ocp open" with no profile are the same path, so neither can
// drift: both end in the menu when nothing decides.
func TestRootInteractivePicker(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	h.stdin.WriteString("2\n")
	out := h.mustRun()

	if !strings.Contains(out, "1) backend") || !strings.Contains(out, "2) frontend") {
		t.Errorf("menu = %q", out)
	}
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if want := h.store.Path("frontend"); target != want {
		t.Errorf("chosen profile = %q, want %q", target, want)
	}
}

func TestOpenWithoutProfileShowsMenu(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())
	h.mustRun("new", "backend")

	h.stdin.WriteString("1\n")
	out := h.mustRun("open")

	if !strings.Contains(out, "1) backend") {
		t.Errorf("menu = %q", out)
	}
	if want := h.store.Path("backend"); h.launcher.envValue("HOME") != h.store.HomePath("backend") {
		t.Errorf("HOME = %q, want the shadow of %q", h.launcher.envValue("HOME"), want)
	}
}

func TestOpenWithoutProfileUsesBinding(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")
	h.mustRun("bind", "backend")

	out := h.mustRun("open")
	if !strings.Contains(out, `profile "backend" (binding in`) {
		t.Errorf("output = %q, want the binding note", out)
	}
	if want := h.store.Path("backend"); h.launcher.envValue("HOME") != h.store.HomePath("backend") {
		t.Errorf("HOME = %q, want the shadow of %q", h.launcher.envValue("HOME"), want)
	}
}

func TestOpenWithoutProfileUsesEnv(t *testing.T) {
	h := newHarness(t)
	chdir(t, t.TempDir())
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")
	t.Setenv(profile.EnvSelect, "frontend")

	h.mustRun("open")
	if want := h.store.HomePath("frontend"); h.launcher.envValue("HOME") != want {
		t.Errorf("HOME = %q, want %q", h.launcher.envValue("HOME"), want)
	}
}

func TestRootInteractivePickerErrors(t *testing.T) {
	h := newHarness(t)

	// With no profiles.
	if _, err := h.run(); err == nil {
		t.Error("a menu with no profiles should fail")
	}

	h.mustRun("new", "backend")
	h.stdin.WriteString("99\n")
	if _, err := h.run(); err == nil {
		t.Error("an out-of-range choice should fail")
	}
	if h.launcher.called {
		t.Error("it should not have called opencode")
	}
}

func TestRootHelpDoesNotLaunch(t *testing.T) {
	h := newHarness(t)
	for _, arg := range []string{"--help", "-h", "help"} {
		out := h.mustRun(arg)
		if !strings.Contains(out, "ocp") {
			t.Errorf("ocp %s = %q", arg, out)
		}
		if h.launcher.called {
			t.Fatalf("ocp %s should not run opencode", arg)
		}
	}
}

func TestRootUnknownFlagIsExplained(t *testing.T) {
	h := newHarness(t)
	_, err := h.run("--does-not-exist")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestProfileCompletion(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "backoffice")
	h.mustRun("new", "frontend")

	env := &Env{Store: h.store, Launcher: h.launcher}
	root := NewRootCmd(env)

	tests := []struct {
		name string
		fn   func() ([]string, cobra.ShellCompDirective)
		want []string
	}{
		{
			name: "the root adds nothing to the command completion",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeRoot(root, nil, "back") },
			want: nil,
		},
		{
			name: "open completes profiles",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeOpen(root, nil, "back") },
			want: []string{"backend", "backoffice"},
		},
		{
			name: "open with no prefix",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeOpen(root, nil, "") },
			want: []string{"backend", "backoffice", "frontend"},
		},
		{
			name: "open completes profiles after its own flags",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeOpen(root, []string{"--shared"}, "front") },
			want: []string{"frontend"},
		},
		{
			name: "open does not complete opencode arguments",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return completeOpen(root, []string{"backend"}, "")
			},
			want: nil,
		},
		{
			name: "path completes profiles",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return CompleteProfiles(1)(root, nil, "front")
			},
			want: []string{"frontend"},
		},
		{
			name: "clone only completes the first argument",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return CompleteProfiles(1)(root, []string{"backend"}, "")
			},
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := tc.fn()
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("completion = %v, want %v", got, tc.want)
			}
		})
	}
}

// What the shell sees, not what the function returns: the first position lists
// commands only, and profiles come after "open".
func TestFirstPositionCompletesCommandsOnly(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	out := h.mustRun("__complete", "")
	if !strings.Contains(out, "open\t") {
		t.Errorf("first position does not offer the open command: %q", out)
	}
	if strings.Contains(out, "backend") {
		t.Errorf("first position still offers a profile name: %q", out)
	}
}

func TestCompletionAfterOpen(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "backoffice")

	out := h.mustRun("__complete", "open", "")
	for _, want := range []string{"backend", "backoffice"} {
		if !strings.Contains(out, want) {
			t.Errorf("completion after open = %q, missing %q", out, want)
		}
	}
}

func TestCompletionCommandExists(t *testing.T) {
	h := newHarness(t)
	for _, shell := range []string{"bash", "zsh"} {
		out := h.mustRun("completion", shell)
		if !strings.Contains(out, "ocp") {
			t.Errorf("completion %s does not mention ocp", shell)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
