package cmdutil

import (
	"fmt"
	"io"
	"os"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

// EnvSharedHome desliga o isolamento e volta ao comportamento antigo, em que o
// perfil apenas se soma à configuração global.
const EnvSharedHome = "OCP_SHARED_HOME"

// EnvNoCwdWarning silencia o aviso de diretório de trabalho, para quem sabe do
// vazamento e trabalha dentro do home mesmo assim.
const EnvNoCwdWarning = "OCP_NO_CWD_WARNING"

// LaunchEnv monta o ambiente com que o opencode será executado.
//
// No modo isolado (padrão) monta um HOME sombra: só o perfil é enxergado como
// configuração do OpenCode, e agentes/skills/plugins globais ficam de fora. No
// modo compartilhado apenas define OPENCODE_CONFIG_DIR, o que soma o perfil à
// configuração global em vez de substituí-la.
func LaunchEnv(store *profile.Store, name, profileDir string, shared bool) ([]string, error) {
	// OPENCODE_PROFILE não muda nada no OpenCode: serve para o próprio perfil se
	// identificar em plugins, statusline e no prompt do shell.
	base := WithEnv(os.Environ(), profile.EnvProfile, name)

	// O isolamento de dados é ortogonal ao do HOME: vale nos dois modos, porque
	// quem marcou o perfil quer a conta separada de qualquer jeito.
	dataHome := ""
	if store.DataIsolated(name) {
		dataHome = store.DataPath(name)
		if err := os.MkdirAll(dataHome, 0o700); err != nil {
			return nil, fmt.Errorf("não foi possível criar o diretório de dados do perfil: %w", err)
		}
	}

	if shared {
		base = WithEnv(base, profile.EnvConfigDir, profileDir)
		if dataHome != "" {
			base = WithEnv(base, "XDG_DATA_HOME", dataHome)
		}
		return base, nil
	}

	realHome, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	home, err := sandbox.Build(store.HomePath(name), realHome, profileDir)
	if err != nil {
		return nil, err
	}
	// OPENCODE_CONFIG_DIR fica de fora de propósito: dentro do sandbox o perfil
	// já *é* ~/.config/opencode, e defini-la de novo faria o OpenCode carregar o
	// mesmo diretório duas vezes.
	return home.Env(base, realHome, dataHome), nil
}

// WarnCwdLeak avisa em w quando o diretório de trabalho faz o OpenCode varrer o
// home real como se fosse o projeto — a única brecha que o HOME sombra não
// fecha, porque essa busca é ancorada no cwd e não no $HOME.
//
// Falhas de ambiente são ignoradas de propósito: o aviso é um extra e nunca
// deve impedir o launch.
func WarnCwdLeak(w io.Writer, shared bool) {
	if shared || os.Getenv(EnvNoCwdWarning) != "" {
		// No modo compartilhado não há isolamento para furar.
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if leak := sandbox.CheckCwd(cwd, realHome); leak != nil {
		fmt.Fprint(w, leak.Warning())
	}
}
