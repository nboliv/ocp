package cli

import (
	"fmt"
	"strings"

	"github.com/nboliv/ocp/internal/profile"
)

// dataFlagHelp is the help text of the flags that turn data isolation on. It
// shows up in "ocp new", "ocp import" and "ocp clone", so it is worth having
// only one.
const dataFlagHelp = "give the profile credentials, sessions and a history of " +
	"its own (the default is to share them with the real home)"

// isolateData turns a freshly created profile's data isolation on and, when
// srcData points at an XDG_DATA_HOME root, copies the credentials from there —
// so the new profile is born authenticated instead of demanding an immediate
// login.
//
// It returns the lines to print to the user, in order.
func isolateData(store *profile.Store, name, srcData string) ([]string, error) {
	if err := store.SetDataIsolated(name, true); err != nil {
		return nil, err
	}
	dataHome := store.DataPath(name)
	lines := []string{"data isolated in " + dataHome}

	if srcData != "" {
		copied, err := profile.SeedCredentials(dataHome, srcData)
		if err != nil {
			return nil, err
		}
		if len(copied) > 0 {
			lines = append(lines, fmt.Sprintf("credentials copied from %s: %s",
				srcData, strings.Join(copied, ", ")))
		}
	}
	if len(profile.CredentialsPresent(dataHome)) == 0 {
		lines = append(lines, fmt.Sprintf("no credentials yet — authenticate on the first run (ocp open %s)", name))
	}
	return lines, nil
}

// credentialSource returns the XDG_DATA_HOME root to inherit the credentials
// from when creating a profile out of src: src's own data, if it is isolated,
// or OpenCode's real data.
func credentialSource(store *profile.Store, src string) (string, error) {
	if src != "" && store.DataIsolated(src) {
		return store.DataPath(src), nil
	}
	return profile.DefaultDataHome()
}
