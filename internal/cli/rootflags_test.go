package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
)

func newRootForFlags(t *testing.T) *cobra.Command {
	t.Helper()
	cmd := NewRootCmd(&Env{})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	return cmd
}

// Every flag the root declares must be consumed by the scanner. A name added
// to the table but not consulted here — the failure this test exists for —
// comes back as "unknown flag".
func TestRootFlagsAreRecognized(t *testing.T) {
	cmd := newRootForFlags(t)
	for _, name := range RootFlags() {
		opts := launch.Options{}
		rename := true
		rest, _, err := parseRootFlags(cmd, []string{name}, &opts, &rename)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(rest) != 0 {
			t.Errorf("%s: rest = %v, want none", name, rest)
		}
	}
}

func TestParseRootFlagsSetsOptions(t *testing.T) {
	cmd := newRootForFlags(t)
	opts := launch.Options{}
	rename := true

	rest, done, err := parseRootFlags(cmd, []string{"--shared", "--strict", "--no-rename", "backend"}, &opts, &rename)
	if err != nil {
		t.Fatal(err)
	}
	if done {
		t.Error("done = true, want false")
	}
	if !opts.Shared || !opts.Strict {
		t.Errorf("Shared = %v, Strict = %v, want both true", opts.Shared, opts.Strict)
	}
	if rename {
		t.Error("rename = true, want false")
	}
	if len(rest) != 1 || rest[0] != "backend" {
		t.Errorf("rest = %v, want [backend]", rest)
	}
}

// A profile name ends the flag scan: the rest belongs to opencode, even when
// it looks like a flag of ours.
func TestParseRootFlagsStopsAtProfile(t *testing.T) {
	cmd := newRootForFlags(t)
	opts := launch.Options{}
	rename := true

	rest, done, err := parseRootFlags(cmd, []string{"backend", "--strict"}, &opts, &rename)
	if err != nil {
		t.Fatal(err)
	}
	if done {
		t.Error("done = true, want false")
	}
	if opts.Strict {
		t.Error("Strict = true: the flag after the profile belongs to opencode")
	}
	if len(rest) != 2 || rest[1] != "--strict" {
		t.Errorf("rest = %v, want [backend --strict]", rest)
	}
}

func TestParseRootFlagsRejectsUnknownFlag(t *testing.T) {
	cmd := newRootForFlags(t)
	opts := launch.Options{}
	rename := true

	_, _, err := parseRootFlags(cmd, []string{"--model", "x"}, &opts, &rename)
	if err == nil {
		t.Fatal("want an error for a flag the root does not accept")
	}
	if !strings.Contains(err.Error(), "unknown flag") || !strings.Contains(err.Error(), "--model") {
		t.Errorf("err = %v", err)
	}
}

// Help and version finish the invocation: what follows is not a profile.
func TestParseRootFlagsTerminal(t *testing.T) {
	cmd := newRootForFlags(t)
	for _, name := range []string{"-h", "--help", "help", "-v", "--version"} {
		opts := launch.Options{}
		rename := true
		rest, done, err := parseRootFlags(cmd, []string{name, "backend"}, &opts, &rename)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !done {
			t.Errorf("%s: done = false, want true", name)
		}
		if rest != nil {
			t.Errorf("%s: rest = %v, want none", name, rest)
		}
	}
}
