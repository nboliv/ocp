package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

// newKindCmd monta "ocp <tipo> <perfil>" (listagem) com o subcomando
// "ocp <tipo> rm <perfil> <nome>..." pendurado nele.
//
// O comando inteiro sai do spec do tipo (profile) e dos rótulos (text.go): um
// tipo novo em profile.AllKinds ganha "ocp <tipo>" e "ocp <tipo> rm" sem que
// nada seja escrito aqui.
func newKindCmd(env *cmdutil.Env, k profile.Kind) *cobra.Command {
	t := textFor(k)

	var asJSON bool

	cmd := &cobra.Command{
		Use:               k.CLIName() + " <perfil>",
		Short:             "Lista " + t.the() + " de um perfil",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			entries, err := profile.List(dir, k)
			if err != nil {
				return err
			}

			if asJSON {
				// Slice não-nil: um perfil vazio serializa como [], não null.
				rows := make([]entryJSON, 0, len(entries))
				for _, e := range entries {
					rows = append(rows, entryJSON{
						Name:        e.Name,
						Description: e.Description,
						Path:        e.Path,
					})
				}
				return writeJSON(cmd.OutOrStdout(), rows)
			}

			if len(entries) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "%s %s em %s\n", t.none(), t.singular, dir)
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			for _, e := range entries {
				fmt.Fprintf(w, "%s\t%s\n", e.Name, detail(e, dir))
			}
			return w.Flush()
		},
	}

	addJSONFlag(cmd, &asJSON)
	cmd.AddCommand(newKindRemoveCmd(env, k))
	return cmd
}

// newKindRemoveCmd monta "ocp <tipo> rm <perfil> <nome>...".
func newKindRemoveCmd(env *cmdutil.Env, k profile.Kind) *cobra.Command {
	t := textFor(k)

	return &cobra.Command{
		Use:     "rm <perfil> <nome>...",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove " + t.the() + " de um perfil",
		Long: fmt.Sprintf(
			"Remove %s de um perfil pelo nome do frontmatter ou pelo nome do arquivo.\n"+
				"%s %s é %s se algum dos nomes não existir.",
			t.the(), capitalize(t.none()), t.singular, t.agree("removid")),
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: completeKindRemove(env, k),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			removed, err := profile.Remove(dir, k, args[1:])
			if err != nil {
				// O domínio devolve quais nomes faltaram; a frase é daqui.
				return describe(err)
			}
			for _, path := range removed {
				fmt.Fprintf(cmd.OutOrStdout(), "removido %s\n", path)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s %s de %q\n",
				t.n(len(removed)), t.agree("removid"), args[0])
			return nil
		},
	}
}

// completeKindRemove completa o perfil no primeiro argumento e os nomes dos
// itens daquele perfil nos seguintes.
func completeKindRemove(env *cmdutil.Env, k profile.Kind) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return cmdutil.ProfileNames(toComplete), cobra.ShellCompDirectiveNoFileComp
		}
		dir, err := env.Store.Resolve(args[0])
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		entries, err := profile.List(dir, k)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		chosen := make(map[string]bool, len(args)-1)
		for _, a := range args[1:] {
			chosen[a] = true
		}
		var out []string
		for _, e := range entries {
			if !chosen[e.Name] && strings.HasPrefix(e.Name, toComplete) {
				out = append(out, e.Name)
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

// detail é a segunda coluna da listagem: a description quando existe. Plugins
// não têm frontmatter, então mostram o caminho relativo do arquivo.
func detail(e profile.Entry, profileDir string) string {
	if e.Kind == profile.KindSkill && !e.HasManifest {
		return "(sem " + profile.SkillFile + ")"
	}
	if e.Description != "" {
		return e.Description
	}
	if e.Kind == profile.KindPlugin {
		if rel, err := filepath.Rel(profileDir, e.Path); err == nil {
			return rel
		}
		return e.Path
	}
	return "(sem description)"
}
