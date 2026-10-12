package cli

import (
	"fmt"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// strictFlagHelp is the help text of the flag that turns strict mode on. It
// shows up in "ocp new", "ocp import" and "ocp clone", so it is worth having
// only one.
const strictFlagHelp = "ignore project configuration found from the working directory; V1 also suppresses external skills"

// strictLines turns a freshly created profile's strict mode on or off and
// returns what to print to the user.
//
// In V1, turning strict mode on also hides the profile's .agents skills because
// the OpenCode key does not distinguish their source from external ones.
func strictLines(store *profile.Store, name string, on bool) ([]string, error) {
	if err := store.SetStrict(name, on); err != nil {
		return nil, err
	}
	if !on {
		return nil, nil
	}
	lines := []string{"strict mode on (marker " + profile.StrictMarker + ")"}
	if launch.Engine(store, name) == profile.EngineV2 {
		return lines, nil
	}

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
