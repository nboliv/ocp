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

// kindSpec reúne tudo que distingue um tipo dos outros. Acrescentar um tipo é
// acrescentar uma linha em kindSpecs — e, se o formato for inédito, um scanner.
//
// O que não está aqui é o texto em português. Rótulos e concordância são da
// CLI (ver cmd/ocp/text.go), porque são a única parte que muda com o idioma.
// Os nomes aceitos na linha de comando ficam, porque são identificadores e não
// prosa: quem digita "ocp agentes" espera o mesmo resultado em qualquer lugar.
type kindSpec struct {
	kind Kind
	// dirs são os diretórios que o OpenCode lê para o tipo. Ele aceita a forma
	// singular e a plural — verificado com "opencode agent list", que carrega
	// tanto agent/ quanto agents/.
	dirs []string
	// primary é o diretório criado por "ocp new".
	primary string
	// cli é o subcomando ("ocp agents"); aliases são as outras formas aceitas
	// em ParseKind e no --only.
	cli     string
	aliases []string
	// scan interpreta uma entrada de diretório como item do tipo.
	scan scanner
}

var kindSpecs = []kindSpec{
	{
		kind: KindAgent, dirs: []string{"agent", "agents"}, primary: AgentDir,
		cli: "agents", aliases: []string{"agente", "agentes"}, scan: scanMarkdown,
	},
	{
		kind: KindSkill, dirs: []string{"skill", "skills"}, primary: SkillsDir,
		cli: "skills", scan: scanSkill,
	},
	{
		kind: KindCommand, dirs: []string{"command", "commands"}, primary: CommandDir,
		cli: "commands", aliases: []string{"comando", "comandos"}, scan: scanMarkdown,
	},
	{
		kind: KindPlugin, dirs: []string{"plugin", "plugins"}, primary: PluginDir,
		cli: "plugins", scan: scanPlugin,
	},
}

// AllKinds lista todos os tipos, na ordem em que fazem sentido para o usuário.
var AllKinds = func() []Kind {
	out := make([]Kind, 0, len(kindSpecs))
	for _, s := range kindSpecs {
		out = append(out, s.kind)
	}
	return out
}()

var specs = func() map[Kind]kindSpec {
	m := make(map[Kind]kindSpec, len(kindSpecs))
	for _, s := range kindSpecs {
		m[s.kind] = s
	}
	return m
}()

// ParseKind converte o nome usado na CLI para um Kind. Aceita o subcomando, as
// duas formas de diretório e os apelidos declarados no spec.
func ParseKind(s string) (Kind, error) {
	want := strings.ToLower(strings.TrimSpace(s))
	for _, spec := range kindSpecs {
		if want == spec.cli || want == string(spec.kind) {
			return spec.kind, nil
		}
		for _, name := range append(spec.dirs, spec.aliases...) {
			if want == name {
				return spec.kind, nil
			}
		}
	}
	names := make([]string, 0, len(kindSpecs))
	for _, spec := range kindSpecs {
		names = append(names, spec.cli)
	}
	return "", fmt.Errorf("tipo desconhecido %q (use %s)", s, joinOr(names))
}

// joinOr enumera as opções de um erro: "a, b, c ou d".
func joinOr(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " ou " + names[len(names)-1]
}

// Dirs devolve os diretórios que o OpenCode lê para esse tipo.
func (k Kind) Dirs() []string { return specs[k].dirs }

// PrimaryDir é o diretório criado por "ocp new" para esse tipo.
func (k Kind) PrimaryDir() string {
	if spec, ok := specs[k]; ok {
		return spec.primary
	}
	return string(k)
}

// CLIName é o subcomando que lista o tipo ("agents", "skills", ...).
func (k Kind) CLIName() string {
	if spec, ok := specs[k]; ok {
		return spec.cli
	}
	return string(k)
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

// EntriesNotFoundError diz quais nomes não existem no perfil, e o que existe
// no lugar deles.
//
// Ele carrega os dados em vez de uma frase pronta: quem formata é a CLI, que
// sabe o idioma, a concordância e se a saída é texto ou JSON.
type EntriesNotFoundError struct {
	Kind      Kind
	Missing   []string
	Available []string
}

// Error descreve a falha sem depender de concordância de gênero — a versão
// bem escrita é montada pela CLI. Este texto existe para o erro continuar
// legível se aparecer em um log ou em um teste.
func (e *EntriesNotFoundError) Error() string {
	missing := strings.Join(e.Missing, ", ")
	if len(e.Available) == 0 {
		return fmt.Sprintf("%s: não encontrado: %s (o perfil não tem nenhum item deste tipo)",
			e.Kind, missing)
	}
	return fmt.Sprintf("%s: não encontrado: %s (disponíveis: %s)",
		e.Kind, missing, strings.Join(e.Available, ", "))
}

// scanner interpreta uma entrada de diretório como item de um tipo. É a única
// diferença real entre os tipos — o resto é nome de diretório.
type scanner func(c scanCtx) (Entry, bool)

// scanCtx é a entrada já resolvida: o symlink seguido, o caminho montado.
type scanCtx struct {
	kind  Kind
	name  string
	path  string
	isDir bool
}

// scanMarkdown lê um arquivo .md com frontmatter — agentes e comandos.
func scanMarkdown(c scanCtx) (Entry, bool) {
	if c.isDir || !strings.EqualFold(filepath.Ext(c.name), ".md") {
		return Entry{}, false
	}
	entry := Entry{
		Kind: c.kind,
		Name: strings.TrimSuffix(c.name, filepath.Ext(c.name)),
		Path: c.path,
	}
	if data, err := os.ReadFile(c.path); err == nil {
		fm := ParseFrontmatter(data)
		if v := fm.String("name"); v != "" {
			entry.Name = v
		}
		entry.Description = fm.String("description")
	}
	return entry, true
}

// scanSkill lê um diretório com SKILL.md dentro. A skill sem manifesto entra
// na lista assim mesmo: ela existe no disco, e é isso que o usuário precisa
// saber para arrumá-la ou removê-la.
func scanSkill(c scanCtx) (Entry, bool) {
	if !c.isDir {
		return Entry{}, false
	}
	entry := Entry{Kind: c.kind, Name: c.name, Path: c.path, IsDir: true}
	if data, err := os.ReadFile(filepath.Join(c.path, SkillFile)); err == nil {
		entry.HasManifest = true
		fm := ParseFrontmatter(data)
		if v := fm.String("name"); v != "" {
			entry.Name = v
		}
		entry.Description = fm.String("description")
	}
	return entry, true
}

// pluginExts são as extensões reconhecidas pelo OpenCode em plugin/.
var pluginExts = map[string]bool{".js": true, ".ts": true}

// scanPlugin lê um arquivo .js/.ts. Plugins não têm frontmatter.
func scanPlugin(c scanCtx) (Entry, bool) {
	if c.isDir || !pluginExts[strings.ToLower(filepath.Ext(c.name))] {
		return Entry{}, false
	}
	return Entry{
		Kind: c.kind,
		Name: strings.TrimSuffix(c.name, filepath.Ext(c.name)),
		Path: c.path,
	}, true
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

// scanEntry resolve o que é comum a todos os tipos — entradas ocultas,
// symlinks para diretório — e entrega o resto ao scanner do tipo.
func scanEntry(dir string, e fs.DirEntry, k Kind) (Entry, bool) {
	spec, ok := specs[k]
	if !ok {
		return Entry{}, false
	}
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
	return spec.scan(scanCtx{kind: k, name: name, path: path, isDir: isDir})
}

// Remove apaga os itens cujo nome (ou nome de arquivo) bate com names.
// Devolve os caminhos removidos. Nomes sem correspondência viram
// *EntriesNotFoundError, e nada é removido nesse caso.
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
		available := make([]string, 0, len(entries))
		for _, e := range entries {
			available = append(available, e.Name)
		}
		return nil, &EntriesNotFoundError{Kind: k, Missing: missing, Available: available}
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
