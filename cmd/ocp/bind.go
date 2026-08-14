package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

const bindLong = `Amarra o diretório atual a um perfil.

Grava um arquivo .ocp com o nome do perfil. A partir daí, "ocp" sem argumentos
abre esse perfil sempre que for chamado daqui ou de qualquer subdiretório — sem
menu e sem depender de qual foi o último perfil usado em outra aba.

A busca sobe do diretório atual e para na raiz do repositório, então o .ocp da
raiz vale para o projeto inteiro. Versione-o para combinar o perfil com o time,
ou coloque-o no .gitignore para mantê-lo só seu.

Sem argumentos, mostra o vínculo em vigor.`

func newBindCmd(env *cmdutil.Env) *cobra.Command {
	var remove bool

	cmd := &cobra.Command{
		Use:   "bind [perfil]",
		Short: "Amarra o diretório atual a um perfil",
		Long:  bindLong,
		Example: `  ocp bind backend     # este projeto abre com o perfil backend
  ocp bind             # mostra o vínculo em vigor
  ocp bind --rm        # remove o vínculo deste diretório`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()

			if remove {
				if len(args) > 0 {
					return fmt.Errorf("--rm não recebe nome de perfil")
				}
				path, err := profile.RemoveBinding(cwd)
				if err != nil {
					return err
				}
				if path == "" {
					return fmt.Errorf("não há vínculo em %s", cwd)
				}
				fmt.Fprintf(out, "vínculo removido (%s)\n", path)
				return nil
			}

			if len(args) == 0 {
				binding, err := profile.FindBinding(cwd)
				if err != nil {
					return err
				}
				if binding == nil {
					fmt.Fprintf(out, "nenhum vínculo a partir de %s\n", cwd)
					fmt.Fprintf(out, "crie um com: ocp bind <perfil>\n")
					return nil
				}
				fmt.Fprintf(out, "%s\t%s\n", binding.Name, binding.Path)
				if !env.Store.Exists(binding.Name) {
					fmt.Fprintf(cmd.ErrOrStderr(),
						"ocp: aviso: o perfil %q não existe mais\n", binding.Name)
				}
				return nil
			}

			// Amarrar a um perfil inexistente seria um erro só descoberto na
			// próxima vez que alguém abrisse o projeto.
			if _, err := env.Store.Resolve(args[0]); err != nil {
				return err
			}
			path, err := profile.WriteBinding(cwd, args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s vinculado ao perfil %q (%s)\n", cwd, args[0], path)
			return nil
		},
	}
	cmd.Flags().BoolVar(&remove, "rm", false, "remove o vínculo do diretório atual")
	return cmd
}
