package cli

import (
	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

func newShowCmd(env *Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show <perfil>",
		Short: "Mostra os detalhes de um perfil",
		Long: "Reúne em uma tela o que está espalhado pelos outros comandos: onde o\n" +
			"perfil mora, se ele compartilha ou isola os dados, se roda em modo\n" +
			"estrito, qual é o agente padrão e quanto de cada tipo ele tem.",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := newShowView(env.Store, args[0])
			if err != nil {
				return err
			}
			return render(cmd, asJSON, v)
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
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
