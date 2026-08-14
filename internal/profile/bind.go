package profile

// Vínculo de projeto.
//
// O perfil "atual" do ocp (.current, na raiz dos perfis) é um estado global:
// dois terminais abertos em projetos diferentes disputam o mesmo registro, e
// quem abriu por último decide o que o "ocp" sem argumentos vai fazer.
//
// Um arquivo .ocp na raiz do projeto resolve isso amarrando o perfil ao lugar
// onde se trabalha, e não ao relógio. Ele contém só o nome do perfil.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// BindFile é o arquivo que amarra um diretório a um perfil.
const BindFile = ".ocp"

// EnvSelect escolhe o perfil quando não há nome no comando nem vínculo no
// projeto. O nome espelha o OCX_PROFILE do ocx; ela é lida pelo ocp, ao
// contrário de OPENCODE_PROFILE, que o ocp apenas exporta.
const EnvSelect = "OCP_PROFILE"

// Binding descreve o vínculo encontrado a partir de um diretório.
type Binding struct {
	// Name é o perfil declarado no arquivo.
	Name string
	// Path é o .ocp que declarou o vínculo.
	Path string
}

// FindBinding sobe de startDir procurando um arquivo .ocp, parando no
// diretório que contém .git (inclusive) ou na raiz do sistema. Devolve nil
// quando não há vínculo — o caso comum.
//
// A subida imita a do próprio OpenCode ao procurar configuração de projeto:
// quem trabalha em um subdiretório do repositório encontra o .ocp da raiz.
func FindBinding(startDir string) (*Binding, error) {
	dir := filepath.Clean(startDir)
	for {
		path := filepath.Join(dir, BindFile)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			name, err := readBinding(path)
			if err != nil {
				return nil, err
			}
			return &Binding{Name: name, Path: path}, nil
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}

		// O repositório é o teto da busca: um .ocp acima dele pertence a outro
		// contexto, não a este projeto.
		if isRepoRoot(dir) {
			return nil, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, nil
		}
		dir = parent
	}
}

// readBinding lê e valida o nome de perfil declarado em path.
func readBinding(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// Só a primeira linha não vazia: o resto pode ser comentário.
	var name string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			name = line
			break
		}
	}
	if name == "" {
		return "", fmt.Errorf("%s não declara nenhum perfil", path)
	}
	if err := ValidateName(name); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return name, nil
}

// WriteBinding grava o vínculo de dir para o perfil name.
func WriteBinding(dir, name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	path := filepath.Join(dir, BindFile)
	content := fmt.Sprintf("%s\n\n# Perfil do ocp para este projeto. Criado por \"ocp bind\".\n", name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("não foi possível gravar %s: %w", path, err)
	}
	return path, nil
}

// RemoveBinding apaga o vínculo de dir. Devolve o caminho removido, ou ""
// quando não havia vínculo ali.
func RemoveBinding(dir string) (string, error) {
	path := filepath.Join(dir, BindFile)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("não foi possível remover %s: %w", path, err)
	}
	return path, nil
}

// isRepoRoot informa se dir contém um .git — diretório em um repositório
// comum, arquivo em worktrees e submódulos.
func isRepoRoot(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}
