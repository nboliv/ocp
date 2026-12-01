package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/xdg"
)

func newActivateCmd(env *Env) *cobra.Command {
	var asJSON, asShell bool
	cmd := &cobra.Command{
		Use:                "activate [--] <command> [args...]",
		Short:              "Run a command with the effective profile",
		Args:               cobra.MinimumNArgs(1),
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// DisableFlagParsing is what lets the wrapped command's flags pass
			// through untouched, but it also means cobra never parses ocp's
			// own. Consume the leading ones by hand; the first argument that
			// is not one of them starts the command.
		flags:
			for len(args) > 0 {
				switch args[0] {
				case "-h", "--help":
					return cmd.Help()
				case "--json":
					asJSON = true
				case "--shell":
					asShell = true
				default:
					break flags
				}
				args = args[1:]
			}
			if asJSON || asShell {
				if len(args) != 0 {
					return fmt.Errorf("--json and --shell cannot be used with a command")
				}
				return writeActivation(cmd.OutOrStdout(), env, asJSON, asShell)
			}
			if len(args) == 0 {
				return fmt.Errorf("give the command to run")
			}
			if args[0] == "--" {
				args = args[1:]
			}
			if len(args) == 0 {
				return fmt.Errorf("give the command to run")
			}

			sel, err := env.Store.Select(env.Cwd())
			if err != nil {
				return err
			}
			if sel.Name == "" || !env.Store.Exists(sel.Name) {
				return fmt.Errorf("no active profile; bind one with: ocp bind <profile>")
			}
			dir, err := env.Store.Resolve(sel.Name)
			if err != nil {
				return err
			}
			bin, err := exec.LookPath(args[0])
			if err != nil {
				return fmt.Errorf("command %q not found on PATH: %w", args[0], err)
			}
			envVars, err := launch.Environ(env.Store, sel.Name, dir, env.RealHome(), launch.OptionsFromEnv())
			if err != nil {
				return err
			}
			return env.Launcher.Launch(bin, args[1:], envVars)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output, for scripts")
	cmd.Flags().BoolVar(&asShell, "shell", false, "print shell exports")
	return cmd
}

type activation struct {
	Profile string `json:"profile"`
	Config  string `json:"config_dir"`
	Home    string `json:"home,omitempty"`
	Strict  bool   `json:"strict"`
	Shared  bool   `json:"shared"`
}

func resolveActivation(env *Env) (activation, []string, error) {
	sel, err := env.Store.Select(env.Cwd())
	if err != nil {
		return activation{}, nil, err
	}
	if sel.Name == "" {
		return activation{}, nil, fmt.Errorf("no active profile; bind one with: ocp bind <profile>")
	}
	dir, err := env.Store.Resolve(sel.Name)
	if err != nil {
		return activation{}, nil, err
	}
	opts := launch.OptionsFromEnv()
	vars, err := launch.Environ(env.Store, sel.Name, dir, env.RealHome(), opts)
	if err != nil {
		return activation{}, nil, err
	}
	a := activation{Profile: sel.Name, Config: dir, Strict: opts.StrictFor(env.Store, sel.Name), Shared: opts.Shared}
	for _, v := range vars {
		if len(v) > 5 && v[:5] == "HOME=" {
			a.Home = v[5:]
		}
	}
	return a, vars, nil
}

func writeActivation(w io.Writer, env *Env, asJSON, asShell bool) error {
	a, vars, err := resolveActivation(env)
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(w).Encode(a)
	}
	for _, v := range changedEnv(vars) {
		key, value, _ := splitEnv(v)
		fmt.Fprintf(w, "export %s=%s\n", key, shellQuote(value))
	}
	// An export cannot take a variable away, and the isolated launcher needs
	// the inherited value gone: left in place it would add a global
	// configuration directory to the profile. Shared mode exports it above.
	if _, defined := os.LookupEnv(profile.EnvConfigDir); defined && !a.Shared {
		fmt.Fprintf(w, "unset %s\n", profile.EnvConfigDir)
	}
	for _, v := range profile.StrictEnv {
		if _, defined := os.LookupEnv(v.Key); defined && xdg.Lookup(vars, v.Key) == "" {
			fmt.Fprintf(w, "unset %s\n", v.Key)
		}
	}
	return nil
}

// changedEnv keeps the variables ocp actually changed, with exportable names.
// Printing the whole environment would copy the caller's secrets wherever the
// output is captured, and a name the shell cannot export (an exported bash
// function arrives as BASH_FUNC_name%%) would make the launcher's `set -eu`
// abort before the command starts.
func changedEnv(vars []string) []string {
	current := make(map[string]string, len(vars))
	for _, v := range os.Environ() {
		if key, value, ok := splitEnv(v); ok {
			current[key] = value
		}
	}
	var out []string
	for _, v := range vars {
		key, value, ok := splitEnv(v)
		if !ok || !validEnvName(key) {
			continue
		}
		if old, seen := current[key]; seen && old == value {
			continue
		}
		out = append(out, v)
	}
	return out
}

func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// shellQuote emits one POSIX single-quoted word. The launcher evals this
// output, so a double-quoted value would let `$`, backticks and `\` expand.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func splitEnv(v string) (string, string, bool) {
	for i := 0; i < len(v); i++ {
		if v[i] == '=' {
			return v[:i], v[i+1:], true
		}
	}
	return "", "", false
}
