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

// recordName is the file next to the wrapper that remembers the real binary.
// It is the only way to find it again once the wrapper shadows it on PATH.
const recordName = ".opencode-real"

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
	content = strings.Replace(content, `real=${OCP_OPENCODE_REAL:-}`,
		fmt.Sprintf(`real=${OCP_OPENCODE_REAL:-$(cat "$HOME/.local/bin/%s")}`, recordName), 1)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, recordName), []byte(real+"\n"), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "installed OpenCode launcher:\n  wrapper: %s\n  real binary: %s\n", path, real)
	fmt.Fprintf(cmd.OutOrStdout(), "  add to PATH: export PATH=\"$HOME/.local/bin:$PATH\"\n")
	return nil
}

func realOpenCode(wrapperPath string) (string, error) {
	path, err := exec.LookPath("opencode")
	if err == nil && filepath.Clean(path) != filepath.Clean(wrapperPath) {
		return path, nil
	}
	// LookPath stops at its first match, which is the wrapper once ~/.local/bin
	// leads PATH. A real binary further along PATH still wins over the record,
	// so a binary that moved is picked up on the next install.
	if found, ok := realOpenCodeLaterOnPath(wrapperPath); ok {
		return found, nil
	}
	// The record written by the previous install outlives a PATH that no
	// longer reaches the binary.
	if recorded, ok := recordedRealBin(wrapperPath); ok {
		return recorded, nil
	}
	if err != nil {
		return "", fmt.Errorf("could not find opencode on PATH: %w", err)
	}
	return "", errors.New("opencode on PATH points to the new wrapper; install the real binary first")
}

// realOpenCodeLaterOnPath returns the first opencode on PATH that is not the
// wrapper itself.
func realOpenCodeLaterOnPath(wrapperPath string) (string, bool) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, "opencode")
		if filepath.Clean(candidate) == filepath.Clean(wrapperPath) {
			continue
		}
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		return candidate, true
	}
	return "", false
}

// recordedRealBin returns the binary a previous install recorded next to the
// wrapper, when it still looks executable and is not the wrapper itself.
func recordedRealBin(wrapperPath string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(wrapperPath), recordName))
	if err != nil {
		return "", false
	}
	path := strings.TrimSpace(string(data))
	if path == "" || filepath.Clean(path) == filepath.Clean(wrapperPath) {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	return path, true
}
