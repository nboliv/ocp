// Package sandbox monta o HOME sombra que isola um perfil do OpenCode da
// configuração global da máquina.
//
// Por que isso é necessário: OPENCODE_CONFIG_DIR *acrescenta* um diretório de
// configuração, ele não substitui o global. Verificado com o opencode 1.18.5:
// mesmo com OPENCODE_CONFIG_DIR apontando para um diretório vazio, os agentes
// de ~/.config/opencode e de ~/.opencode continuam carregando, junto com os
// plugins declarados no opencode.json global.
//
// O único ponto que realmente move todas essas raízes de uma vez é o $HOME.
// O sandbox monta então um HOME sintético que espelha o home real por links
// simbólicos — para que git, ssh, gh e o resto continuem funcionando — mas
// troca os diretórios que o OpenCode lê:
//
//	<sombra>/.config/opencode -> <perfil>
//	<sombra>/.agents          -> <perfil>/.agents
//	<sombra>/.opencode           (ausente)
//	<sombra>/.claude             (ausente)
//
// Os diretórios de dados, cache e estado continuam apontando para os reais via
// XDG_DATA_HOME/XDG_CACHE_HOME/XDG_STATE_HOME, então autenticação, sessões e o
// banco do OpenCode são compartilhados entre os perfis. Quem quiser separar
// também isso pede um XDG_DATA_HOME próprio em Env — ver o isolamento de dados
// no pacote profile.
package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Isolated são as entradas do home real que o sandbox não espelha, porque é
// exatamente delas que vem o vazamento de configuração global.
//
// .agents é a convenção compartilhada entre agentes (é onde o "npx skills"
// instala com -g) e o OpenCode a lê como ~/.agents/**/SKILL.md, independente de
// ele ter sido marcado como alvo na instalação.
var Isolated = []string{".config", ".opencode", ".claude", ".agents"}

// AgentsDir é o nome da raiz de skills compartilhada entre agentes. Dentro do
// sandbox ela aponta para <perfil>/.agents, de modo que instalar uma skill com
// o HOME sombra escreve no perfil, e não no home real.
const AgentsDir = ".agents"

// Home é um HOME sintético montado para um perfil.
type Home struct {
	// Dir é o HOME sombra.
	Dir string
	// ConfigDir é <Dir>/.config.
	ConfigDir string
	// Profile é o perfil ao qual <Dir>/.config/opencode aponta.
	Profile string
	// AgentsDir é <Profile>/.agents, para onde <Dir>/.agents aponta.
	AgentsDir string
}

// Build (re)monta o HOME sombra em dir, espelhando realHome e apontando
// .config/opencode para profileDir. Chamar de novo é seguro e barato: links
// obsoletos são removidos e os que faltam são criados.
func Build(dir, realHome, profileDir string) (*Home, error) {
	realHome = filepath.Clean(realHome)
	dir = filepath.Clean(dir)
	// O sombra normalmente vive dentro de ~/.config/opencode-profiles, ou seja,
	// dentro do home real — isso é esperado e inofensivo. Só o caso degenerado
	// precisa ser barrado.
	if dir == realHome {
		return nil, fmt.Errorf("o HOME sombra não pode ser o próprio home (%s)", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("não foi possível criar o HOME sombra: %w", err)
	}

	isolated := make(map[string]bool, len(Isolated))
	for _, name := range Isolated {
		isolated[name] = true
	}

	// Nível 1: espelha $HOME, menos as entradas isoladas. .config e .agents
	// entram em keep porque são montados logo abaixo — sem isso a poda os
	// removeria a cada execução, só para recriá-los.
	keep := map[string]bool{".config": true, AgentsDir: true}
	if err := mirror(realHome, dir, isolated, keep); err != nil {
		return nil, err
	}

	// Nível 2: espelha ~/.config, menos opencode (que vira o perfil).
	configDir := filepath.Join(dir, ".config")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return nil, err
	}
	realConfig := filepath.Join(realHome, ".config")
	if err := mirror(realConfig, configDir, map[string]bool{"opencode": true}, nil); err != nil {
		return nil, err
	}

	// E finalmente o perfil no lugar da configuração global.
	link := filepath.Join(configDir, "opencode")
	if err := replaceSymlink(link, profileDir); err != nil {
		return nil, err
	}

	// ~/.agents do perfil. O diretório de verdade fica dentro do perfil — e não
	// no HOME sombra — para que clone/import o levem junto e para que apagar o
	// sombra continue não destruindo nada.
	agents := filepath.Join(profileDir, AgentsDir)
	if err := os.MkdirAll(agents, 0o755); err != nil {
		return nil, fmt.Errorf("não foi possível criar %s: %w", agents, err)
	}
	if err := replaceSymlink(filepath.Join(dir, AgentsDir), agents); err != nil {
		return nil, err
	}

	return &Home{Dir: dir, ConfigDir: configDir, Profile: profileDir, AgentsDir: agents}, nil
}

// mirror garante que dst contenha um symlink para cada entrada de src que não
// esteja em skip, e remove os symlinks que sobraram de execuções anteriores.
// As entradas em keep nunca são removidas mesmo não sendo symlinks.
func mirror(src, dst string, skip, keep map[string]bool) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("não foi possível ler %s: %w", src, err)
	}

	want := make(map[string]bool, len(entries))
	for _, e := range entries {
		name := e.Name()
		if skip[name] {
			continue
		}
		want[name] = true
		if err := replaceSymlink(filepath.Join(dst, name), filepath.Join(src, name)); err != nil {
			return err
		}
	}

	// Poda: só removemos symlinks que nós mesmos criaríamos, nunca arquivos
	// ou diretórios de verdade.
	existing, err := os.ReadDir(dst)
	if err != nil {
		return err
	}
	for _, e := range existing {
		name := e.Name()
		if want[name] || keep[name] {
			continue
		}
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		if err := os.Remove(filepath.Join(dst, name)); err != nil {
			return fmt.Errorf("não foi possível remover o link obsoleto %s: %w", name, err)
		}
	}
	return nil
}

// replaceSymlink cria (ou recria) link apontando para target.
func replaceSymlink(link, target string) error {
	if current, err := os.Readlink(link); err == nil && current == target {
		return nil
	}
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("não foi possível substituir %s: %w", link, err)
	}
	if err := os.Symlink(target, link); err != nil {
		return fmt.Errorf("não foi possível criar o link %s -> %s: %w", link, target, err)
	}
	return nil
}

// Env devolve base com as variáveis ajustadas para rodar dentro do sandbox.
// realHome é usado para manter dados, cache e estado nos diretórios reais.
//
// dataHome, quando não vazio, aponta o XDG_DATA_HOME para um diretório próprio
// do perfil: é o que separa credenciais, sessões e banco entre perfis. Vazio
// (o padrão) mantém tudo isso compartilhado com o home real.
func (h *Home) Env(base []string, realHome, dataHome string) []string {
	env := base
	env = withEnv(env, "HOME", h.Dir)
	env = withEnv(env, "XDG_CONFIG_HOME", h.ConfigDir)

	// Dados, cache e estado continuam compartilhados: é onde ficam auth.json,
	// as sessões e o banco. Se o usuário já define os XDG, respeitamos.
	for _, xdg := range []struct{ key, fallback string }{
		{"XDG_DATA_HOME", filepath.Join(realHome, ".local", "share")},
		{"XDG_CACHE_HOME", filepath.Join(realHome, ".cache")},
		{"XDG_STATE_HOME", filepath.Join(realHome, ".local", "state")},
	} {
		value := lookupEnv(base, xdg.key)
		if value == "" {
			value = xdg.fallback
		}
		env = withEnv(env, xdg.key, value)
	}

	// O isolamento de dados vem depois e vence até um XDG_DATA_HOME herdado —
	// pelo mesmo motivo do XDG_CONFIG_HOME: herdar o do ambiente devolveria o
	// perfil para os dados de onde ele deveria estar saindo.
	if dataHome != "" {
		env = withEnv(env, "XDG_DATA_HOME", dataHome)
	}
	return env
}

func lookupEnv(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return strings.TrimPrefix(kv, prefix)
		}
	}
	return ""
}

func withEnv(base []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(base)+1)
	for _, kv := range base {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+value)
}
