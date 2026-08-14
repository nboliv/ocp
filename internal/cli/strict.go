package cli

import (
	"fmt"

	"github.com/nboliv/ocp/internal/profile"
)

// strictFlagHelp is the help text of the flag that turns strict mode on. It
// shows up in "ocp new", "ocp import" and "ocp clone", so it is worth having
// only one.
const strictFlagHelp = "ignore the skills and configuration opencode would " +
	"find walking up from the working directory (.claude, .agents and .opencode)"

// strictLines turns a freshly created profile's strict mode on or off and
// returns what to print to the user.
//
// Turning it on has a cost that has to show: the skills the profile may have in
// .agents (installed with "npx skills") stop loading along with the external
// ones, because the OpenCode key that ignores them does not tell the sources
// apart.
func strictLines(store *profile.Store, name string, on bool) ([]string, error) {
	if err := store.SetStrict(name, on); err != nil {
		return nil, err
	}
	if !on {
		return nil, nil
	}
	lines := []string{"strict mode on (marker " + profile.StrictMarker + ")"}

	entries, err := profile.ListAgentSkills(store.Path(name))
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		lines = append(lines, fmt.Sprintf(
			"warning: %s in .agents/skills stop loading in this mode",
			count(len(entries), "skill", "skills")))
	}
	return lines, nil
}
