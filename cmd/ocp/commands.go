package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

func newListCmd(env *cmdutil.Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:               "list",
		Aliases:           []string{"ls"},
		Short:             "Lista os perfis disponíveis",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			names, err := env.Store.List()
			if err != nil {
				return err
			}
			current, _ := env.Store.Current()

			if asJSON {
				type row struct {
					Name         string `json:"name"`
					Current      bool   `json:"current"`
					Strict       bool   `json:"strict"`
					DataIsolated bool   `json:"data_isolated"`
				}
				rows := make([]row, 0, len(names))
				for _, n := range names {
					rows = append(rows, row{
						Name:         n,
						Current:      n == current,
						Strict:       env.Store.Strict(n),
						DataIsolated: env.Store.DataIsolated(n),
					})
				}
				return writeJSON(cmd.OutOrStdout(), map[string]any{
					"root":     env.Store.Root,
					"current":  current,
					"profiles": rows,
				})
			}

			if len(names) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(),
					"nenhum perfil em %s\ncrie um com: ocp new <perfil>\n", env.Store.Root)
				return nil
			}
			for _, n := range names {
				if n == current {
					fmt.Fprintf(cmd.OutOrStdout(), "* %s\n", n)
					continue
				}
				fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", n)
			}
			return nil
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func newNewCmd(env *cmdutil.Env) *cobra.Command {
	var opts profileOpts

	cmd := &cobra.Command{
		Use:   "new <perfil>",
		Short: "Cria a estrutura de um novo perfil",
		Long: "Cria <perfil> com opencode.json, agent/<perfil>.md, skills/, command/ e plugin/.\n\n" +
			"Por padrão o perfil compartilha credenciais, sessões e histórico com o\n" +
			"home real: trocar de perfil muda os agentes e as skills, não a conta.\n" +
			"Use --isolate-data para dar ao perfil uma conta e um histórico próprios.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.validate(); err != nil {
				return err
			}
			dir, err := env.Store.Create(args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "perfil %q criado em %s\n", args[0], dir)
			fmt.Fprintf(out, "  %s/%s\n", dir, profile.ConfigFile)
			fmt.Fprintf(out, "  %s/%s/%s.md\n", dir, profile.AgentDir, args[0])
			// Os diretórios saem de AllKinds, e não de uma lista aqui: quem
			// cria é o Create, e as duas listas divergiriam. O agente já
			// apareceu acima, com o arquivo dentro dele.
			for _, k := range profile.AllKinds {
				if k == profile.KindAgent {
					continue
				}
				fmt.Fprintf(out, "  %s/%s/\n", dir, k.PrimaryDir())
			}

			// Perfil novo nasce vazio: não há de onde herdar credencial.
			lines, err := opts.apply(env.Store, args[0], "")
			if err != nil {
				return err
			}
			printLines(out, "  ", lines)

			fmt.Fprintf(out, "\nabra com: ocp %s\n", args[0])
			return nil
		},
	}
	addProfileOptsFlags(cmd, &opts, false)
	return cmd
}

func newCloneCmd(env *cmdutil.Env) *cobra.Command {
	var opts profileOpts

	cmd := &cobra.Command{
		Use:   "clone <origem> <novo>",
		Short: "Copia um perfil inteiro para um novo nome",
		Long: "Copia <origem> para <novo>, renomeia agent/<origem>.md para\n" +
			"agent/<novo>.md, atualiza o \"name:\" do frontmatter e o\n" +
			"\"default_agent\" do opencode.json.\n\n" +
			"O clone herda o modo de dados da origem: clonar um perfil isolado dá um\n" +
			"perfil isolado, com as credenciais da origem copiadas mas sem o\n" +
			"histórico dela. Use --isolate-data ou --share-data para decidir na hora.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.validate(); err != nil {
				return err
			}
			src, dst := args[0], args[1]

			dir, err := env.Store.Clone(src, dst)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "perfil %q clonado de %q em %s\n", dst, src, dir)

			// Os marcadores viajam na cópia, então o clone de um perfil isolado
			// ou estrito já chega aqui assim. As flags existem para decidir
			// diferente da origem.
			srcData, err := credentialSource(env.Store, src)
			if err != nil {
				return err
			}
			lines, err := opts.apply(env.Store, dst, srcData)
			if err != nil {
				return err
			}
			printLines(out, "  ", lines)
			return nil
		},
	}
	addProfileOptsFlags(cmd, &opts, true)
	return cmd
}

func newCurrentCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "current",
		Short:             "Mostra o último perfil usado",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			name, err := env.Store.Current()
			if err != nil {
				return err
			}
			if name == "" {
				return fmt.Errorf("nenhum perfil usado ainda")
			}
			fmt.Fprintln(cmd.OutOrStdout(), name)
			return nil
		},
	}
}

func newPathCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "path <perfil>",
		Short:             "Mostra o caminho absoluto de um perfil",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), dir)
			return nil
		},
	}
}
