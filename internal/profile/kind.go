package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Kind é um tipo de configuração que o OpenCode carrega de um perfil.
type Kind string

const (
	KindAgent   Kind = "agent"
	KindSkill   Kind = "skill"
	KindCommand Kind = "command"
	KindPlugin  Kind = "plugin"
)

// AllKinds lista todos os tipos, na ordem em que fazem sentido para o usuário.
var AllKinds = []Kind{KindAgent, KindSkill, KindCommand, KindPlugin}

// pluginExts são as extensões reconhecidas pelo OpenCode em plugin/.
var pluginExts = map[string]bool{".js": true, ".ts": true}

// ParseKind converte o nome usado na CLI para um Kind.
func ParseKind(s string) (Kind, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "agent", "agents", "agente", "agentes":
		return KindAgent, nil
	case "skill", "skills":
		return KindSkill, nil
	case "command", "commands", "comando", "comandos":
		return KindCommand, nil
	case "plugin", "plugins":
		return KindPlugin, nil
	}
	return "", fmt.Errorf("tipo desconhecido %q (use agents, skills, commands ou plugins)", s)
}

// Dirs devolve os diretórios que o OpenCode lê para esse tipo. Ele aceita a
// forma singular e a plural — verificado com "opencode agent list", que carrega
// tanto agent/ quanto agents/.
func (k Kind) Dirs() []string {
	switch k {
	case KindAgent:
		return []string{"agent", "agents"}
	case KindSkill:
		return []string{"skill", "skills"}
	case KindCommand:
		return []string{"command", "commands"}
	case KindPlugin:
		return []string{"plugin", "plugins"}
	}
	return nil
}

// PrimaryDir é o diretório criado por "ocp new" para esse tipo.
func (k Kind) PrimaryDir() string {
	switch k {
	case KindAgent:
		return AgentDir
	case KindSkill:
		return SkillsDir
	case KindCommand:
		return CommandDir
	case KindPlugin:
		return PluginDir
	}
	return string(k)
}

// Label devolve o nome do tipo em português, no singular e no plural.
func (k Kind) Label() (singular, plural string) {
	switch k {
	case KindAgent:
		return "agente", "agentes"
	case KindSkill:
		return "skill", "skills"
	case KindCommand:
		return "comando", "comandos"
	case KindPlugin:
		return "plugin", "plugins"
	}
	return string(k), string(k)
}

// Suffix é a vogal de concordância do tipo: "a" para skill, "o" para o resto.
// Existe só para as mensagens saírem em português correto.
func (k Kind) Suffix() string {
	if k == KindSkill {
		return "a"
	}
	return "o"
}

// Entry é um item de configuração de um perfil: um agente, uma skill, um
// comando ou um plugin.
type Entry struct {
	Kind Kind
	// Name é o "name:" do frontmatter quando existe, senão o nome do
	// arquivo/diretório.
	Name string
	// Description é o "description:" do frontmatter (pode ser vazio).
	Description string
	// Path é o caminho a remover: o arquivo, ou o diretório no caso de skills.
	Path string
	// IsDir indica se Path é um diretório.
	IsDir bool
	// HasManifest só se aplica a skills: indica se o SKILL.md existe.
	HasManifest bool
}

// List devolve os itens de um tipo dentro de um perfil, em ordem alfabética.
// Diretórios inexistentes não são erro: devolvem lista vazia.
func List(profileDir string, k Kind) ([]Entry, error) {
	var out []Entry
	for _, sub := range k.Dirs() {
		dir := filepath.Join(profileDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
		}
		for _, e := range entries {
			if entry, ok := scanEntry(dir, e, k); ok {
				out = append(out, entry)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// scanEntry interpreta uma entrada de diretório conforme o tipo.
func scanEntry(dir string, e fs.DirEntry, k Kind) (Entry, bool) {
	name := e.Name()
	if strings.HasPrefix(name, ".") {
		return Entry{}, false
	}
	path := filepath.Join(dir, name)

	isDir := e.IsDir()
	if !isDir && e.Type()&fs.ModeSymlink != 0 {
		if info, err := os.Stat(path); err == nil {
			isDir = info.IsDir()
		}
	}

	switch k {
	case KindSkill:
		if !isDir {
			return Entry{}, false
		}
		entry := Entry{Kind: k, Name: name, Path: path, IsDir: true}
		if data, err := os.ReadFile(filepath.Join(path, SkillFile)); err == nil {
			entry.HasManifest = true
			fm := ParseFrontmatter(data)
			if v := fm.String("name"); v != "" {
				entry.Name = v
			}
			entry.Description = fm.String("description")
		}
		return entry, true

	case KindAgent, KindCommand:
		if isDir || !strings.EqualFold(filepath.Ext(name), ".md") {
			return Entry{}, false
		}
		entry := Entry{
			Kind: k,
			Name: strings.TrimSuffix(name, filepath.Ext(name)),
			Path: path,
		}
		if data, err := os.ReadFile(path); err == nil {
			fm := ParseFrontmatter(data)
			if v := fm.String("name"); v != "" {
				entry.Name = v
			}
			entry.Description = fm.String("description")
		}
		return entry, true

	case KindPlugin:
		if isDir || !pluginExts[strings.ToLower(filepath.Ext(name))] {
			return Entry{}, false
		}
		return Entry{
			Kind: k,
			Name: strings.TrimSuffix(name, filepath.Ext(name)),
			Path: path,
		}, true
	}
	return Entry{}, false
}

// Remove apaga os itens cujo nome (ou nome de arquivo) bate com names.
// Devolve os caminhos removidos. Nomes sem correspondência viram erro, e nada
// é removido nesse caso.
func Remove(profileDir string, k Kind, names []string) ([]string, error) {
	entries, err := List(profileDir, k)
	if err != nil {
		return nil, err
	}

	var targets []Entry
	var missing []string
	for _, name := range names {
		matches := matchEntries(entries, name)
		if len(matches) == 0 {
			missing = append(missing, name)
			continue
		}
		targets = append(targets, matches...)
	}

	if len(missing) > 0 {
		singular, plural := k.Label()
		available := make([]string, 0, len(entries))
		for _, e := range entries {
			available = append(available, e.Name)
		}
		msg := fmt.Sprintf("%s não encontrad%s: %s", singular, k.Suffix(), strings.Join(missing, ", "))
		if len(available) == 0 {
			return nil, fmt.Errorf("%s\nnenhum%s %s neste perfil", msg,
				strings.TrimSuffix(k.Suffix(), "o"), singular)
		}
		return nil, fmt.Errorf("%s\n%s disponíveis:\n  %s", msg, plural, strings.Join(available, "\n  "))
	}

	removed := make([]string, 0, len(targets))
	for _, e := range targets {
		if err := os.RemoveAll(e.Path); err != nil {
			return removed, fmt.Errorf("não foi possível remover %s: %w", e.Path, err)
		}
		removed = append(removed, e.Path)
	}
	return removed, nil
}

// matchEntries casa por nome lógico (frontmatter) ou pelo nome do arquivo sem
// extensão, para que "ocp agents rm perfil revisor" funcione dos dois jeitos.
func matchEntries(entries []Entry, name string) []Entry {
	var out []Entry
	for _, e := range entries {
		base := filepath.Base(e.Path)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if e.Name == name || base == name || stem == name {
			out = append(out, e)
		}
	}
	return out
}

// Clear esvazia os diretórios dos tipos indicados, mantendo o perfil e o
// opencode.json. Devolve os caminhos removidos.
func Clear(profileDir string, kinds ...Kind) ([]string, error) {
	if len(kinds) == 0 {
		kinds = AllKinds
	}
	var removed []string
	for _, k := range kinds {
		entries, err := List(profileDir, k)
		if err != nil {
			return removed, err
		}
		for _, e := range entries {
			if err := os.RemoveAll(e.Path); err != nil {
				return removed, fmt.Errorf("não foi possível remover %s: %w", e.Path, err)
			}
			removed = append(removed, e.Path)
		}
	}
	return removed, nil
}
