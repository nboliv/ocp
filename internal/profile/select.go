package profile

// Qual perfil um "ocp" sem argumentos abriria.
//
// A ordem existe para que o lugar onde se trabalha valha mais que o relógio: um
// projeto com vínculo abre sempre o mesmo perfil, independente de qual foi o
// último usado em outra aba.
//
//  1. o .ocp do projeto (subindo do cwd até a raiz do repositório)
//  2. a variável OCP_PROFILE
//  3. o último perfil usado, que é o padrão do menu interativo
//
// A pergunta é feita em dois lugares — pelo launch, para abrir, e pelo doctor,
// para diagnosticar o que aconteceria aqui. Eles precisam da mesma resposta,
// então a precedência mora aqui e não em nenhum dos dois.

import (
	"os"
	"strings"
)

// Source diz o que decidiu o perfil.
type Source int

const (
	// SourceNone: nada decidiu. Não há vínculo, variável nem perfil anterior —
	// só perguntando ao usuário.
	SourceNone Source = iota
	// SourceBinding: o .ocp de um projeto.
	SourceBinding
	// SourceEnv: a variável OCP_PROFILE.
	SourceEnv
	// SourceCurrent: o último perfil usado. É uma resposta mais fraca que as
	// outras duas — ela não abre o perfil sozinha, apenas é o que o menu
	// interativo oferece como padrão.
	SourceCurrent
)

// Selection é o perfil que a precedência escolheu, e por quê.
type Selection struct {
	Name   string
	Source Source
	// Path é o .ocp que declarou o vínculo, quando Source é SourceBinding.
	Path string
}

// Origin nomeia quem apontou para o perfil, para as mensagens de erro: o
// arquivo de vínculo ou a variável de ambiente.
func (s Selection) Origin() string {
	switch s.Source {
	case SourceBinding:
		return s.Path
	case SourceEnv:
		return EnvSelect
	}
	return ""
}

// Select aplica a precedência a partir de cwd, sem nunca interagir e sem
// validar se o perfil existe — quem chama decide o que fazer com um vínculo
// quebrado, e só o launch pode perguntar ao usuário.
//
// cwd vazio pula a busca do vínculo, para o caso de não haver diretório de
// trabalho legível.
func (s *Store) Select(cwd string) (Selection, error) {
	if cwd != "" {
		binding, err := FindBinding(cwd)
		if err != nil {
			return Selection{}, err
		}
		if binding != nil {
			return Selection{Name: binding.Name, Source: SourceBinding, Path: binding.Path}, nil
		}
	}
	if name := strings.TrimSpace(os.Getenv(EnvSelect)); name != "" {
		return Selection{Name: name, Source: SourceEnv}, nil
	}
	current, err := s.Current()
	if err != nil {
		return Selection{}, err
	}
	if current == "" {
		return Selection{}, nil
	}
	return Selection{Name: current, Source: SourceCurrent}, nil
}
