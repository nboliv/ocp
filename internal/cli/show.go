package cli

import (
	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

func newShowCmd(env *Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show <profile>",
		Short: "Show a profile's details",
		Long: "Gathers on one screen what is scattered across the other commands:\n" +
			"where the profile lives, whether it shares or isolates its data, whether\n" +
			"it runs in strict mode, which agent is the default and how many items of\n" +
			"each kind it has.",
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

// defaultAgent reads the "default_agent" from the profile's opencode.json.
func defaultAgent(profileDir string) (string, error) {
	cfg, err := profile.LoadConfig(profileDir)
	if err != nil {
		return "", err
	}
	if cfg == nil {
		return "(no " + profile.ConfigFile + ")", nil
	}
	if v, ok := cfg["default_agent"].(string); ok && v != "" {
		return v, nil
	}
	return "(not set)", nil
}
