package cmdutil

import (
	"strings"
	"testing"
)

func TestWithEnvReplacesExistingKey(t *testing.T) {
	base := []string{"PATH=/bin", "OPENCODE_CONFIG_DIR=/antigo", "HOME=/home/x"}
	got := WithEnv(base, "OPENCODE_CONFIG_DIR", "/novo")

	if len(got) != len(base) {
		t.Fatalf("env = %v, quer %d entradas", got, len(base))
	}
	var found int
	for _, kv := range got {
		if strings.HasPrefix(kv, "OPENCODE_CONFIG_DIR=") {
			found++
			if kv != "OPENCODE_CONFIG_DIR=/novo" {
				t.Errorf("entrada = %q", kv)
			}
		}
	}
	if found != 1 {
		t.Errorf("OPENCODE_CONFIG_DIR aparece %d vezes, quer 1", found)
	}
	// As demais variáveis são preservadas na ordem.
	if got[0] != "PATH=/bin" || got[1] != "HOME=/home/x" {
		t.Errorf("env = %v", got)
	}
}

func TestWithEnvAppendsMissingKey(t *testing.T) {
	got := WithEnv([]string{"PATH=/bin"}, "OPENCODE_CONFIG_DIR", "/perfil")
	if len(got) != 2 || got[1] != "OPENCODE_CONFIG_DIR=/perfil" {
		t.Errorf("env = %v", got)
	}
}

func TestWithEnvDoesNotMatchPrefixOfOtherKey(t *testing.T) {
	base := []string{"OPENCODE_CONFIG_DIR_EXTRA=/x"}
	got := WithEnv(base, "OPENCODE_CONFIG_DIR", "/perfil")
	if len(got) != 2 {
		t.Errorf("env = %v, quer manter a chave de nome parecido", got)
	}
}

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
