package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const wrapperMarker = "# Installed by ocp; do not edit."

const wrapper = `#!/bin/sh
set -eu

real=${OCP_OPENCODE_REAL:-}
if [ -z "$real" ]; then
    printf '%s\n' 'OCP_OPENCODE_REAL is not configured' >&2
    exit 1
fi

if [ "${OCP_DISABLE:-}" = 1 ]; then
    exec "$real" "$@"
fi

eval "$(ocp activate --shell)"
exec "$real" "$@"
`

func newInstallCmd(env *Env) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install the transparent OpenCode launcher",
		Long: "Installs an opencode wrapper that applies the profile bound to the current project.\n\n" +
			"After installation, use `opencode` directly. The wrapper delegates to the\n" +
			"real binary after applying the OCP profile environment.",
		Example: `  ocp install
  ocp install --force`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return installWrapper(cmd, env, force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing OCP wrapper")
	return cmd
}

func installWrapper(cmd *cobra.Command, env *Env, force bool) error {
	home := env.RealHome()
	if home == "" {
		return errors.New("could not determine the home directory")
	}
	dir := filepath.Join(home, ".local", "bin")
	path := filepath.Join(dir, "opencode")
	real, err := realOpenCode(path)
	if err != nil {
		return err
	}
	if existing, err := os.ReadFile(path); err == nil && !strings.HasPrefix(string(existing), "#!/bin/sh\n"+wrapperMarker) && !force {
		return fmt.Errorf("%s already exists; use --force to replace it", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := "#!/bin/sh\n" + wrapperMarker + "\n" + strings.TrimPrefix(wrapper, "#!/bin/sh\n")
	content = strings.Replace(content, `real=${OCP_OPENCODE_REAL:-}`, `real=${OCP_OPENCODE_REAL:-$(cat "$HOME/.local/bin/.opencode-real")}`, 1)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ".opencode-real"), []byte(real+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "installed OpenCode launcher:\n  wrapper: %s\n  real binary: %s\n", path, real)
	fmt.Fprintf(cmd.OutOrStdout(), "  add to PATH: export PATH=\"$HOME/.local/bin:$PATH\"\n")
	return nil
}

func realOpenCode(wrapperPath string) (string, error) {
	path, err := exec.LookPath("opencode")
	if err != nil {
		return "", fmt.Errorf("could not find opencode on PATH: %w", err)
	}
	if filepath.Clean(path) == filepath.Clean(wrapperPath) {
		return "", errors.New("opencode on PATH points to the new wrapper; install the real binary first")
	}
	return path, nil
}
