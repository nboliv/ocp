// Package cli monta os comandos do ocp: o que cada um faz, o que ele aceita e
// como ele conta o resultado.
//
// Ele fica fora do cmd/ para poder ser testado como pacote — os testes que
// exercitam "ocp rm", "ocp doctor" e as completions vivem aqui, ao lado do
// código, e o cmd/ocp/main.go fica com o que só o binário faz: ler a versão de
// build e devolver o código de saída.
package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// Env agrupa as dependências que os comandos precisam, para que os testes
// possam trocar o Store, o Launcher e o lugar de onde o ocp acha que está
// rodando.
//
// Getwd e Home são campos, e não chamadas diretas a os.Getwd e os.UserHomeDir,
// porque o diretório de trabalho e o $HOME são estado global do processo:
// descrevê-los é mais barato — e mais seguro em testes paralelos — do que
// trocá-los. Um Env sem eles continua válido e fala com o sistema de verdade.
type Env struct {
	Store    *profile.Store
	Launcher launch.Launcher
	Getwd    func() (string, error)
	Home     func() (string, error)
}

// NewEnv monta o Env padrão a partir do ambiente do processo.
func NewEnv() (*Env, error) {
	store, err := profile.Open()
	if err != nil {
		return nil, err
	}
	return &Env{
		Store:    store,
		Launcher: launch.ExecLauncher{},
		Getwd:    os.Getwd,
		Home:     os.UserHomeDir,
	}, nil
}

// Cwd devolve o diretório de trabalho, ou "" quando não há um legível. Quem
// chama decide o que fazer sem ele — em geral, deixar de opinar.
func (e *Env) Cwd() string {
	dir, err := e.getwd()
	if err != nil {
		return ""
	}
	return dir
}

// RealHome devolve o home real, ou "" quando o sistema não o informa.
func (e *Env) RealHome() string {
	home, err := e.home()
	if err != nil {
		return ""
	}
	return home
}

func (e *Env) getwd() (string, error) {
	if e.Getwd != nil {
		return e.Getwd()
	}
	return os.Getwd()
}

func (e *Env) home() (string, error) {
	if e.Home != nil {
		return e.Home()
	}
	return os.UserHomeDir()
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
