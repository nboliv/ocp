package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
)

// withArgs troca os argumentos do processo pelo tempo do teste. O cobra os lê
// do os.Args quando ninguém os define, que é justamente o caminho do Run.
func withArgs(t *testing.T, args ...string) {
	t.Helper()
	old := os.Args
	os.Args = append([]string{"ocp"}, args...)
	t.Cleanup(func() { os.Args = old })
}

func TestRunDevolveUmEEscreveNoStderr(t *testing.T) {
	t.Setenv(profile.EnvProfilesDir, t.TempDir())
	t.Setenv(launch.EnvBin, "/bin/echo")
	withArgs(t, "path", "nao-existe")

	var stderr bytes.Buffer
	if code := Run("teste", &stderr); code != 1 {
		t.Errorf("código = %d, quer 1", code)
	}
	got := stderr.String()
	if !strings.HasPrefix(got, "ocp: ") || !strings.Contains(got, "nao-existe") {
		t.Errorf("stderr = %q", got)
	}
}

func TestRunDevolveZeroQuandoDaCerto(t *testing.T) {
	t.Setenv(profile.EnvProfilesDir, t.TempDir())
	t.Setenv(launch.EnvBin, "/bin/echo")
	withArgs(t, "list", "--json")

	// O stdout do comando não passa pelo Run, então vai para o do teste; o que
	// interessa aqui é o código e o silêncio no stderr.
	var stderr bytes.Buffer
	if code := Run("teste", &stderr); code != 0 {
		t.Errorf("código = %d, quer 0", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, quer vazio", stderr.String())
	}
}
