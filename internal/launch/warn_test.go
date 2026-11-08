package launch

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHome builds a test home with a folder OpenCode would find walking up from
// the cwd.
//
// It touches neither $HOME nor the process directory: WarnCwdLeak takes both as
// arguments, so describing the environment is enough — and the tests can run in
// parallel without fighting over global state.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	// On macOS TempDir comes under /var, which is a link to /private/var;
	// CheckCwd compares strings, so both paths must come from the same source.
	return home
}

func TestWarnCwdLeakWarnsInsideHome(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, false)

	got := buf.String()
	if !strings.Contains(got, "~/.claude") || !strings.Contains(got, "isolation") {
		t.Errorf("warning = %q", got)
	}
	// The hint has to be a command that exists: "--strict" is a flag of "open",
	// so "ocp --strict" is rejected before the profile is ever read.
	if !strings.Contains(got, "ocp open --strict <profile>") {
		t.Errorf("warning = %q, want a hint that spells out the open command", got)
	}
}

func TestWarnCwdLeakSilentInSharedMode(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, true, false)

	if buf.Len() != 0 {
		t.Errorf("warning = %q, want silence: --shared promises no isolation", buf.String())
	}
}

func TestWarnCwdLeakSilentInStrictMode(t *testing.T) {
	home := fakeHome(t)

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, true)

	if buf.Len() != 0 {
		t.Errorf("warning = %q, want silence: strict mode closes that gap", buf.String())
	}
}

func TestWarnCwdLeakRespectsOptOut(t *testing.T) {
	home := fakeHome(t)
	t.Setenv(EnvNoCwdWarning, "1")

	var buf bytes.Buffer
	WarnCwdLeak(&buf, home, home, false, false)

	if buf.Len() != 0 {
		t.Errorf("warning = %q, want silence with %s set", buf.String(), EnvNoCwdWarning)
	}
}

func TestWarnCwdLeakSilentInsideRepo(t *testing.T) {
	home := fakeHome(t)
	repo := filepath.Join(home, "project")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	WarnCwdLeak(&buf, repo, home, false, false)

	if buf.Len() != 0 {
		t.Errorf("warning = %q, want silence: the repo stops the search", buf.String())
	}
}

func TestWarnCwdLeakSilentWithoutEnvironment(t *testing.T) {
	home := fakeHome(t)

	// Without knowing where it is, the warning has nothing to say — and must
	// never block the launch over it.
	for _, tc := range []struct{ cwd, home string }{
		{"", home},
		{home, ""},
		{"", ""},
	} {
		var buf bytes.Buffer
		WarnCwdLeak(&buf, tc.cwd, tc.home, false, false)
		if buf.Len() != 0 {
			t.Errorf("WarnCwdLeak(%q, %q) = %q, want silence", tc.cwd, tc.home, buf.String())
		}
	}
}
