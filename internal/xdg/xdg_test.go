package xdg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetReplacesExistingKey(t *testing.T) {
	base := []string{"PATH=/bin", "OPENCODE_CONFIG_DIR=/antigo", "HOME=/home/x"}
	got := Set(base, "OPENCODE_CONFIG_DIR", "/novo")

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

func TestSetAppendsMissingKey(t *testing.T) {
	got := Set([]string{"PATH=/bin"}, "OPENCODE_CONFIG_DIR", "/perfil")
	if len(got) != 2 || got[1] != "OPENCODE_CONFIG_DIR=/perfil" {
		t.Errorf("env = %v", got)
	}
}

func TestSetDoesNotMatchPrefixOfOtherKey(t *testing.T) {
	base := []string{"OPENCODE_CONFIG_DIR_EXTRA=/x"}
	got := Set(base, "OPENCODE_CONFIG_DIR", "/perfil")
	if len(got) != 2 {
		t.Errorf("env = %v, quer manter a chave de nome parecido", got)
	}
}

func TestLookup(t *testing.T) {
	base := []string{"PATH=/bin", "XDG_DATA_HOME=/dados"}
	if got := Lookup(base, DataHome); got != "/dados" {
		t.Errorf("Lookup(%s) = %q", DataHome, got)
	}
	// Chave ausente e chave de nome parecido não devem casar.
	if got := Lookup(base, CacheHome); got != "" {
		t.Errorf("Lookup(%s) = %q, quer vazio", CacheHome, got)
	}
	if got := Lookup([]string{"XDG_DATA_HOME_X=/y"}, DataHome); got != "" {
		t.Errorf("Lookup casou com chave de nome parecido: %q", got)
	}
}

func TestBaseUsesVariableWhenSet(t *testing.T) {
	t.Setenv(DataHome, "/dados/explicito")
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/dados/explicito" {
		t.Errorf("Base = %q", got)
	}
}

func TestBaseFallsBackToHome(t *testing.T) {
	t.Setenv(DataHome, "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("sem home no ambiente de teste")
	}
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".local", "share"); got != want {
		t.Errorf("Base = %q, quer %q", got, want)
	}
}

func TestBaseExpandsTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("sem home no ambiente de teste")
	}
	t.Setenv(DataHome, "~/dados")
	got, err := Base(DataHome, ".local", "share")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "dados"); got != want {
		t.Errorf("Base = %q, quer %q", got, want)
	}
}

func TestExpandHomeLeavesAbsolutePathAlone(t *testing.T) {
	// Um til no meio do caminho não é expansão: só o prefixo conta.
	for _, p := range []string{"/tmp/perfis", "relativo/x", "/tmp/~/x"} {
		got, err := ExpandHome(p)
		if err != nil {
			t.Fatal(err)
		}
		if got != filepath.Clean(p) {
			t.Errorf("ExpandHome(%q) = %q", p, got)
		}
	}
}
