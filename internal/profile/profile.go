// Package profile implementa a resolução, listagem, criação e clonagem dos
// perfis de configuração do OpenCode gerenciados pelo ocp.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// EnvProfilesDir é a variável que sobrescreve o diretório raiz dos perfis.
	EnvProfilesDir = "OCP_PROFILES_DIR"
	// EnvConfigDir é a variável lida pelo próprio OpenCode para descobrir
	// onde estão agent/, skills/, plugin/ e opencode.json.
	EnvConfigDir = "OPENCODE_CONFIG_DIR"
	// EnvProfile carrega o nome do perfil em execução. O OpenCode não a lê: ela
	// existe para plugins, statusline e prompt de shell saberem onde estão.
	EnvProfile = "OPENCODE_PROFILE"

	// AgentDir, SkillsDir, CommandDir e PluginDir são os subdiretórios criados
	// pelo "ocp new". O OpenCode também lê as variantes singular/plural de cada
	// um — ver Kind.Dirs.
	AgentDir   = "agent"
	SkillsDir  = "skills"
	CommandDir = "command"
	PluginDir  = "plugin"

	// ConfigFile é o arquivo de configuração principal de um perfil.
	ConfigFile = "opencode.json"
	// SkillFile é o manifesto de cada skill.
	SkillFile = "SKILL.md"

	currentFile = ".current"
	// homesDir guarda os HOMEs sombra usados para isolar cada perfil.
	homesDir = ".homes"
)

// NotFoundError é retornado quando um perfil não existe. Ele carrega a lista
// de perfis disponíveis para servir de sugestão ao usuário.
type NotFoundError struct {
	Name      string
	Root      string
	Available []string
}

func (e *NotFoundError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "perfil %q não encontrado em %s", e.Name, e.Root)
	if len(e.Available) == 0 {
		b.WriteString("\nnenhum perfil disponível — crie um com: ocp new <perfil>")
		return b.String()
	}
	b.WriteString("\nperfis disponíveis:")
	for _, n := range e.Available {
		b.WriteString("\n  " + n)
	}
	return b.String()
}

// ExistsError é retornado ao tentar criar/clonar sobre um perfil existente.
type ExistsError struct {
	Name string
	Dir  string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("perfil %q já existe em %s", e.Name, e.Dir)
}

// Store representa o diretório raiz que contém todos os perfis.
type Store struct {
	Root string
}

// DefaultRoot devolve o diretório raiz dos perfis, respeitando
// $OCP_PROFILES_DIR e caindo em ~/.config/opencode-profiles.
func DefaultRoot() (string, error) {
	if v := strings.TrimSpace(os.Getenv(EnvProfilesDir)); v != "" {
		return expandHome(v)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("não foi possível determinar o diretório home: %w", err)
	}
	return filepath.Join(home, ".config", "opencode-profiles"), nil
}

// Open cria um Store apontando para o diretório raiz padrão.
func Open() (*Store, error) {
	root, err := DefaultRoot()
	if err != nil {
		return nil, err
	}
	return &Store{Root: root}, nil
}

// NewStore cria um Store para um diretório raiz específico (útil em testes).
func NewStore(root string) *Store { return &Store{Root: root} }

func expandHome(p string) (string, error) {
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

// ValidateName garante que o nome do perfil pode virar um diretório simples
// dentro da raiz, sem escapar dela.
func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("nome de perfil vazio")
	}
	if name != strings.TrimSpace(name) {
		return fmt.Errorf("nome de perfil %q não pode ter espaços nas bordas", name)
	}
	if strings.HasPrefix(name, ".") {
		return fmt.Errorf("nome de perfil %q não pode começar com ponto", name)
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, os.PathSeparator) {
		return fmt.Errorf("nome de perfil %q não pode conter separador de caminho", name)
	}
	if name != filepath.Base(name) {
		return fmt.Errorf("nome de perfil %q inválido", name)
	}
	return nil
}

// Path devolve o caminho absoluto (não necessariamente existente) do perfil.
func (s *Store) Path(name string) string {
	return filepath.Join(s.Root, name)
}

// HomePath devolve o caminho do HOME sombra usado para isolar o perfil.
func (s *Store) HomePath(name string) string {
	return filepath.Join(s.Root, homesDir, name)
}

// List devolve os nomes dos perfis existentes, em ordem alfabética.
// Raiz inexistente não é erro: devolve lista vazia.
func (s *Store) List() ([]string, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("não foi possível ler %s: %w", s.Root, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !e.IsDir() {
			// Segue symlinks para diretórios.
			info, err := os.Stat(filepath.Join(s.Root, name))
			if err != nil || !info.IsDir() {
				continue
			}
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// Exists informa se o perfil existe como diretório.
func (s *Store) Exists(name string) bool {
	if ValidateName(name) != nil {
		return false
	}
	info, err := os.Stat(s.Path(name))
	return err == nil && info.IsDir()
}

// Resolve devolve o caminho absoluto do perfil, ou um *NotFoundError
// contendo os perfis disponíveis como sugestão.
func (s *Store) Resolve(name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	if s.Exists(name) {
		return s.Path(name), nil
	}
	available, _ := s.List()
	return "", &NotFoundError{Name: name, Root: s.Root, Available: available}
}

const configTemplate = `{
  "$schema": "https://opencode.ai/config.json",
  "default_agent": %s
}
`

const agentTemplate = `---
name: %s
description: Agente principal do perfil %s
mode: primary
---

# %s

Descreva aqui o comportamento do agente deste perfil: contexto do projeto,
convenções, ferramentas preferidas e o que ele deve ou não fazer.
`

// Create cria a estrutura de um novo perfil e devolve seu caminho.
func (s *Store) Create(name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	dir := s.Path(name)
	if _, err := os.Stat(dir); err == nil {
		return "", &ExistsError{Name: name, Dir: dir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := ensureKindDirs(dir); err != nil {
		return "", err
	}

	quoted, err := json.Marshal(name)
	if err != nil {
		return "", err
	}
	config := fmt.Sprintf(configTemplate, quoted)
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(config), 0o644); err != nil {
		return "", err
	}

	agent := fmt.Sprintf(agentTemplate, name, name, name)
	agentPath := filepath.Join(dir, AgentDir, name+".md")
	if err := os.WriteFile(agentPath, []byte(agent), 0o644); err != nil {
		return "", err
	}
	return dir, nil
}

// Clone copia o perfil src inteiro para dst, renomeando o agente principal
// (agent/<src>.md -> agent/<dst>.md), atualizando o campo "name:" do seu
// frontmatter e o "default_agent" do opencode.json.
func (s *Store) Clone(src, dst string) (string, error) {
	if err := ValidateName(dst); err != nil {
		return "", err
	}
	srcDir, err := s.Resolve(src)
	if err != nil {
		return "", err
	}
	dstDir := s.Path(dst)
	if _, err := os.Stat(dstDir); err == nil {
		return "", &ExistsError{Name: dst, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}

	if err := copyDir(srcDir, dstDir); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	if err := renameAgent(dstDir, src, dst); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	if err := setDefaultAgent(dstDir, dst); err != nil {
		os.RemoveAll(dstDir)
		return "", err
	}
	return dstDir, nil
}

// renameAgent renomeia agent/<src>.md para agent/<dst>.md e ajusta o
// frontmatter. Perfis sem esse arquivo são ignorados silenciosamente.
func renameAgent(profileDir, src, dst string) error {
	oldPath := filepath.Join(profileDir, AgentDir, src+".md")
	newPath := filepath.Join(profileDir, AgentDir, dst+".md")

	if _, err := os.Stat(oldPath); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if oldPath != newPath {
		if err := os.Rename(oldPath, newPath); err != nil {
			return fmt.Errorf("não foi possível renomear o agente: %w", err)
		}
	}

	data, err := os.ReadFile(newPath)
	if err != nil {
		return err
	}
	updated, changed := SetFrontmatterField(data, "name", dst)
	if !changed {
		return nil
	}
	info, err := os.Stat(newPath)
	if err != nil {
		return err
	}
	return os.WriteFile(newPath, updated, info.Mode().Perm())
}

// LoadConfig lê o opencode.json de um perfil. Um perfil sem esse arquivo
// devolve (nil, nil) — é um estado válido, o OpenCode tem seus padrões. JSON
// inválido vira erro explícito, porque aí o perfil não abre.
func LoadConfig(profileDir string) (map[string]any, error) {
	configPath := filepath.Join(profileDir, ConfigFile)
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("%s não é um JSON válido: %w", configPath, err)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	return cfg, nil
}

// setDefaultAgent atualiza "default_agent" no opencode.json do perfil. Arquivo
// inexistente é ignorado; JSON inválido vira erro explícito.
func setDefaultAgent(profileDir, agent string) error {
	cfg, err := LoadConfig(profileDir)
	if err != nil || cfg == nil {
		return err
	}
	configPath := filepath.Join(profileDir, ConfigFile)
	cfg["default_agent"] = agent

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')

	info, err := os.Stat(configPath)
	if err != nil {
		return err
	}
	return os.WriteFile(configPath, out, info.Mode().Perm())
}

// Delete remove o perfil inteiro do disco e limpa o registro de perfil atual
// caso ele apontasse para o perfil removido.
func (s *Store) Delete(name string) (string, error) {
	dir, err := s.Resolve(name)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("não foi possível remover %s: %w", dir, err)
	}
	// O HOME sombra só contém symlinks; removê-lo não toca no home real.
	if err := os.RemoveAll(s.HomePath(name)); err != nil {
		return "", fmt.Errorf("não foi possível remover o HOME sombra: %w", err)
	}
	// Já os dados isolados são dados de verdade — credenciais, sessões e banco
	// que só existem aqui. Quem chama tem que ter avisado antes.
	if err := os.RemoveAll(s.DataPath(name)); err != nil {
		return "", fmt.Errorf("não foi possível remover os dados do perfil: %w", err)
	}
	if current, _ := s.Current(); current == name {
		os.Remove(filepath.Join(s.Root, currentFile))
	}
	return dir, nil
}

// Orphans devolve os diretórios internos — HOME sombra e dados — que sobraram
// de perfis que não existem mais. Eles aparecem quando alguém apaga um perfil
// fora do ocp, com um "rm -rf" no diretório. Os de dados são os que importam:
// guardam credenciais e não são regeneráveis.
func (s *Store) Orphans() ([]string, error) {
	var out []string
	for _, sub := range []string{homesDir, dataDir} {
		dir := filepath.Join(s.Root, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() && !s.Exists(e.Name()) {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// importSkip são artefatos que o OpenCode regenera sozinho e que não fazem
// sentido copiar para um perfil (node_modules chega a alguns MB).
var importSkip = map[string]bool{
	"node_modules": true,
	".git":         true,
}

// DefaultConfigDir devolve o diretório de configuração global do OpenCode,
// respeitando XDG_CONFIG_HOME.
func DefaultConfigDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); v != "" {
		base, err := expandHome(v)
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "opencode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("não foi possível determinar o diretório home: %w", err)
	}
	return filepath.Join(home, ".config", "opencode"), nil
}

// Import copia srcDir (por padrão a configuração global do OpenCode) para um
// novo perfil, pulando artefatos regeneráveis como node_modules. Devolve o
// caminho do perfil criado e o que foi ignorado.
func (s *Store) Import(name, srcDir string) (string, []string, error) {
	if err := ValidateName(name); err != nil {
		return "", nil, err
	}
	info, err := os.Stat(srcDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil, fmt.Errorf("configuração de origem não encontrada em %s", srcDir)
		}
		return "", nil, err
	}
	if !info.IsDir() {
		return "", nil, fmt.Errorf("%s não é um diretório", srcDir)
	}

	dstDir := s.Path(name)
	if _, err := os.Stat(dstDir); err == nil {
		return "", nil, &ExistsError{Name: name, Dir: dstDir}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	if sameOrInside(srcDir, dstDir) {
		return "", nil, fmt.Errorf("origem %s e destino %s se sobrepõem", srcDir, dstDir)
	}

	var skipped []string
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return "", nil, err
	}
	for _, e := range entries {
		if importSkip[e.Name()] {
			skipped = append(skipped, e.Name())
			continue
		}
		src := filepath.Join(srcDir, e.Name())
		dst := filepath.Join(dstDir, e.Name())
		if e.IsDir() {
			err = copyDir(src, dst)
		} else {
			var info fs.FileInfo
			if info, err = e.Info(); err == nil {
				err = copyFile(src, dst, info.Mode().Perm())
			}
		}
		if err != nil {
			os.RemoveAll(dstDir)
			return "", nil, err
		}
	}

	// Um perfil importado precisa dos diretórios padrão para que "ocp skills",
	// "ocp plugins" etc. tenham onde escrever depois.
	if err := ensureKindDirs(dstDir); err != nil {
		os.RemoveAll(dstDir)
		return "", nil, err
	}
	return dstDir, skipped, nil
}

// ensureKindDirs cria o diretório padrão de cada tipo, mas só quando nenhuma
// das variantes que o OpenCode lê já existe.
//
// O detalhe importa no import: a configuração global costuma usar a forma
// plural (agents/, commands/, plugins/), e criar a singular ao lado deixaria
// dois diretórios por tipo — um deles sempre vazio — no perfil recém-criado.
func ensureKindDirs(dir string) error {
	for _, k := range AllKinds {
		if hasKindDir(dir, k) {
			continue
		}
		sub := filepath.Join(dir, k.PrimaryDir())
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return fmt.Errorf("não foi possível criar %s: %w", sub, err)
		}
	}
	return nil
}

// hasKindDir informa se alguma das variantes lidas pelo OpenCode já existe.
func hasKindDir(dir string, k Kind) bool {
	for _, name := range k.Dirs() {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// sameOrInside informa se a e b são o mesmo caminho ou se um contém o outro.
func sameOrInside(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if a == b {
		return true
	}
	return strings.HasPrefix(b, a+string(filepath.Separator)) ||
		strings.HasPrefix(a, b+string(filepath.Separator))
}

// Current devolve o último perfil usado, ou "" se não houver registro.
func (s *Store) Current() (string, error) {
	data, err := os.ReadFile(filepath.Join(s.Root, currentFile))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// SetCurrent registra o perfil usado por último.
func (s *Store) SetCurrent(name string) error {
	if err := os.MkdirAll(s.Root, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Root, currentFile), []byte(name+"\n"), 0o644)
}

// copyDir copia recursivamente src para dst, preservando permissões e
// recriando symlinks como symlinks.
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		switch {
		case d.IsDir():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm())
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return copyFile(path, target, info.Mode().Perm())
		default:
			// Sockets, pipes e afins não fazem sentido em um perfil.
			return nil
		}
	})
}

// copyFile copia src para dst criando o destino com mode. A permissão é
// explícita porque nem todo chamador vem de um WalkDir: SeedCredentials precisa
// preservar o 0600 do auth.json.
func copyFile(src, dst string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
