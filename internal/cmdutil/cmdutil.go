package cmdutil

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// Env agrupa as dependências que os comandos precisam, para que os testes
// possam trocar o Store e o Launcher.
type Env struct {
	Store    *profile.Store
	Launcher Launcher
}

// NewEnv monta o Env padrão a partir do ambiente do processo.
func NewEnv() (*Env, error) {
	store, err := profile.Open()
	if err != nil {
		return nil, err
	}
	return &Env{Store: store, Launcher: ExecLauncher{}}, nil
}

// CompleteProfiles é a ValidArgsFunction usada pelos comandos que recebem um
// nome de perfil. Lê os diretórios de $OCP_PROFILES_DIR em tempo de execução.
func CompleteProfiles(maxArgs int) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if maxArgs >= 0 && len(args) >= maxArgs {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// ProfileNames devolve os perfis que começam com prefix. Erros são
// silenciosos: completion nunca deve poluir o shell.
func ProfileNames(prefix string) []string {
	store, err := profile.Open()
	if err != nil {
		return nil
	}
	names, err := store.List()
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			out = append(out, n)
		}
	}
	return out
}
