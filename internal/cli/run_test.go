package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// withArgs swaps the process arguments for the duration of the test. cobra
// reads them from os.Args when nobody sets them, which is exactly Run's path.
func withArgs(t *testing.T, args ...string) {
	t.Helper()
	old := os.Args
	os.Args = append([]string{"ocp"}, args...)
	t.Cleanup(func() { os.Args = old })
}

func TestRunReturnsOneAndWritesToStderr(t *testing.T) {
	t.Setenv(profile.EnvProfilesDir, t.TempDir())
	t.Setenv(launch.EnvBin, "/bin/echo")
	withArgs(t, "path", "does-not-exist")

	var stderr bytes.Buffer
	if code := Run("test", &stderr); code != 1 {
		t.Errorf("code = %d, want 1", code)
	}
	got := stderr.String()
	if !strings.HasPrefix(got, "ocp: ") || !strings.Contains(got, "does-not-exist") {
		t.Errorf("stderr = %q", got)
	}
}

func TestRunReturnsZeroOnSuccess(t *testing.T) {
	t.Setenv(profile.EnvProfilesDir, t.TempDir())
	t.Setenv(launch.EnvBin, "/bin/echo")
	withArgs(t, "list", "--json")

	// The command's stdout does not go through Run, so it lands on the test's;
	// what matters here is the code and the silence on stderr.
	var stderr bytes.Buffer
	if code := Run("test", &stderr); code != 0 {
		t.Errorf("code = %d, want 0", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}
