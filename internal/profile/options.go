package profile

// Opções por perfil.
//
// Assim como o isolamento de dados (ver data.go), elas são ligadas por um
// arquivo marcador dentro do próprio perfil. O nome começa com ponto porque o
// perfil é lido pelo OpenCode como se fosse ~/.config/opencode: qualquer coisa
// visível ali viraria configuração dele. As listagens do ocp também ignoram
// entradas ocultas, então o marcador não polui "ocp skills" e afins.
//
// Guardar a opção dentro do perfil — e não em um índice na raiz — é o que faz
// "ocp clone" e "ocp import" a herdarem de graça, e "ocp rm" a levar junto.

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
func (s *Store) Strict(name string) bool {
	if ValidateName(name) != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(s.Path(name), StrictMarker))
	return err == nil
}

// SetStrict liga ou desliga o modo estrito de um perfil.
func (s *Store) SetStrict(name string, on bool) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	marker := filepath.Join(dir, StrictMarker)

	if !on {
		if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("não foi possível desligar o modo estrito: %w", err)
		}
		return nil
	}
	if err := os.WriteFile(marker, []byte(strictText()), filePerm); err != nil {
		return fmt.Errorf("não foi possível ligar o modo estrito: %w", err)
	}
	return nil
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
//
// Um marcador ilegível não vira erro: cair no binário padrão é melhor do que
// impedir o perfil de abrir por causa de um arquivo auxiliar.
func (s *Store) Bin(name string) string {
	if ValidateName(name) != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(s.Path(name), BinMarker))
	if err != nil {
		return ""
	}
	// Só a primeira linha: assim dá para deixar um comentário embaixo.
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line)
}

// SetBin fixa (ou remove, com bin vazio) o binário do opencode de um perfil.
func (s *Store) SetBin(name, bin string) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	marker := filepath.Join(dir, BinMarker)

	bin = strings.TrimSpace(bin)
	if bin == "" {
		if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("não foi possível remover o binário do perfil: %w", err)
		}
		return nil
	}
	if err := os.WriteFile(marker, []byte(bin+"\n"), filePerm); err != nil {
		return fmt.Errorf("não foi possível fixar o binário do perfil: %w", err)
	}
	return nil
}
