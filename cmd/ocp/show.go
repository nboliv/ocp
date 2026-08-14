package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

func newShowCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:   "show <perfil>",
		Short: "Mostra os detalhes de um perfil",
		Long: "Reúne em uma tela o que está espalhado pelos outros comandos: onde o\n" +
			"perfil mora, se ele compartilha ou isola os dados, qual é o agente\n" +
			"padrão e quanto de cada tipo ele tem.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: cmdutil.CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			dir, err := env.Store.Resolve(name)
			if err != nil {
				return err
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			row := func(label, value string) { fmt.Fprintf(w, "%s\t%s\n", label, value) }

			title := name
			if current, _ := env.Store.Current(); current == name {
				title += "  (perfil atual)"
			}
			row("perfil", title)
			row("diretório", dir)
			row("HOME sombra", shadowState(env.Store.HomePath(name)))

			for _, line := range dataRows(env.Store, name) {
				row(line.label, line.value)
			}

			agent, err := defaultAgent(dir)
			if err != nil {
				return err
			}
			row("agente padrão", agent)

			for _, k := range profile.AllKinds {
				entries, err := profile.List(dir, k)
				if err != nil {
					return err
				}
				_, plural := k.Label()
				row(plural, fmt.Sprintf("%d", len(entries)))
			}
			return w.Flush()
		},
	}
}

// showRow é um par rótulo/valor da tela do show.
type showRow struct{ label, value string }

// dataRows descreve o modo de dados do perfil: a linha principal e, quando o
// perfil é isolado, o que já existe de credencial lá dentro.
func dataRows(store *profile.Store, name string) []showRow {
	if !store.DataIsolated(name) {
		real, err := profile.DefaultDataHome()
		if err != nil {
			return []showRow{{"dados", "compartilhados com o home real"}}
		}
		return []showRow{{"dados", "compartilhados com o home real (" + real + ")"}}
	}

	dataHome := store.DataPath(name)
	rows := []showRow{{"dados", "isolados em " + dataHome}}
	if found := profile.CredentialsPresent(dataHome); len(found) > 0 {
		rows = append(rows, showRow{"credenciais", strings.Join(found, ", ")})
	} else {
		rows = append(rows, showRow{"credenciais", "nenhuma — autentique ao abrir o perfil"})
	}
	return rows
}

// shadowState descreve o HOME sombra. Ele não existir é normal: o sandbox é
// montado no primeiro launch e remontado a cada um.
func shadowState(dir string) string {
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return dir + "  (montado no primeiro uso)"
}

// defaultAgent lê o "default_agent" do opencode.json do perfil.
func defaultAgent(profileDir string) (string, error) {
	cfg, err := profile.LoadConfig(profileDir)
	if err != nil {
		return "", err
	}
	if cfg == nil {
		return "(sem " + profile.ConfigFile + ")", nil
	}
	if v, ok := cfg["default_agent"].(string); ok && v != "" {
		return v, nil
	}
	return "(não definido)", nil
}
