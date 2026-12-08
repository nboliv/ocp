package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

func newImportCmd(env *Env) *cobra.Command {
	var (
		from string
		opts profileOpts
	)

	cmd := &cobra.Command{
		Use:   "import [profile]",
		Short: "Create a profile from OpenCode's global configuration",
		Long: "Copies OpenCode's global configuration (~/.config/opencode, or the\n" +
			"directory given by --from) into a new profile.\n\n" +
			"node_modules and .git are skipped: OpenCode reinstalls the plugins'\n" +
			"dependencies by itself, and copying them costs several MB per profile.\n\n" +
			"With --isolate-data the profile also gets credentials, sessions and a\n" +
			"history of its own, inheriting the login already in the real home.\n\n" +
			"With no profile and a terminal, it asks the name, the source and the\n" +
			"options.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.validate(); err != nil {
				return err
			}
			name := first(args)
			if name == "" {
				if !interactive(cmd.InOrStdin(), cmd.OutOrStdout()) {
					return fmt.Errorf("give the profile name — e.g.: ocp import backend")
				}
				defFrom := from
				if defFrom == "" {
					defFrom, _ = profile.DefaultConfigDir()
				}
				a, err := askCreateForm(cmd.InOrStdin(), cmd.OutOrStdout(),
					createAnswers{source: defFrom, isolate: opts.isolateData, strict: opts.strict, engine: opts.engine}, true)
				if err != nil {
					return err
				}
				name, from = a.name, a.source
				opts.isolateData, opts.strict, opts.engine = a.isolate, a.strict, a.engine
			}
			src := from
			if src == "" {
				var err error
				if src, err = profile.DefaultConfigDir(); err != nil {
					return err
				}
			}
			resolved, cleanup, err := importSource(src)
			if err != nil {
				return err
			}
			defer cleanup()
			if strings.HasPrefix(src, "gh:") || strings.HasPrefix(src, "https://") || strings.HasSuffix(src, ".tar.gz") {
				if err := profile.ValidateImportedProfile(resolved); err != nil {
					return err
				}
			}
			dir, skipped, err := env.Store.Import(name, resolved)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "profile %q imported from %s into %s\n", name, src, dir)
			if len(skipped) > 0 {
				fmt.Fprintf(out, "skipped: %s\n", strings.Join(skipped, ", "))
			}

			// Importing is copying what already exists: the real home's
			// credentials come along, or else the imported profile would open
			// logged out.
			srcData, err := profile.DefaultDataHome()
			if err != nil {
				return err
			}
			lines, err := opts.apply(env.Store, name, srcData)
			if err != nil {
				return err
			}
			printLines(out, "", lines)

			fmt.Fprintf(out, "\nopen it with: ocp open %s\n", name)
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "",
		"source directory, .tar.gz, HTTPS URL, or gh:org/repo/path[@ref]")
	addProfileOptsFlags(cmd, &opts, false)
	return cmd
}

func newExportCmd(env *Env) *cobra.Command {
	var output string
	var asJSON bool
	cmd := &cobra.Command{Use: "export <profile>", Short: "Export a profile as a tar.gz archive", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if output == "" {
			output = args[0] + ".tar.gz"
		}
		f, err := os.Create(output)
		if err != nil {
			return err
		}
		err = env.Store.Export(args[0], f)
		cerr := f.Close()
		if err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		info, err := os.Stat(output)
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"path": output, "bytes": info.Size()})
		}
		fmt.Fprintf(cmd.OutOrStdout(), "profile %q exported to %s (%d bytes)\n", args[0], output, info.Size())
		return nil
	}}
	cmd.Flags().StringVarP(&output, "output", "o", "", "output archive path")
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func importSource(src string) (string, func(), error) {
	if info, err := os.Stat(src); err == nil && info.IsDir() {
		return src, func() {}, nil
	}
	if info, err := os.Stat(src); err == nil && !info.IsDir() {
		if !strings.HasSuffix(src, ".tar.gz") {
			return "", func() {}, fmt.Errorf("%s is not a .tar.gz archive", src)
		}
		return unpackImport(src)
	}
	if strings.HasPrefix(src, "https://") {
		r, err := http.Get(src)
		if err != nil {
			return "", func() {}, err
		}
		defer r.Body.Close()
		if r.StatusCode/100 != 2 {
			return "", func() {}, fmt.Errorf("download failed: %s", r.Status)
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return "", func() {}, err
		}
		return unpackImportReader(bytes.NewReader(b))
	}
	if strings.HasPrefix(src, "http://") {
		return "", func() {}, fmt.Errorf("only HTTPS import URLs are supported")
	}
	if strings.HasPrefix(src, "gh:") {
		return cloneGitSource(strings.TrimPrefix(src, "gh:"))
	}
	return "", func() {}, fmt.Errorf("source %q not found", src)
}

func unpackImport(path string) (string, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return "", func() {}, err
	}
	defer f.Close()
	return unpackImportReader(f)
}
func unpackImportReader(r io.Reader) (string, func(), error) {
	dir, err := os.MkdirTemp("", "ocp-import-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	if err = profile.ExtractTarGz(r, dir); err != nil {
		cleanup()
		return "", func() {}, err
	}
	if err = profile.ValidateImportedProfile(dir); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return dir, cleanup, nil
}

func cloneGitSource(spec string) (string, func(), error) {
	parts := strings.Split(spec, "/")
	if len(parts) < 2 {
		return "", func() {}, fmt.Errorf("invalid gh source %q", spec)
	}
	ref := ""
	if i := strings.LastIndex(parts[len(parts)-1], "@"); i > 0 {
		ref = parts[len(parts)-1][i+1:]
		parts[len(parts)-1] = parts[len(parts)-1][:i]
	}
	path := ""
	if len(parts) > 2 {
		path = filepath.Join(parts[2:]...)
	}
	root, err := os.MkdirTemp("", "ocp-git-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(root) }
	args := []string{"clone", "--depth", "1"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, "https://github.com/"+parts[0]+"/"+parts[1], root)
	if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("git clone: %w: %s", err, out)
	}
	if path != "" {
		root = filepath.Join(root, path)
	}
	if err := profile.ValidateImportedProfile(root); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return root, cleanup, nil
}

func newRemoveCmd(env *Env) *cobra.Command {
	var force, dryRun bool

	cmd := &cobra.Command{
		Use:     "rm <profile>...",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove whole profiles",
		Long: "Deletes the profile directory and the shadow HOME used to isolate it.\n" +
			"Profiles with isolated data also lose the credentials, the sessions and\n" +
			"the history — which exist only there. It asks for confirmation, unless\n" +
			"-f is passed.\n\n" +
			"Use --dry-run to see what would be deleted without deleting anything — it\n" +
			"is the way to check from a script, where there is no interactive\n" +
			"confirmation.",
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: CompleteProfiles(-1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Resolve everything before deleting anything.
			targets := make([]string, 0, len(args))
			for _, name := range args {
				dir, err := env.Store.Resolve(name)
				if err != nil {
					return err
				}
				targets = append(targets, dir)
				// The isolated data is a profile's only irreplaceable content,
				// so it shows up in the confirmation spelled out.
				if env.Store.DataIsolated(name) {
					targets = append(targets, env.Store.DataPath(name)+
						"  (the profile's credentials, sessions and history)")
				}
			}

			op := destructive{
				Targets: targets,
				DryRun:  dryRun,
				Force:   force,
				Header: func(_ int, hypothetical bool) string {
					if hypothetical {
						return "would be deleted:"
					}
					return "the following will be deleted:"
				},
			}
			ok, err := op.confirm(cmd)
			if err != nil || !ok {
				return err
			}

			out := cmd.OutOrStdout()
			for _, name := range args {
				dir, err := env.Store.Delete(name)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "profile %q removed (%s)\n", name, dir)
			}
			return nil
		},
	}
	addDestructiveFlags(cmd, &force, &dryRun)
	return cmd
}

func newClearCmd(env *Env) *cobra.Command {
	var (
		force    bool
		dryRun   bool
		selected []string
	)

	cmd := &cobra.Command{
		Use:   "clear <profile>",
		Short: "Remove a profile's configuration, keeping the profile",
		Long: "Deletes the profile's agents, skills, commands and plugins, preserving\n" +
			"the directory and the opencode.json. Use --only to limit it to some\n" +
			"kinds:\n\n" +
			"  ocp clear backend --only skills,plugins\n\n" +
			"To delete the whole profile, use \"ocp rm\".",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: CompleteProfiles(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := env.Store.Resolve(args[0])
			if err != nil {
				return err
			}
			kinds, err := parseKinds(selected)
			if err != nil {
				return err
			}

			// Show what will be deleted before asking.
			var doomed []profile.Entry
			for _, k := range kinds {
				entries, err := profile.List(dir, k)
				if err != nil {
					return err
				}
				doomed = append(doomed, entries...)
			}

			out := cmd.OutOrStdout()
			if len(doomed) == 0 {
				fmt.Fprintf(out, "nothing to remove in %s\n", dir)
				return nil
			}
			targets := make([]string, 0, len(doomed))
			for _, e := range doomed {
				targets = append(targets, e.Path)
			}
			op := destructive{
				Targets: targets,
				DryRun:  dryRun,
				Force:   force,
				Header: func(n int, hypothetical bool) string {
					verb := "will be deleted"
					if hypothetical {
						verb = "would be deleted"
					}
					return fmt.Sprintf("%d %s from %q %s:", n,
						pluralize(n, "item", "items"), args[0], verb)
				},
			}
			ok, err := op.confirm(cmd)
			if err != nil || !ok {
				return err
			}

			removed, err := profile.Clear(dir, kinds...)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%d %s removed from %q\n", len(removed),
				pluralize(len(removed), "item", "items"), args[0])
			return nil
		},
	}
	addDestructiveFlags(cmd, &force, &dryRun)
	cmd.Flags().StringSliceVar(&selected, "only", nil,
		"limit it to the given kinds: agents, skills, commands, plugins")
	return cmd
}

// parseKinds converts the --only list into Kinds; empty means all of them.
func parseKinds(values []string) ([]profile.Kind, error) {
	if len(values) == 0 {
		return profile.AllKinds, nil
	}
	seen := make(map[profile.Kind]bool, len(values))
	var kinds []profile.Kind
	for _, v := range values {
		k, err := profile.ParseKind(v)
		if err != nil {
			return nil, err
		}
		if !seen[k] {
			seen[k] = true
			kinds = append(kinds, k)
		}
	}
	return kinds, nil
}
