package profile

// Opções por perfil: o modo estrito e o binário próprio. O mecanismo dos
// arquivos marcadores está em marker.go; aqui ficam o que cada um significa e
// o que ele custa.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// StrictMarker é o arquivo que liga o modo estrito de um perfil.
	StrictMarker = ".ocp-strict"

	// BinMarker guarda o caminho de um binário do opencode só desse perfil.
	BinMarker = ".ocp-bin"
)

// strictMark liga o modo estrito; binMark guarda o binário do perfil. Um é um
// estado, o outro um valor — daí um ter explicação e o outro não.
var (
	strictMark = marker{
		file:    StrictMarker,
		on:      "ligar o modo estrito",
		off:     "desligar o modo estrito",
		explain: func(*Store, string) string { return strictText() },
	}

	binMark = marker{
		file: BinMarker,
		on:   "fixar o binário do perfil",
		off:  "remover o binário do perfil",
	}
)

// strictText devolve o conteúdo do .ocp-strict. Ninguém o lê: existe para
// explicar o arquivo a quem o encontrar no perfil.
//
// A lista de variáveis é gerada a partir de StrictEnv, e não escrita à mão,
// para que a explicação não possa divergir do que o launch realmente define.
func strictText() string {
	var b strings.Builder
	b.WriteString("Perfil em modo estrito.\n\nO ocp abre este perfil com:\n")
	for _, v := range StrictEnv {
		fmt.Fprintf(&b, "  %-34s   %s\n", v.Key+"="+v.Value, v.Note)
	}
	b.WriteString(`
Com isso o perfil enxerga apenas a própria configuração, mesmo quando o
opencode é aberto de um diretório que alcança o home real. O custo é que as
skills instaladas em <perfil>/.agents (via "npx skills") também deixam de
carregar, e a configuração de projeto para de valer.

Este arquivo é o que liga o modo. Apague-o para voltar ao padrão.
`)
	return b.String()
}

// Strict informa se o perfil roda em modo estrito.
func (s *Store) Strict(name string) bool { return s.hasMarker(name, strictMark) }

// SetStrict liga ou desliga o modo estrito de um perfil.
func (s *Store) SetStrict(name string, on bool) error {
	return s.toggleMarker(name, strictMark, on)
}

// StrictVar é uma variável que o modo estrito acrescenta ao launch. Note diz o
// que ela desliga, e é o que o marcador do perfil mostra a quem o abrir.
type StrictVar struct {
	Key   string
	Value string
	Note  string
}

// StrictEnv são as variáveis que o modo estrito acrescenta ao launch.
//
// Medido no opencode 1.18.10, abrindo de um diretório dentro do home sem
// repositório git acima (o pior caso): 37 skills carregadas sem elas, 2 com
// elas — a built-in e a do próprio perfil.
var StrictEnv = []StrictVar{
	{"OPENCODE_DISABLE_EXTERNAL_SKILLS", "1", "ignora .claude/skills e .agents/skills"},
	{"OPENCODE_DISABLE_PROJECT_CONFIG", "1", "ignora o .opencode/ do projeto"},
}

// AgentsSkillsDir é onde o "npx skills -g" instala dentro de um perfil, porque
// o HOME sombra aponta ~/.agents para lá.
var AgentsSkillsDir = filepath.Join(".agents", "skills")

// ListAgentSkills devolve os nomes das skills instaladas em
// <perfil>/.agents/skills. Elas não aparecem em "ocp skills" — são gerenciadas
// pelo CLI que as instalou — mas o modo estrito as desliga junto com as de
// fora, e por isso precisam ser contáveis.
func ListAgentSkills(profileDir string) ([]string, error) {
	dir := filepath.Join(profileDir, AgentsSkillsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), SkillFile)); err != nil {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

// Bin devolve o binário do opencode configurado só para este perfil, ou ""
// quando o perfil não define nenhum.
func (s *Store) Bin(name string) string { return s.readMarker(name, binMark) }

// SetBin fixa (ou remove, com bin vazio) o binário do opencode de um perfil.
func (s *Store) SetBin(name, bin string) error {
	if bin = strings.TrimSpace(bin); bin == "" {
		return s.dropMarker(name, binMark)
	}
	return s.putMarker(name, binMark, bin+"\n")
}
