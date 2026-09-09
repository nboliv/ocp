package cli

// Removals that ask for confirmation.
//
// "ocp rm" and "ocp clear" delete different things, but follow the same
// protocol: show what is going away, exit without touching anything when it is
// --dry-run, ask when it is not --force, and only then delete. The protocol
// lives here so the two cannot drift apart — and so that the next removal is
// born with it ready.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// destructive is a removal about to happen.
type destructive struct {
	// Targets describe, one per line, what will be deleted.
	Targets []string
	// DryRun shows and does not delete; Force deletes without asking.
	DryRun bool
	Force  bool
	// Header builds the sentence introducing the list. hypothetical tells the
	// "would be deleted" of --dry-run from the "will be deleted" of the
	// confirmation.
	Header func(n int, hypothetical bool) string
	JSON   any
}

// confirm shows the targets and says whether the removal should go ahead. It
// returns false when nothing should be deleted — because it is a --dry-run, or
// because the user backed out.
func (d destructive) confirm(cmd *cobra.Command) (bool, error) {
	out := cmd.OutOrStdout()

	if d.DryRun {
		if d.JSON != nil {
			return false, writeJSON(out, d.JSON)
		}
		fmt.Fprintln(out, d.Header(len(d.Targets), true))
		d.list(out)
		fmt.Fprintln(out, "nothing was deleted (--dry-run)")
		return false, nil
	}
	if d.Force {
		return true, nil
	}

	fmt.Fprintln(out, d.Header(len(d.Targets), false))
	d.list(out)

	ok, err := askYesNo(cmd.InOrStdin(), out, "delete?")
	if err != nil {
		return false, err
	}
	if !ok {
		fmt.Fprintln(out, "cancelled")
	}
	return ok, nil
}

func (d destructive) list(w io.Writer) {
	for _, t := range d.Targets {
		fmt.Fprintf(w, "  %s\n", t)
	}
}

// addDestructiveFlags hangs the two flags every destructive command has.
func addDestructiveFlags(cmd *cobra.Command, force, dryRun *bool) {
	cmd.Flags().BoolVarP(force, "force", "f", false, "do not ask for confirmation")
	cmd.Flags().BoolVar(dryRun, "dry-run", false, "show what would be deleted, without deleting")
}

// askYesNo asks a yes/no question. Anything other than "y"/"yes" counts as no.
func askYesNo(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N]: ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}
