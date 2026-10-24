package launch

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// The installed launcher calls "ocp activate --shell", whose engine resolution
// runs "opencode --version" again. The probe must tell the wrapper not to
// re-enter ocp, or the two recurse; a wrapper honoring OCP_DISABLE is the
// realistic stand-in.
func TestOpenCodeVersionDisablesTheLauncher(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "opencode")
	script := `#!/bin/sh
if [ "${OCP_DISABLE:-}" != 1 ]; then
	exit 1
fi
printf 'opencode v2.0.27\n'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := OpenCodeVersion(bin)
	if err != nil {
		t.Fatal(err)
	}
	if got != "2.0.27" {
		t.Errorf("version = %q, want 2.0.27", got)
	}
}

func TestEngineForVersion(t *testing.T) {
	for version, want := range map[string]string{
		"1.18.10": profile.EngineV1,
		"2.0.18":  profile.EngineV2,
		"v2.0.18": profile.EngineV2,
		"3.0.0":   "",
		"2":       "",
		"unknown": "",
	} {
		if got := EngineForVersion(version); got != want {
			t.Errorf("EngineForVersion(%q) = %q, want %q", version, got, want)
		}
	}
}
