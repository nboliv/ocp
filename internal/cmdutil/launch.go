package cmdutil

import (
	"os"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

// EnvSharedHome desliga o isolamento e volta ao comportamento antigo, em que o
// perfil apenas se soma à configuração global.
const EnvSharedHome = "OCP_SHARED_HOME"

// LaunchEnv monta o ambiente com que o opencode será executado.
//
// No modo isolado (padrão) monta um HOME sombra: só o perfil é enxergado como
// configuração do OpenCode, e agentes/skills/plugins globais ficam de fora. No
// modo compartilhado apenas define OPENCODE_CONFIG_DIR, o que soma o perfil à
// configuração global em vez de substituí-la.
func LaunchEnv(store *profile.Store, name, profileDir string, shared bool) ([]string, error) {
	base := os.Environ()
	if shared {
		return WithEnv(base, profile.EnvConfigDir, profileDir), nil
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
	return home.Env(base, realHome), nil
}
