package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// bindDemo creates the demo profile and binds a temporary directory to it, the
// way a project is set up in real use. It returns the harness and the
// profile's shadow home.
func bindDemo(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.mustRun("new", "demo")
	chdir(t, t.TempDir())
	h.mustRun("bind", "demo")
	return h, h.store.HomePath("demo")
}

func TestActivateShell(t *testing.T) {
	h, shadow := bindDemo(t)

	out := h.mustRun("activate", "--shell")
	if want := `export HOME='` + shadow + `'`; !strings.Contains(out, want) {
		t.Errorf("activate --shell = %q, missing %q", out, want)
	}
	if h.launcher.called {
		t.Error("activate --shell should not launch a command")
	}
}

// The launcher evals this output, so it must carry only what ocp changed and
// nothing the shell would expand or refuse to export.
// The launcher evals this output; an isolated profile must lose the inherited
// configuration directory, which only an unset can do.
func TestActivateShellUnsetsTheInheritedConfigDir(t *testing.T) {
	h, _ := bindDemo(t)
	t.Setenv(profile.EnvConfigDir, "/inherited/opencode")

	out := h.mustRun("activate", "--shell")
	if !strings.Contains(out, "unset "+profile.EnvConfigDir+"\n") {
		t.Errorf("activate --shell = %q, want an unset of %s", out, profile.EnvConfigDir)
	}
	if strings.Contains(out, "export "+profile.EnvConfigDir+"=") {
		t.Errorf("activate --shell = %q, want no export in isolated mode", out)
	}
}

// An exported but empty value is still defined: dropping the entry is about
// presence, not content, and the direct launch path removes it either way.
func TestActivateShellUnsetsAnEmptyConfigDir(t *testing.T) {
	h, _ := bindDemo(t)
	t.Setenv(profile.EnvConfigDir, "")

	out := h.mustRun("activate", "--shell")
	if !strings.Contains(out, "unset "+profile.EnvConfigDir+"\n") {
		t.Errorf("activate --shell = %q, want an unset of %s", out, profile.EnvConfigDir)
	}
}

func TestActivateShellUnsetsInheritedStrictVars(t *testing.T) {
	h, _ := bindDemo(t)
	for _, v := range profile.StrictEnv {
		t.Setenv(v.Key, "1")
	}

	out := h.mustRun("activate", "--shell")
	for _, v := range profile.StrictEnv {
		if !strings.Contains(out, "unset "+v.Key+"\n") {
			t.Errorf("activate --shell = %q, want an unset of %s", out, v.Key)
		}
		if strings.Contains(out, "export "+v.Key+"=") {
			t.Errorf("activate --shell = %q, want no export of %s for a non-strict profile", out, v.Key)
		}
	}
}

// Shared mode is the exception: the profile is a layer on the global config,
// so the variable is exported and never unset.
func TestActivateShellExportsTheConfigDirInSharedMode(t *testing.T) {
	h, _ := bindDemo(t)
	t.Setenv(profile.EnvConfigDir, "/inherited/opencode")
	t.Setenv(launch.EnvSharedHome, "1")

	out := h.mustRun("activate", "--shell")
	if want := "export " + profile.EnvConfigDir + "='" + h.store.Path("demo") + "'"; !strings.Contains(out, want) {
		t.Errorf("activate --shell = %q, missing %q", out, want)
	}
	if strings.Contains(out, "unset "+profile.EnvConfigDir) {
		t.Errorf("activate --shell = %q, must not unset in shared mode", out)
	}
}

func TestActivateShellHidesUnchangedEnv(t *testing.T) {
	h, _ := bindDemo(t)
	t.Setenv("OCP_TEST_SECRET", "hunter2")
	t.Setenv("BASH_FUNC_probe%%", "() { :; }")

	out := h.mustRun("activate", "--shell")
	if strings.Contains(out, "OCP_TEST_SECRET") {
		t.Errorf("activate --shell leaked an untouched variable: %q", out)
	}
	if strings.Contains(out, "BASH_FUNC_") {
		t.Errorf("activate --shell exported a name the shell cannot export: %q", out)
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"plain":           "'plain'",
		"abc$def":         "'abc$def'",
		"$(touch /tmp/x)": "'$(touch /tmp/x)'",
		"it's":            `'it'\''s'`,
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestActivateJSON(t *testing.T) {
	h, shadow := bindDemo(t)

	var got activation
	if err := json.Unmarshal([]byte(h.mustRun("activate", "--json")), &got); err != nil {
		t.Fatalf("activate --json is not JSON: %v", err)
	}
	if got.Profile != "demo" || got.Home != shadow {
		t.Errorf("activation = %+v, want profile demo, home %s", got, shadow)
	}
}

func TestActivateHelp(t *testing.T) {
	h, _ := bindDemo(t)

	for _, arg := range []string{"-h", "--help"} {
		out, err := h.run("activate", arg)
		if err != nil {
			t.Fatalf("activate %s: %v\n%s", arg, err, out)
		}
		if !strings.Contains(out, "activate") || !strings.Contains(out, "profile") {
			t.Errorf("activate %s = %q, want the command help", arg, out)
		}
	}
	if h.launcher.called {
		t.Error("help should not launch a command")
	}
}

func TestActivatePassesTargetFlags(t *testing.T) {
	h, _ := bindDemo(t)

	// A command on PATH; the fake launcher receives the arguments instead of
	// the command being run.
	binDir := t.TempDir()
	child := filepath.Join(binDir, "child")
	write(t, child, "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(child, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	h.mustRun("activate", "--", "child", "--some-flag")

	if !h.launcher.called {
		t.Fatal("the command was not launched")
	}
	if h.launcher.bin != child {
		t.Errorf("bin = %q, want %q", h.launcher.bin, child)
	}
	if got, want := strings.Join(h.launcher.args, " "), "--some-flag"; got != want {
		t.Errorf("args = %q, want %q", got, want)
	}
}
