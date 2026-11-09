package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

func TestExecRunsWithTheShadowHome(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	// exec always isolates: an inherited value must not reach the child.
	t.Setenv(profile.EnvConfigDir, "/inherited/opencode")

	h.mustRun("exec", "backend", "--", "echo", "hi")

	if !h.launcher.called {
		t.Fatal("the command was not run")
	}
	if !strings.HasSuffix(h.launcher.bin, "echo") {
		t.Errorf("bin = %q, want echo resolved on the PATH", h.launcher.bin)
	}
	if strings.Join(h.launcher.args, " ") != "hi" {
		t.Errorf("args = %v, want only the command's arguments", h.launcher.args)
	}

	// The environment is the same as the isolated launch's.
	wantHome := h.store.HomePath("backend")
	if got := h.launcher.envValue("HOME"); got != wantHome {
		t.Errorf("HOME = %q, want %q", got, wantHome)
	}
	if got := h.launcher.envValue("OPENCODE_CONFIG_DIR"); got != "" {
		t.Errorf("OPENCODE_CONFIG_DIR = %q, want empty in isolated mode", got)
	}
}

// The point of exec: ~/.agents inside the sandbox is the profile's, so an
// "npx skills add -g" writes into the profile.
func TestExecPointsAgentsAtTheProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("exec", "backend", "--", "echo", "hi")

	link := filepath.Join(h.store.HomePath("backend"), sandbox.AgentsDir)
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("link .agents: %v", err)
	}
	if want := filepath.Join(h.store.Path("backend"), sandbox.AgentsDir); target != want {
		t.Errorf(".agents -> %q, want %q", target, want)
	}
}

// The "--" is optional, and the command's flags must not be interpreted by ocp.
func TestExecPassesTheCommandFlagsThrough(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("exec", "backend", "echo", "-g", "--force")

	if strings.Join(h.launcher.args, " ") != "-g --force" {
		t.Errorf("args = %v, want the flags passed through untouched", h.launcher.args)
	}
}

func TestExecErrors(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no arguments", []string{"exec"}, "give the profile"},
		{"no command", []string{"exec", "backend"}, "give the command"},
		{"only the separator", []string{"exec", "backend", "--"}, "give the command"},
		{"missing profile", []string{"exec", "ghost", "echo"}, "not found"},
		{"missing command", []string{"exec", "backend", "really-does-not-exist-123"}, "not found on PATH"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := h.run(c.args...)
			if err == nil {
				t.Fatalf("expected an error, output = %q", out)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want it to contain %q", err, c.want)
			}
			if h.launcher.called {
				t.Error("nothing should have been run")
			}
		})
	}
}
