// Package xdg centraliza as variáveis do XDG Base Directory que o ocp lê, e a
// manipulação do ambiente que ele entrega ao opencode.
//
// Os dois assuntos moram juntos porque na prática são o mesmo: todo ponto do
// ocp que mexe em uma variável de ambiente está movendo uma raiz XDG — ou o
// próprio HOME — para dentro ou para fora de um perfil. Antes deste pacote,
// profile e sandbox descobriam a raiz padrão com o mesmo corpo de função, e
// sandbox e cmdutil tinham cada um a sua cópia da rotina que substitui uma
// chave em []string.
package xdg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// As raízes do XDG Base Directory que o ocp move ao isolar um perfil.
const (
	ConfigHome = "XDG_CONFIG_HOME"
	DataHome   = "XDG_DATA_HOME"
	CacheHome  = "XDG_CACHE_HOME"
	StateHome  = "XDG_STATE_HOME"

	// Home não é XDG, mas é a variável que move todas as outras de uma vez —
	// é nela que o HOME sombra se apoia.
	Home = "HOME"
)

// Base devolve a raiz apontada por key no ambiente do processo, ou
// <home>/<fallback...> quando a variável não está definida.
//
// Serve também a variáveis que não são do XDG (OCP_PROFILES_DIR), porque a
// forma é a mesma: uma variável que sobrescreve um caminho relativo ao home.
func Base(key string, fallback ...string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return ExpandHome(v)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("não foi possível determinar o diretório home: %w", err)
	}
	return filepath.Join(append([]string{home}, fallback...)...), nil
}

// ExpandHome troca um "~" inicial pelo home do usuário. Caminhos sem til
// voltam apenas limpos.
func ExpandHome(p string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		return filepath.Clean(p), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("não foi possível expandir %q: %w", p, err)
	}
	if p == "~" {
		return home, nil
	}
	return filepath.Join(home, p[2:]), nil
}

// Set devolve uma cópia de env com key=value definido, substituindo qualquer
// ocorrência anterior da mesma chave.
func Set(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+value)
}

// Lookup devolve o valor de key em env, ou "" quando a chave não está lá.
// Diferente de os.Getenv, ele consulta o ambiente que será entregue ao
// processo filho, e não o do processo atual.
func Lookup(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return strings.TrimPrefix(kv, prefix)
		}
	}
	return ""
}
