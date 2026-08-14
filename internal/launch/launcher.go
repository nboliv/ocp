// Package launch decide como o opencode é aberto: qual binário executar, com
// que ambiente e sob qual isolamento.
//
// É a parte mais delicada do ocp — o HOME sombra, os XDG e o modo estrito são
// resolvidos aqui — e por isso ela tem um pacote com nome próprio, em vez de
// morar num "util" ao lado dos helpers de linha de comando.
package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/nboliv/ocp/internal/profile"
)

// EnvBin permite apontar para outro binário do opencode (útil em testes).
const EnvBin = "OCP_OPENCODE_BIN"

// DefaultBin é o binário procurado no PATH quando OCP_OPENCODE_BIN não existe.
const DefaultBin = "opencode"

// ExitError sinaliza que o processo filho terminou com um código específico,
// que o ocp deve propagar.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("opencode saiu com código %d", e.Code) }

// Launcher abstrai "executar o opencode", para que os comandos possam ser
// testados sem o binário instalado.
type Launcher interface {
	// Launch executa bin com args (sem o argv[0]) e o ambiente env.
	// Em caso de sucesso via exec(2), a chamada não retorna.
	Launch(bin string, args []string, env []string) error
}

// ExecLauncher substitui o processo atual via syscall.Exec, mantendo sinais,
// stdin e stdout intactos. Se o exec falhar, cai para os/exec propagando o
// código de saída.
type ExecLauncher struct{}

// Launch implementa Launcher.
func (ExecLauncher) Launch(bin string, args []string, env []string) error {
	argv := append([]string{bin}, args...)

	// Sucesso aqui não retorna: o processo atual vira o opencode.
	execErr := syscall.Exec(bin, argv, env)

	cmd := exec.Command(bin, args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return &ExitError{Code: ee.ExitCode()}
		}
		return fmt.Errorf("não foi possível executar %s (exec: %v): %w", bin, execErr, err)
	}
	return nil
}

// LookBin resolve o caminho do binário do opencode.
func LookBin() (string, error) {
	bin := DefaultBin
	if v := os.Getenv(EnvBin); v != "" {
		bin = v
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Errorf("binário %q não encontrado no PATH: %w", bin, err)
	}
	return path, nil
}

// LookBinFor resolve o binário do opencode de um perfil, na ordem: o que o
// perfil fixou (.ocp-bin), OCP_OPENCODE_BIN e o "opencode" do PATH.
//
// O binário por perfil é o que permite testar um build do opencode em um perfil
// só, sem trocar o do resto da máquina.
func LookBinFor(store *profile.Store, name string) (string, error) {
	bin := store.Bin(name)
	if bin == "" {
		return LookBin()
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Errorf("binário %q, fixado pelo perfil %q em %s, não encontrado: %w",
			bin, name, profile.BinMarker, err)
	}
	return path, nil
}
