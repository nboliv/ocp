// Package vcs responde à única pergunta que o ocp faz ao controle de versão:
// onde o repositório começa.
//
// Ela aparece em dois lugares que precisam concordar: a busca do vínculo de
// projeto (.ocp, no pacote profile) e a busca de configuração de projeto que o
// opencode faz subindo do diretório de trabalho (no pacote sandbox). As duas
// param no mesmo teto, e é essa coincidência que faz o aviso de vazamento valer
// exatamente onde o vínculo vale.
package vcs

import (
	"os"
	"path/filepath"
)

// Marker é o que marca a raiz de um repositório git.
const Marker = ".git"

// IsRepoRoot informa se dir contém um .git. Ele pode ser um diretório
// (repositório comum) ou um arquivo (worktree ou submódulo), então a checagem
// é por existência e não por tipo.
func IsRepoRoot(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, Marker))
	return err == nil
}
