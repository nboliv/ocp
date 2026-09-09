package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

type orphanJSON struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}

func newCleanupCmd(env *Env) *cobra.Command {
	var force, dryRun, jsonOut bool
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Delete orphaned shadow HOMEs and profile data",
		RunE: func(cmd *cobra.Command, _ []string) error {
			orphans, err := env.Store.Orphans()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(orphans) == 0 {
				if jsonOut {
					return writeJSON(out, []orphanJSON{})
				}
				fmt.Fprintln(out, "nothing to clean")
				return nil
			}
			targets := make([]string, 0, len(orphans))
			rows := make([]orphanJSON, 0, len(orphans))
			for _, target := range orphans {
				kind := "shadow HOME — only symlinks"
				jsonKind := "home"
				if filepath.Base(filepath.Dir(target)) == ".data" {
					kind = "credentials, sessions and history"
					jsonKind = "data"
				}
				targets = append(targets, target+"  ("+kind+")")
				rows = append(rows, orphanJSON{Path: target, Kind: jsonKind})
			}
			op := destructive{
				Targets: targets, DryRun: dryRun, Force: force,
				JSON: func() any {
					if jsonOut {
						return rows
					}
					return nil
				}(),
				Header: func(_ int, hypothetical bool) string {
					if hypothetical {
						return "the following orphaned directories would be deleted:"
					}
					return "the following orphaned directories will be deleted:"
				},
			}
			ok, err := op.confirm(cmd)
			if err != nil || !ok {
				return err
			}
			for _, target := range orphans {
				if err := os.RemoveAll(target); err != nil {
					return err
				}
			}
			fmt.Fprintf(out, "%d orphaned directories deleted\n", len(orphans))
			return nil
		},
	}
	addDestructiveFlags(cmd, &force, &dryRun)
	addJSONFlag(cmd, &jsonOut)
	return cmd
}
