package profile

// Isolamento de dados.
//
// Por padrão todos os perfis compartilham o XDG_DATA_HOME do home real: as
// credenciais (auth.json), as sessões, o histórico e o banco do OpenCode são os
// mesmos em qualquer perfil. Quase sempre é o que se quer — trocar de perfil
// muda os agentes, as skills e os plugins, não a conta nem o que já foi
// conversado.
//
// Um perfil marcado com o arquivo .ocp-data ganha o próprio XDG_DATA_HOME em
// <raiz>/.data/<perfil>, e com ele conta, sessões e banco separados. É o que
// permite manter duas contas diferentes na mesma máquina. O custo é real e por
// isso o isolamento é opcional: o histórico deixa de ser compartilhado, o
// OpenCode baixa de novo o que guarda em <XDG_DATA_HOME>/opencode/bin e o banco
// do perfil cresce por conta própria.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nboliv/ocp/internal/xdg"
)

const (
	// DataMarker é o arquivo, dentro do perfil, que liga o isolamento de dados.
	// O nome começa com ponto porque o perfil é lido pelo OpenCode como se
	// fosse ~/.config/opencode, e as listagens do ocp ignoram entradas ocultas.
	DataMarker = ".ocp-data"

	// dataDir guarda os XDG_DATA_HOME dos perfis com dados isolados.
	dataDir = ".data"

	// dataSubdir é o diretório que o OpenCode cria dentro do XDG_DATA_HOME.
	dataSubdir = "opencode"
)

// markerTemplate é o conteúdo do .ocp-data. Ele não é lido por ninguém: existe
// só para explicar o arquivo a quem o encontrar no perfil.
const markerTemplate = `Perfil com dados isolados.

Credenciais, sessões, histórico e banco deste perfil ficam em:
  %s

Este arquivo é o que liga o isolamento. Apague-o para voltar a compartilhar os
dados com o home real — o diretório acima continua no lugar.
`

// CredentialFiles são os arquivos de credencial do OpenCode dentro de
// <XDG_DATA_HOME>/opencode. São os únicos que o ocp copia ao isolar os dados de
// um perfil: o banco e as sessões ficam de fora de propósito, porque o que se
// quer herdar é o login, não o histórico (o opencode.db passa fácil dos 70 MB).
var CredentialFiles = []string{"auth.json", "account.json"}

// DataPath devolve o XDG_DATA_HOME de um perfil com dados isolados. O caminho
// existe mesmo que o perfil compartilhe os dados — nesse caso ninguém o usa.
func (s *Store) DataPath(name string) string {
	return filepath.Join(s.Root, dataDir, name)
}

// DataIsolated informa se o perfil tem dados próprios em vez de compartilhá-los
// com o home real.
func (s *Store) DataIsolated(name string) bool {
	if ValidateName(name) != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(s.Path(name), DataMarker))
	return err == nil
}

// SetDataIsolated liga ou desliga o isolamento de dados de um perfil.
//
// Desligar não apaga <raiz>/.data/<perfil>: os dados continuam lá, intactos,
// prontos para quando o isolamento for religado. Quem quiser removê-los de
// verdade usa "ocp rm".
func (s *Store) SetDataIsolated(name string, on bool) error {
	dir, err := s.Resolve(name)
	if err != nil {
		return err
	}
	marker := filepath.Join(dir, DataMarker)

	if !on {
		if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("não foi possível desligar o isolamento de dados: %w", err)
		}
		return nil
	}

	data := fmt.Sprintf(markerTemplate, s.DataPath(name))
	if err := os.WriteFile(marker, []byte(data), filePerm); err != nil {
		return fmt.Errorf("não foi possível ligar o isolamento de dados: %w", err)
	}
	_, err = s.EnsureDataDir(name)
	return err
}

// DefaultDataHome devolve a raiz de dados que o OpenCode usa por padrão,
// respeitando $XDG_DATA_HOME e caindo em ~/.local/share. É a raiz, não o
// diretório do OpenCode dentro dela.
func DefaultDataHome() (string, error) {
	return xdg.Base(xdg.DataHome, ".local", "share")
}

// EnsureDataDir cria, se preciso, e devolve o XDG_DATA_HOME do perfil.
//
// O diretório precisa existir antes do launch: o OpenCode escreve nele. Marcar
// o perfil e abri-lo são caminhos diferentes que chegam aqui, e os dois têm que
// criar com a mesma permissão — é onde ficam as credenciais.
func (s *Store) EnsureDataDir(name string) (string, error) {
	dir := s.DataPath(name)
	if err := os.MkdirAll(dir, privatePerm); err != nil {
		return "", fmt.Errorf("não foi possível criar o diretório de dados: %w", err)
	}
	return dir, nil
}

// CredentialsPresent devolve, em ordem, os CredentialFiles que existem dentro
// de dataHome (uma raiz XDG_DATA_HOME).
func CredentialsPresent(dataHome string) []string {
	var found []string
	for _, name := range CredentialFiles {
		if _, err := os.Stat(filepath.Join(dataHome, dataSubdir, name)); err == nil {
			found = append(found, name)
		}
	}
	return found
}

// SeedCredentials copia as credenciais de srcHome para dstHome — ambos raízes
// XDG_DATA_HOME, ou seja, os arquivos ficam em <raiz>/opencode/. Devolve os
// nomes copiados.
//
// Arquivos ausentes na origem são ignorados e destinos já existentes não são
// sobrescritos: semear credencial é uma conveniência para o perfil novo já
// nascer autenticado, nunca uma forma de sobrepor o login de um perfil.
func SeedCredentials(dstHome, srcHome string) ([]string, error) {
	if sameOrInside(srcHome, dstHome) {
		return nil, nil
	}
	var copied []string
	for _, name := range CredentialFiles {
		src := filepath.Join(srcHome, dataSubdir, name)
		info, err := os.Stat(src)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return copied, err
		}
		dst := filepath.Join(dstHome, dataSubdir, name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), privatePerm); err != nil {
			return copied, err
		}
		// A permissão vem da origem: o auth.json do OpenCode é 0600 e tem que
		// continuar sendo.
		if err := copyFile(src, dst, info.Mode().Perm()); err != nil {
			return copied, fmt.Errorf("não foi possível copiar %s: %w", name, err)
		}
		copied = append(copied, name)
	}
	return copied, nil
}
