package profile

// Marcadores de perfil.
//
// Toda opção que vale por perfil — modo estrito, isolamento de dados, binário
// próprio — é ligada por um arquivo dentro do próprio perfil. O nome começa com
// ponto porque o perfil é lido pelo OpenCode como se fosse ~/.config/opencode:
// qualquer coisa visível ali viraria configuração dele. As listagens do ocp
// também ignoram entradas ocultas, então o marcador não polui "ocp skills" e
// afins.
//
// Guardar a opção dentro do perfil — e não em um índice na raiz — é o que faz
// "ocp clone" e "ocp import" a herdarem de graça, "ocp mv" a levar junto e
// "ocp rm" a apagar com o resto.
//
// Este arquivo é só o mecanismo. Cada opção é declarada onde ela é explicada:
// o modo estrito e o binário em options.go, o isolamento de dados em data.go.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// marker descreve um arquivo marcador dentro do perfil.
type marker struct {
	// file é o nome do arquivo, sempre começando com ponto.
	file string
	// on e off completam "não foi possível ..." quando ligar ou desligar a
	// opção falha. Marcadores diferentes falam de coisas diferentes: um se liga
	// e desliga, outro se fixa e se remove.
	on, off string
	// explain devolve o texto escrito ao ligar a opção. Ninguém o lê: existe
	// para explicar o arquivo a quem o encontrar no perfil. Marcadores que
	// guardam um valor (e não um estado) deixam isso nil.
	explain func(s *Store, name string) string
	// after roda depois de ligar, para o que o arquivo não resolve sozinho.
	after func(s *Store, name string) error
}

// hasMarker informa se o marcador está presente no perfil. Um nome inválido
// nunca tem marcador — perguntar não é operação que deva falhar.
func (s *Store) hasMarker(name string, m marker) bool {
	if ValidateName(name) != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(s.Path(name), m.file))
	return err == nil
}

// readMarker devolve a primeira linha do marcador, sem espaços nas bordas, ou
// "" quando ele não existe ou não pode ser lido.
//
// Só a primeira linha: assim dá para deixar um comentário embaixo do valor. Um
// marcador ilegível não vira erro — cair no padrão é melhor do que impedir o
// perfil de abrir por causa de um arquivo auxiliar.
func (s *Store) readMarker(name string, m marker) string {
	if ValidateName(name) != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(s.Path(name), m.file))
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line)
}

// putMarker grava o marcador com content. O perfil precisa existir.
func (s *Store) putMarker(name string, m marker, content string) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, m.file), []byte(content), filePerm); err != nil {
		return fmt.Errorf("não foi possível %s: %w", m.on, err)
	}
	if m.after != nil {
		return m.after(s, name)
	}
	return nil
}

// dropMarker remove o marcador. Ele não existir não é erro: desligar o que já
// está desligado é o resultado que se queria.
func (s *Store) dropMarker(name string, m marker) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, m.file)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("não foi possível %s: %w", m.off, err)
	}
	return nil
}

// toggleMarker liga ou desliga uma opção de estado, escrevendo a explicação do
// marcador ao ligar.
func (s *Store) toggleMarker(name string, m marker, on bool) error {
	if !on {
		return s.dropMarker(name, m)
	}
	content := ""
	if m.explain != nil {
		content = m.explain(s, name)
	}
	return s.putMarker(name, m, content)
}
