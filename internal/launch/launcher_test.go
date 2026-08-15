package launch

import (
	"strings"
	"testing"
)

// Environment manipulation moved out: see internal/xdg.

func TestLookBinRespectsOverride(t *testing.T) {
	t.Setenv(EnvBin, "/bin/echo")
	got, err := LookBin()
	if err != nil {
		t.Fatalf("LookBin: %v", err)
	}
	if got != "/bin/echo" {
		t.Errorf("LookBin = %q", got)
	}
}

func TestLookBinReportsMissingBinary(t *testing.T) {
	t.Setenv(EnvBin, "binary-that-does-not-exist-ocp")
	_, err := LookBin()
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "binary-that-does-not-exist-ocp") {
		t.Errorf("error = %q", err.Error())
	}
}
