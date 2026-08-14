package cmdutil

import (
	"strings"
	"testing"
)

// A manipulação do ambiente mudou de casa: ver internal/xdg.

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
	t.Setenv(EnvBin, "binario-que-nao-existe-ocp")
	_, err := LookBin()
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "binario-que-nao-existe-ocp") {
		t.Errorf("erro = %q", err.Error())
	}
}
