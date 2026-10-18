package cli

// Profile options at creation time.
//
// "ocp new", "ocp import" and "ocp clone" create a profile in three different
// ways, but they end the same: turning data isolation and strict mode on (or
// not), and telling the user what was done. Before, each command had its own
// copy of that ending — and only the clone validated the flags that contradict
// each other, because only it had both forms.
//
// What really varies stays with the command: where to inherit the credentials
// from, and whether the negative forms make sense. They only do in the clone,
// which is the only one with a source to contradict.

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// profileOpts are the decisions a creation command makes about the profile.
type profileOpts struct {
	isolateData bool
	shareData   bool
	strict      bool
	noStrict    bool
	engine      string
}

// addProfileOptsFlags hangs the profile option flags. negatives enables the
// forms that contradict the source, which only the clone has.
func addProfileOptsFlags(cmd *cobra.Command, o *profileOpts, negatives bool) {
	cmd.Flags().BoolVar(&o.isolateData, "isolate-data", false, dataFlagHelp)
	cmd.Flags().BoolVar(&o.strict, "strict", false, strictFlagHelp)
	cmd.Flags().StringVar(&o.engine, "engine", "", "OpenCode engine: v1 or v2 (default: detected from the binary)")
	if !negatives {
		return
	}
	cmd.Flags().BoolVar(&o.shareData, "share-data", false,
		"force the clone to share the data, even if the source isolates it")
	cmd.Flags().BoolVar(&o.noStrict, "no-strict", false,
		"force the clone not to use strict mode, even if the source does")
}

// validate rejects the combinations that contradict each other.
func (o profileOpts) validate() error {
	if o.engine != "" && !profile.ValidEngine(o.engine) {
		return fmt.Errorf("invalid --engine %q (use %s or %s)", o.engine, profile.EngineV1, profile.EngineV2)
	}
	if o.isolateData && o.shareData {
		return fmt.Errorf("--isolate-data and --share-data contradict each other")
	}
	if o.strict && o.noStrict {
		return fmt.Errorf("--strict and --no-strict contradict each other")
	}
	return nil
}

// apply applies the options to the freshly created profile and returns the
// lines to print.
//
// credSrc is the XDG_DATA_HOME root to inherit the credentials from, or "" to
// inherit none — a profile created from scratch has nowhere to inherit from.
//
// The profile may arrive here already marked: the markers are files inside the
// profile, so clone and import copy them along with the rest. When that
// happens, the mark counts as if the option had been asked for — it is what the
// source decided.
func (o profileOpts) apply(store *profile.Store, name, credSrc string) ([]string, error) {
	var lines []string
	if o.engine != "" {
		if err := store.SetEngine(name, o.engine); err != nil {
			return nil, err
		}
		lines = append(lines, "engine "+o.engine)
	}

	switch {
	case o.shareData:
		if err := store.SetDataIsolated(name, false); err != nil {
			return nil, err
		}
		lines = append(lines, "data shared with the real home")
	case o.isolateData || store.DataIsolated(name):
		isolated, err := isolateData(store, name, credSrc)
		if err != nil {
			return nil, err
		}
		lines = append(lines, isolated...)
	}

	switch {
	case o.noStrict:
		if err := store.SetStrict(name, false); err != nil {
			return nil, err
		}
		lines = append(lines, "strict mode off")
	case o.strict:
		strict, err := strictLines(store, name, true)
		if err != nil {
			return nil, err
		}
		lines = append(lines, strict...)
	}
	return lines, nil
}

// printLines writes the result of apply.
//
// The indent belongs to the command: "ocp new" and "ocp clone" are already
// listing what they created, and these lines join that list; "ocp import"
// writes them on their own.
func printLines(out io.Writer, indent string, lines []string) {
	for _, l := range lines {
		fmt.Fprintf(out, "%s%s\n", indent, l)
	}
}
