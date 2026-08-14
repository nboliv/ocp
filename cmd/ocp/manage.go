package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

func newImportCmd(env *cmdutil.Env) *cobra.Command {
	var (
		from    string
		isolate bool
		strict  bool
	)

	cmd := &cobra.Command{
		Use:   "import <perfil>",
		Short: "Cria um perfil a partir da configuração global do OpenCode",
		Long: "Copia a configuração global do OpenCode (~/.config/opencode, ou o\n" +
			"diretório indicado por --from) para um novo perfil.\n\n" +
			"node_modules e .git são ignorados: o OpenCode reinstala as dependências\n" +
			"dos plugins sozinho, e copiá-las custa vários MB por perfil.\n\n" +
			"Com --isolate-data o perfil também ganha credenciais, sessões e histórico\n" +
			"próprios, herdando o login que já está no home real.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			src := from
			if src == "" {
				var err error
				if src, err = profile.DefaultConfigDir(); err != nil {
					return err
				}
			}
			dir, skipped, err := env.Store.Import(args[0], src)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "perfil %q importado de %s para %s\n", args[0], src, dir)
			if len(skipped) > 0 {
				fmt.Fprintf(out, "ignorado: %s\n", strings.Join(skipped, ", "))
			}

			if isolate {
				// Importar é copiar o que já existe: as credenciais do home real
				// vêm junto, senão o perfil importado abriria deslogado.
				srcData, err := profile.DefaultDataHome()
				if err != nil {
					return err
				}
				lines, err := isolateData(env.Store, args[0], srcData)
				if err != nil {
					return err
				}
				for _, l := range lines {
					fmt.Fprintf(out, "%s\n", l)
				}
			}
			if strict {
				lines, err := strictLines(env.Store, args[0], true)
				if err != nil {
					return err
				}
				for _, l := range lines {
					fmt.Fprintf(out, "%s\n", l)
				}
			}
			fmt.Fprintf(out, "\nabra com: ocp %s\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "",
		"diretório de origem (padrão: a configuração global do OpenCode)")
	cmd.Flags().BoolVar(&isolate, "isolate-data", false, dataFlagHelp)
	cmd.Flags().BoolVar(&strict, "strict", false, strictFlagHelp)
	return cmd
}

func newRemoveCmd(env *cmdutil.Env) *cobra.Command {
	var force, dryRun bool

	cmd := &cobra.Command{
		Use:     "rm <perfil>...",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove perfis inteiros",
		Long: "Apaga o diretório do perfil e o HOME sombra usado para isolá-lo.\n" +
			"Perfis com dados isolados perdem junto as credenciais, as sessões e o\n" +
			"histórico — que só existem ali. Pede confirmação, a menos que -f seja\n" +
			"passado.\n\n" +
			"Use --dry-run para ver o que seria apagado sem apagar nada — é a forma\n" +
			"de conferir em script, onde não há confirmação interativa.",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(-1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Resolve tudo antes de apagar qualquer coisa.
			targets := make([]string, 0, len(args))
			for _, name := range args {
				dir, err := env.Store.Resolve(name)
				if err != nil {
					return err
				}
				targets = append(targets, dir)
				// Os dados isolados são o único conteúdo insubstituível de um
				// perfil, então aparecem na confirmação com todas as letras.
				if env.Store.DataIsolated(name) {
					targets = append(targets, env.Store.DataPath(name)+
						"  (credenciais, sessões e histórico do perfil)")
				}
			}

			out := cmd.OutOrStdout()
			if dryRun {
				fmt.Fprintln(out, "seria apagado:")
				for _, t := range targets {
					fmt.Fprintf(out, "  %s\n", t)
				}
				fmt.Fprintln(out, "nada foi apagado (--dry-run)")
				return nil
			}
			if !force {
				fmt.Fprintln(out, "o seguinte será apagado:")
				for _, t := range targets {
					fmt.Fprintf(out, "  %s\n", t)
				}
				ok, err := confirm(cmd.InOrStdin(), out, "apagar?")
				if err != nil {
					return err
				}
				if !ok {
					fmt.Fprintln(out, "cancelado")
					return nil
				}
			}

			for _, name := range args {
				dir, err := env.Store.Delete(name)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "perfil %q removido (%s)\n", name, dir)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "não pedir confirmação")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "mostra o que seria apagado, sem apagar")
	return cmd
}

func newClearCmd(env *cmdutil.Env) *cobra.Command {
	var (
		force    bool
		dryRun   bool
		selected []string
	)

	cmd := &cobra.Command{
		Use:   "clear <perfil>",
		Short: "Remove as configurações de um perfil, mantendo o perfil",
		Long: "Apaga agentes, skills, comandos e plugins do perfil, preservando o\n" +
			"diretório e o opencode.json. Use --only para limitar a alguns tipos:\n\n" +
			"  ocp clear backend --only skills,plugins\n\n" +
			"Para apagar o perfil inteiro, use \"ocp rm\".",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			kinds, err := parseKinds(selected)
			if err != nil {
				return err
			}

			// Mostra o que será apagado antes de perguntar.
			var doomed []profile.Entry
			for _, k := range kinds {
				entries, err := profile.List(dir, k)
				if err != nil {
					return err
				}
				doomed = append(doomed, entries...)
			}

			out := cmd.OutOrStdout()
			if len(doomed) == 0 {
				fmt.Fprintf(out, "nada a remover em %s\n", dir)
				return nil
			}
			if dryRun {
				fmt.Fprintf(out, "%d %s de %q %s apagad%s:\n", len(doomed),
					pluralize(len(doomed), "item", "itens"), args[0],
					pluralize(len(doomed), "seria", "seriam"), pluralize(len(doomed), "o", "os"))
				for _, e := range doomed {
					fmt.Fprintf(out, "  %s\n", e.Path)
				}
				fmt.Fprintln(out, "nada foi apagado (--dry-run)")
				return nil
			}
			if !force {
				fmt.Fprintf(out, "%d %s de %q %s apagad%s:\n", len(doomed),
					pluralize(len(doomed), "item", "itens"), args[0],
					pluralize(len(doomed), "será", "serão"), pluralize(len(doomed), "o", "os"))
				for _, e := range doomed {
					fmt.Fprintf(out, "  %s\n", e.Path)
				}
				ok, err := confirm(cmd.InOrStdin(), out, "apagar?")
				if err != nil {
					return err
				}
				if !ok {
					fmt.Fprintln(out, "cancelado")
					return nil
				}
			}

			removed, err := profile.Clear(dir, kinds...)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%d %s removid%s de %q\n", len(removed),
				pluralize(len(removed), "item", "itens"),
				pluralize(len(removed), "o", "os"), args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&force, "force", "f", false, "não pedir confirmação")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "mostra o que seria apagado, sem apagar")
	cmd.Flags().StringSliceVar(&selected, "only", nil,
		"limita aos tipos indicados: agents, skills, commands, plugins")
	return cmd
}

// parseKinds converte a lista de --only em Kinds; vazio significa todos.
func parseKinds(values []string) ([]profile.Kind, error) {
	if len(values) == 0 {
		return profile.AllKinds, nil
	}
	seen := make(map[profile.Kind]bool, len(values))
	var kinds []profile.Kind
	for _, v := range values {
		k, err := profile.ParseKind(v)
		if err != nil {
			return nil, err
		}
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	return kinds, nil
}

// confirm faz uma pergunta sim/não. Qualquer coisa diferente de "s"/"y"/"sim"
// conta como não.
func confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [s/N]: ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "s", "sim", "y", "yes":
		return true, nil
	}
	return false, nil
}
