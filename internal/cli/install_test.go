package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubOpenCode writes an executable stand-in for the real opencode binary.
func stubOpenCode(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "opencode")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeRecord writes what a previous install leaves next to the wrapper.
func writeRecord(t *testing.T, binDir, realBin string) {
	t.Helper()
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, recordName), []byte(realBin+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// installDirs gives a harness with a fake home, the wrapper directory inside
// it, and a separate directory holding the real binary.
func installDirs(t *testing.T) (h *harness, binDir, realDir string) {
	t.Helper()
	h = newHarness(t)
	h.home = t.TempDir()
	return h, filepath.Join(h.home, ".local", "bin"), t.TempDir()
}

// TestInstallForceAfterWrapperOnPath is the reported regression: after the
// first install, putting ~/.local/bin first on PATH makes the lookup return the
// wrapper, and the second install must still succeed and change nothing.
func TestInstallForceAfterWrapperOnPath(t *testing.T) {
	h, binDir, realDir := installDirs(t)
	realBin := stubOpenCode(t, realDir)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+realDir)

	first := h.mustRun("install")
	if !strings.Contains(first, "real binary: "+realBin) {
		t.Fatalf("first install = %q", first)
	}
	wrapperPath := filepath.Join(binDir, "opencode")
	before, err := os.ReadFile(wrapperPath)
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile(filepath.Join(binDir, recordName))
	if err != nil || strings.TrimSpace(string(record)) != realBin {
		t.Fatalf("record = %q, %v", record, err)
	}

	second := h.mustRun("install", "--force")
	if second != first {
		t.Errorf("re-install output = %q, first install = %q", second, first)
	}
	after, err := os.ReadFile(wrapperPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("re-install rewrote the wrapper")
	}
}

func TestInstallWithoutOpenCode(t *testing.T) {
	h, _, _ := installDirs(t)
	t.Setenv("PATH", t.TempDir())

	_, err := h.run("install")
	if err == nil || !strings.Contains(err.Error(), "could not find opencode on PATH") {
		t.Fatalf("err = %v", err)
	}
}

// TestInstallRejectsUnusableRecord keeps the guard alive for the states the
// record cannot rescue: no record, a record that no longer resolves, and a
// record that is not something to execute.
func TestInstallRejectsUnusableRecord(t *testing.T) {
	cases := map[string]func(t *testing.T, binDir, wrapperPath string){
		"no record": func(*testing.T, string, string) {},
		"record points at a missing binary": func(t *testing.T, binDir, _ string) {
			writeRecord(t, binDir, filepath.Join(binDir, "gone"))
		},
		"record is not executable": func(t *testing.T, binDir, _ string) {
			path := filepath.Join(binDir, "real")
			if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			writeRecord(t, binDir, path)
		},
		"record points at the wrapper": func(t *testing.T, binDir, wrapperPath string) {
			writeRecord(t, binDir, wrapperPath)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			h, binDir, _ := installDirs(t)
			wrapperPath := stubOpenCode(t, binDir)
			setup(t, binDir, wrapperPath)
			t.Setenv("PATH", binDir)

			_, err := h.run("install", "--force")
			if err == nil || !strings.Contains(err.Error(), "install the real binary first") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// TestInstallFindsRealBinaryLaterOnPath covers a PATH whose first opencode is
// the wrapper and whose record is gone: the real binary further along PATH must
// still be found instead of rejected as a self-reference.
func TestInstallFindsRealBinaryLaterOnPath(t *testing.T) {
	h, binDir, realDir := installDirs(t)
	stubOpenCode(t, binDir) // the wrapper left by a previous install
	realBin := stubOpenCode(t, realDir)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+realDir)

	out := h.mustRun("install", "--force")
	if !strings.Contains(out, "real binary: "+realBin) {
		t.Fatalf("output = %q", out)
	}
}

// TestInstallFallsBackToRecord covers a PATH that no longer reaches the real
// binary at all: the record is still authoritative.
func TestInstallFallsBackToRecord(t *testing.T) {
	h, binDir, realDir := installDirs(t)
	realBin := stubOpenCode(t, realDir)
	writeRecord(t, binDir, realBin)
	t.Setenv("PATH", binDir)

	out := h.mustRun("install")
	if !strings.Contains(out, "real binary: "+realBin) {
		t.Fatalf("output = %q", out)
	}
}
