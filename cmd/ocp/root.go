package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

const rootLong = `ocp gerencia múltiplos perfis de configuração do OpenCode.

Cada perfil é um diretório com a configuração completa de um contexto de uso
(opencode.json, agent/*.md, skills/<nome>/SKILL.md, plugin/*.js|ts). Ativar um
perfil significa rodar o opencode com OPENCODE_CONFIG_DIR apontando para ele.

Sem argumentos, o ocp mostra um menu para escolher o perfil.
Com um nome de perfil, abre o opencode direto, repassando os demais argumentos.`

// newRootCmd monta o comando raiz e todos os subcomandos.
//
// O root usa DisableFlagParsing para que "ocp <perfil> --flag-do-opencode"
// repasse as flags sem o cobra tentar interpretá-las.
func newRootCmd(env *cmdutil.Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ocp [perfil] [args do opencode...]",
		Short: "Gerenciador de perfis do OpenCode",
		Long:  rootLong,
		Example: `  ocp                      # escolhe um perfil interativamente
  ocp backend              # abre o opencode com o perfil backend
  ocp backend --model x    # repassa argumentos para o opencode
  ocp list                 # lista os perfis`,
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		SilenceUsage:          true,
		SilenceErrors:         true,
		Args:                  cobra.ArbitraryArgs,
		ValidArgsFunction:     completeRoot,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRoot(cmd, env, args)
		},
	}

	cmd.AddCommand(
		newListCmd(env),
		newNewCmd(env),
		newImportCmd(env),
		newCloneCmd(env),
		newRemoveCmd(env),
		newClearCmd(env),
		newCurrentCmd(env),
		newPathCmd(env),
		newShowCmd(env),
		newDoctorCmd(env),
		newExecCmd(env),
	)
	for _, k := range profile.AllKinds {
		cmd.AddCommand(newKindCmd(env, k))
	}
	return cmd
}

// completeRoot sugere os perfis na primeira posição. Os subcomandos são
// acrescentados pelo próprio cobra. A partir do segundo argumento tudo é
// repassado ao opencode, então caímos na completion de arquivos.
func completeRoot(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveDefault
	}
	return cmdutil.ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
}

func runRoot(cmd *cobra.Command, env *cmdutil.Env, args []string) error {
	// O root tem DisableFlagParsing (para repassar as flags do opencode
	// intactas), então as poucas flags do próprio ocp são tratadas à mão, antes
	// do nome do perfil.
	shared := os.Getenv(cmdutil.EnvSharedHome) != ""
	for len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			return cmd.Help()
		case "-v", "--version":
			fmt.Fprintf(cmd.OutOrStdout(), "ocp %s\n", cmd.Root().Version)
			return nil
		case "--shared", "--shared-home":
			shared = true
			args = args[1:]
			continue
		}
		if strings.HasPrefix(args[0], "-") {
			return fmt.Errorf("flag desconhecida %q — use \"ocp <perfil> %s\" para repassá-la ao opencode", args[0], args[0])
		}
		break
	}

	var name string
	var rest []string
	if len(args) == 0 {
		picked, err := pickProfile(env.Store, cmd.InOrStdin(), cmd.OutOrStdout())
		if err != nil {
			return err
		}
		name = picked
	} else {
		name = args[0]
		rest = args[1:]
	}

	dir, err := env.Store.Resolve(name)
	if err != nil {
		return err
	}
	if err := env.Store.SetCurrent(name); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "ocp: aviso: não foi possível registrar o perfil atual: %v\n", err)
	}

	bin, err := cmdutil.LookBin()
	if err != nil {
		return err
	}
	envVars, err := cmdutil.LaunchEnv(env.Store, name, dir, shared)
	if err != nil {
		return err
	}
	cmdutil.WarnCwdLeak(cmd.ErrOrStderr(), shared)
	return env.Launcher.Launch(bin, rest, envVars)
}

// pickProfile mostra um menu numerado e devolve o perfil escolhido.
func pickProfile(store *profile.Store, in io.Reader, out io.Writer) (string, error) {
	names, err := store.List()
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", fmt.Errorf("nenhum perfil em %s — crie um com: ocp new <perfil>", store.Root)
	}

	current, _ := store.Current()
	fmt.Fprintf(out, "Perfis em %s:\n", store.Root)
	for i, n := range names {
		marker := " "
		if n == current {
			marker = "*"
		}
		fmt.Fprintf(out, " %s %2d) %s\n", marker, i+1, n)
	}
	if current != "" {
		fmt.Fprintf(out, "\nEscolha [1-%d] (enter = %s): ", len(names), current)
	} else {
		fmt.Fprintf(out, "\nEscolha [1-%d]: ", len(names))
	}

	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	choice := strings.TrimSpace(line)

	if choice == "" {
		if current != "" && store.Exists(current) {
			return current, nil
		}
		return "", errors.New("nenhum perfil escolhido")
	}
	if n, convErr := strconv.Atoi(choice); convErr == nil {
		if n < 1 || n > len(names) {
			return "", fmt.Errorf("escolha %d fora do intervalo [1-%d]", n, len(names))
		}
		return names[n-1], nil
	}
	// Também aceita o nome digitado direto.
	for _, n := range names {
		if n == choice {
			return n, nil
		}
	}
	return "", fmt.Errorf("escolha inválida: %q", choice)
}
