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

	// AgentDir, SkillsDir e PluginDir são os subdiretórios de um perfil.
	AgentDir  = "agent"
	SkillsDir = "skills"
	PluginDir = "plugin"

	// ConfigFile é o arquivo de configuração principal de um perfil.
	ConfigFile = "opencode.json"
	// SkillFile é o manifesto de cada skill.
	SkillFile = "SKILL.md"

	currentFile = ".current"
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

	for _, sub := range []string{AgentDir, SkillsDir, PluginDir} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return "", fmt.Errorf("não foi possível criar %s: %w", filepath.Join(dir, sub), err)
		}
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
	if err := setDefaultAgent(filepath.Join(dstDir, ConfigFile), dst); err != nil {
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

// setDefaultAgent atualiza "default_agent" no opencode.json. Arquivo
// inexistente é ignorado; JSON inválido vira erro explícito.
func setDefaultAgent(configPath, agent string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("%s não é um JSON válido: %w", configPath, err)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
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
			return copyFile(path, target, d)
		default:
			// Sockets, pipes e afins não fazem sentido em um perfil.
			return nil
		}
	})
}

func copyFile(src, dst string, d fs.DirEntry) error {
	info, err := d.Info()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
