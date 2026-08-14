package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
)

func newMoveCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:     "mv <antigo> <novo>",
		Aliases: []string{"move", "rename"},
		Short:   "Renomeia um perfil",
		Long: "Renomeia o perfil e tudo que é indexado pelo nome dele: o agente\n" +
			"principal, o \"default_agent\" do opencode.json, os dados isolados e o\n" +
			"registro de perfil atual.\n\n" +
			"O HOME sombra antigo é descartado — ele só contém symlinks e é remontado\n" +
			"no próximo launch.\n\n" +
			"Um vínculo de projeto (.ocp) que aponte para o nome antigo não é\n" +
			"atualizado: ele pode estar em qualquer lugar do disco. O \"ocp doctor\"\n" +
			"não o alcança, mas o próprio ocp avisa ao abrir.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			src, dst := args[0], args[1]
			dir, err := env.Store.Move(src, dst)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if src == dst {
				fmt.Fprintf(out, "perfil %q já se chama assim\n", dst)
				return nil
			}
			fmt.Fprintf(out, "perfil %q renomeado para %q em %s\n", src, dst, dir)
			if env.Store.DataIsolated(dst) {
				fmt.Fprintf(out, "  dados isolados movidos para %s\n", env.Store.DataPath(dst))
			}
			return nil
		},
	}
}
