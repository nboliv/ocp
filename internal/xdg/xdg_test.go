package xdg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetReplacesExistingKey(t *testing.T) {
	base := []string{"PATH=/bin", "OPENCODE_CONFIG_DIR=/old", "HOME=/home/x"}
	got := Set(base, "OPENCODE_CONFIG_DIR", "/new")

	if len(got) != len(base) {
		t.Fatalf("env = %v, want %d entries", got, len(base))
	}
	var found int
	for _, kv := range got {
		if strings.HasPrefix(kv, "OPENCODE_CONFIG_DIR=") {
			found++
			if kv != "OPENCODE_CONFIG_DIR=/new" {
				t.Errorf("entry = %q", kv)
			}
		}
	}
	if found != 1 {
		t.Errorf("OPENCODE_CONFIG_DIR appears %d times, want 1", found)
	}
	// The other variables are preserved in order.
	if got[0] != "PATH=/bin" || got[1] != "HOME=/home/x" {
		t.Errorf("env = %v", got)
	}
}

func TestSetAppendsMissingKey(t *testing.T) {
	got := Set([]string{"PATH=/bin"}, "OPENCODE_CONFIG_DIR", "/profile")
	if len(got) != 2 || got[1] != "OPENCODE_CONFIG_DIR=/profile" {
		t.Errorf("env = %v", got)
	}
}

func TestSetDoesNotMatchPrefixOfOtherKey(t *testing.T) {
	base := []string{"OPENCODE_CONFIG_DIR_EXTRA=/x"}
	got := Set(base, "OPENCODE_CONFIG_DIR", "/profile")
	if len(got) != 2 {
		t.Errorf("env = %v, want the similarly named key kept", got)
	}
}

func TestUnsetRemovesEveryOccurrence(t *testing.T) {
	base := []string{"PATH=/bin", "OPENCODE_CONFIG_DIR=/old", "HOME=/home/x", "OPENCODE_CONFIG_DIR=/again"}
	got := Unset(base, "OPENCODE_CONFIG_DIR")

	if len(got) != 2 || got[0] != "PATH=/bin" || got[1] != "HOME=/home/x" {
		t.Errorf("env = %v, want the other entries preserved", got)
	}
}

func TestUnsetDoesNotMatchPrefixOfOtherKey(t *testing.T) {
	base := []string{"OPENCODE_CONFIG_DIR_EXTRA=/x"}
	got := Unset(base, "OPENCODE_CONFIG_DIR")
	if len(got) != 1 {
		t.Errorf("env = %v, want the similarly named key kept", got)
	}
}

func TestLookup(t *testing.T) {
	base := []string{"PATH=/bin", "XDG_DATA_HOME=/data"}
	if got := Lookup(base, DataHome); got != "/data" {
		t.Errorf("Lookup(%s) = %q", DataHome, got)
	}
	// A missing key and a similarly named key must not match.
	if got := Lookup(base, CacheHome); got != "" {
		t.Errorf("Lookup(%s) = %q, want empty", CacheHome, got)
	}
	if got := Lookup([]string{"XDG_DATA_HOME_X=/y"}, DataHome); got != "" {
		t.Errorf("Lookup matched a similarly named key: %q", got)
	}
}

func TestBaseUsesVariableWhenSet(t *testing.T) {
	t.Setenv(DataHome, "/data/explicit")
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/data/explicit" {
		t.Errorf("Base = %q", got)
	}
}

func TestBaseFallsBackToHome(t *testing.T) {
	t.Setenv(DataHome, "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home in the test environment")
	}
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); got != want {
		t.Errorf("Base = %q, want %q", got, want)
	}
}

func TestBaseExpandsTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home in the test environment")
	}
	t.Setenv(DataHome, "~/data")
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "data"); got != want {
		t.Errorf("Base = %q, want %q", got, want)
	}
}

func TestExpandHomeLeavesAbsolutePathAlone(t *testing.T) {
	// A tilde in the middle of the path is not an expansion: only the prefix
	// counts.
	for _, p := range []string{"/tmp/profiles", "relative/x", "/tmp/~/x"} {
		got, err := ExpandHome(p)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Clean(p) {
			t.Errorf("ExpandHome(%q) = %q", p, got)
		}
	}
}
