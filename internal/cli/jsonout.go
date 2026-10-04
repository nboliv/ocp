package cli

// JSON output.
//
// Every read-only command accepts --json. The human-readable output is made for
// the eyes and changes whenever it gets better; the JSON is a contract with
// scripts, statuslines and the shell of whoever automates ocp. Keeping the two
// side by side spares anyone from re-parsing tables aligned with tabwriter.

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"
)

// writeJSON prints v indented and terminated by a newline.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// addJSONFlag hangs --json on the command.
func addJSONFlag(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "json", false, "JSON output, for scripts")
}

// profileRow is the serialized form of a profile in the list.
type profileRow struct {
	Name         string `json:"name"`
	Current      bool   `json:"current"`
	Strict       bool   `json:"strict"`
	DataIsolated bool   `json:"data_isolated"`
	Engine       string `json:"engine"`
}

// profileJSON is the serialized form of a profile in "ocp show".
type profileJSON struct {
	Name      string         `json:"name"`
	Current   bool           `json:"current"`
	Dir       string         `json:"dir"`
	ShadowDir string         `json:"shadow_home"`
	Strict    bool           `json:"strict"`
	Engine    string         `json:"engine"`
	Bin       string         `json:"bin,omitempty"`
	Data      dataJSON       `json:"data"`
	Agent     string         `json:"default_agent"`
	Counts    map[string]int `json:"counts"`
}

// dataJSON describes a profile's data mode.
type dataJSON struct {
	Isolated    bool     `json:"isolated"`
	Dir         string   `json:"dir"`
	Credentials []string `json:"credentials"`
}

// entryJSON is the serialized form of an agent, skill, command or plugin.
type entryJSON struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
}
