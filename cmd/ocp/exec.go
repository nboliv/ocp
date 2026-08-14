package main

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
)

const execLong = `Executa um comando qualquer dentro do HOME sombra de um perfil.

É assim que se instala uma skill em um perfil só. O "npx skills" resolve o
diretório global a partir do $HOME, então rodando por baixo do sandbox ele
escreve em <perfil>/.agents/skills em vez de ~/.agents/skills:

  ocp exec backend -- npx skills add mattpocock/skills -g

Cuidado: o HOME sombra isola tudo, não só as skills. Um "ocp exec X -- claude"
rodaria o Claude Code com um ~/.claude vazio.`

func newExecCmd(env *cmdutil.Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec <perfil> [--] <comando> [args...]",
		Short: "Roda um comando com o HOME sombra do perfil",
		Long:  execLong,
		Example: `  ocp exec backend -- npx skills add mattpocock/skills -g
  ocp exec backend -- npx skills list -g
  ocp exec backend -- env`,
		// O comando pode ter flags próprias (-g, --force), que não são nossas.
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExec(cmd, env, args)
		},
	}
	return cmd
}

func runExec(cmd *cobra.Command, env *cmdutil.Env, args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		return cmd.Help()
	}
	if len(args) == 0 {
		return fmt.Errorf("informe o perfil e o comando — ex.: ocp exec backend -- npx skills list -g")
	}

	name := args[0]
	rest := args[1:]
	// O "--" é opcional: só serve para o shell e para a leitura humana.
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return fmt.Errorf("informe o comando a executar — ex.: ocp exec %s -- npx skills list -g", name)
	}

	dir, err := env.Store.Resolve(name)
	if err != nil {
		return err
	}

	bin, err := exec.LookPath(rest[0])
	if err != nil {
		return fmt.Errorf("comando %q não encontrado no PATH: %w", rest[0], err)
	}

	// Sempre isolado: rodar o exec sem sandbox seria o mesmo que rodar o
	// comando direto no shell, e escreveria no home real. O modo estrito do
	// perfil, quando marcado, vem junto — para que "ocp exec X -- opencode"
	// enxergue o mesmo que "ocp X".
	envVars, err := cmdutil.LaunchEnv(env.Store, name, dir, cmdutil.LaunchOptions{})
	if err != nil {
		return err
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "ocp: %s (HOME do perfil %q)\n", strings.Join(rest, " "), name)
	return env.Launcher.Launch(bin, rest[1:], envVars)
}
