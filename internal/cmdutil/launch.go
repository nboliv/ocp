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

// EnvStrict liga o modo estrito para qualquer perfil, sem precisar marcá-los um
// a um. Equivale a passar --strict em todos os launches.
const EnvStrict = "OCP_STRICT"

// EnvNoCwdWarning silencia o aviso de diretório de trabalho, para quem sabe do
// vazamento e trabalha dentro do home mesmo assim.
const EnvNoCwdWarning = "OCP_NO_CWD_WARNING"

// LaunchOptions são as decisões tomadas na linha de comando (ou no ambiente)
// que mudam como o perfil é aberto.
type LaunchOptions struct {
	// Shared desliga o HOME sombra: o perfil vira uma camada sobre a
	// configuração global, como antes do isolamento existir.
	Shared bool
	// Strict fecha a brecha do diretório de trabalho, ignorando as skills e a
	// configuração que o OpenCode acharia subindo do cwd. Vale além do
	// marcador do perfil, nunca no lugar dele.
	Strict bool
}

// OptionsFromEnv devolve as opções ligadas por variável de ambiente, que os
// comandos depois combinam com as flags.
func OptionsFromEnv() LaunchOptions {
	return LaunchOptions{
		Shared: os.Getenv(EnvSharedHome) != "",
		Strict: os.Getenv(EnvStrict) != "",
	}
}

// StrictFor informa se o perfil será aberto em modo estrito, somando o que veio
// da linha de comando ao que está marcado no próprio perfil.
func (o LaunchOptions) StrictFor(store *profile.Store, name string) bool {
	return o.Strict || store.Strict(name)
}

// LaunchEnv monta o ambiente com que o opencode será executado.
//
// No modo isolado (padrão) monta um HOME sombra: só o perfil é enxergado como
// configuração do OpenCode, e agentes/skills/plugins globais ficam de fora. No
// modo compartilhado apenas define OPENCODE_CONFIG_DIR, o que soma o perfil à
// configuração global em vez de substituí-la.
func LaunchEnv(store *profile.Store, name, profileDir string, opts LaunchOptions) ([]string, error) {
	// OPENCODE_PROFILE não muda nada no OpenCode: serve para o próprio perfil se
	// identificar em plugins, statusline e no prompt do shell.
	base := WithEnv(os.Environ(), profile.EnvProfile, name)

	// O modo estrito é ortogonal ao HOME sombra: um fecha o que o OpenCode
	// procura a partir do $HOME, o outro o que ele procura subindo do cwd. Por
	// isso vale nos dois modos.
	if opts.StrictFor(store, name) {
		for _, kv := range profile.StrictEnv {
			base = WithEnv(base, kv[0], kv[1])
		}
	}

	// O isolamento de dados também é ortogonal ao do HOME: vale nos dois modos,
	// porque quem marcou o perfil quer a conta separada de qualquer jeito.
	dataHome := ""
	if store.DataIsolated(name) {
		dataHome = store.DataPath(name)
		if err := os.MkdirAll(dataHome, 0o700); err != nil {
			return nil, fmt.Errorf("não foi possível criar o diretório de dados do perfil: %w", err)
		}
	}

	if opts.Shared {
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
// home real como se fosse o projeto — a brecha que o HOME sombra não fecha,
// porque essa busca é ancorada no cwd e não no $HOME.
//
// O modo estrito fecha exatamente essa brecha, então silencia o aviso.
//
// Falhas de ambiente são ignoradas de propósito: o aviso é um extra e nunca
// deve impedir o launch.
func WarnCwdLeak(w io.Writer, shared, strict bool) {
	if shared || strict || os.Getenv(EnvNoCwdWarning) != "" {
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
		fmt.Fprintf(w, "ocp: ou abra em modo estrito: ocp --strict <perfil>\n")
	}
}
