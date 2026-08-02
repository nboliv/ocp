package main

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

func newListCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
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
			if len(names) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(),
					"nenhum perfil em %s\ncrie um com: ocp new <perfil>\n", env.Store.Root)
				return nil
			}
			current, _ := env.Store.Current()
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
}

func newNewCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "new <perfil>",
		Short:             "Cria a estrutura de um novo perfil",
		Long:              "Cria <perfil> com opencode.json, agent/<perfil>.md, skills/ e plugin/.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Create(args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "perfil %q criado em %s\n", args[0], dir)
			fmt.Fprintf(out, "  %s/%s\n", dir, profile.ConfigFile)
			fmt.Fprintf(out, "  %s/%s/%s.md\n", dir, profile.AgentDir, args[0])
			fmt.Fprintf(out, "  %s/%s/\n", dir, profile.SkillsDir)
			fmt.Fprintf(out, "  %s/%s/\n", dir, profile.PluginDir)
			fmt.Fprintf(out, "\nabra com: ocp %s\n", args[0])
			return nil
		},
	}
}

func newCloneCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "clone <origem> <novo>",
		Short: "Copia um perfil inteiro para um novo nome",
		Long: "Copia <origem> para <novo>, renomeia agent/<origem>.md para\n" +
			"agent/<novo>.md, atualiza o \"name:\" do frontmatter e o\n" +
			"\"default_agent\" do opencode.json.",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Clone(args[0], args[1])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "perfil %q clonado de %q em %s\n", args[1], args[0], dir)
			return nil
		},
	}
}

func newAgentsCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "agents <perfil>",
		Short:             "Lista os agentes de um perfil",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			agents, err := profile.ListAgents(dir)
			if err != nil {
				return err
			}
			if len(agents) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(),
					"nenhum agente em %s/%s\n", dir, profile.AgentDir)
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, a := range agents {
				fmt.Fprintf(w, "%s\t%s\n", a.Name, describe(a.Description))
			}
			return w.Flush()
		},
	}
}

func newSkillsCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "skills <perfil>",
		Short:             "Lista as skills de um perfil",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			skills, err := profile.ListSkills(dir)
			if err != nil {
				return err
			}
			if len(skills) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(),
					"nenhuma skill em %s/%s\n", dir, profile.SkillsDir)
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, s := range skills {
				desc := describe(s.Description)
				if !s.HasManifest {
					desc = "(sem " + profile.SkillFile + ")"
				}
				fmt.Fprintf(w, "%s\t%s\n", s.Name, desc)
			}
			return w.Flush()
		},
	}
}

func newPluginsCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "plugins <perfil>",
		Short:             "Lista os plugins de um perfil",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			plugins, err := profile.ListPlugins(dir)
			if err != nil {
				return err
			}
			if len(plugins) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(),
					"nenhum plugin em %s/%s\n", dir, profile.PluginDir)
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, p := range plugins {
				fmt.Fprintf(w, "%s\t%s\n", p.Name, p.File)
			}
			return w.Flush()
		},
	}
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

func describe(s string) string {
	if s == "" {
		return "(sem description)"
	}
	return s
}
