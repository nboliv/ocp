package launch

import (
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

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
