package profile

import (
	"path/filepath"
	"testing"
)

// projectDir returns a project directory with an .ocp pointing at name.
func projectDir(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := WriteBinding(dir, name); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSelectBindingBeatsTheRest(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "from-project")
	mustCreate(t, s, "from-env")
	mustCreate(t, s, "the-last-one")
	if err := s.SetCurrent("the-last-one"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "from-env")

	dir := projectDir(t, "from-project")
	sel, err := s.Select(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "from-project" || sel.Source != SourceBinding {
		t.Fatalf("Select = %+v", sel)
	}
	if want := filepath.Join(dir, BindFile); sel.Origin() != want {
		t.Errorf("Origin = %q, want %q", sel.Origin(), want)
	}
}

func TestSelectEnvBeatsTheLastUsed(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "from-env")
	mustCreate(t, s, "the-last-one")
	if err := s.SetCurrent("the-last-one"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "from-env")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "from-env" || sel.Source != SourceEnv {
		t.Fatalf("Select = %+v", sel)
	}
	if sel.Origin() != EnvSelect {
		t.Errorf("Origin = %q, want %q", sel.Origin(), EnvSelect)
	}
}

func TestSelectFallsBackToTheLastUsed(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "the-last-one")
	if err := s.SetCurrent("the-last-one"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The last used is a weaker answer: whoever opens decides whether it is
	// enough or whether it is worth asking. Hence the empty origin.
	if sel.Name != "the-last-one" || sel.Source != SourceCurrent {
		t.Fatalf("Select = %+v", sel)
	}
	if sel.Origin() != "" {
		t.Errorf("Origin = %q, want empty", sel.Origin())
	}
}

func TestSelectWithNothing(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "" || sel.Source != SourceNone {
		t.Fatalf("Select = %+v, want empty", sel)
	}
}

func TestSelectWithoutCwdIgnoresTheBinding(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "from-project")
	mustCreate(t, s, "from-env")
	t.Setenv(EnvSelect, "from-env")

	// With no readable working directory there is nowhere to walk up looking
	// for the .ocp.
	projectDir(t, "from-project")
	sel, err := s.Select("")
	if err != nil {
		t.Fatal(err)
	}
	if sel.Source != SourceEnv {
		t.Fatalf("Select = %+v, want the environment's", sel)
	}
}

func TestSelectPropagatesUnreadableBinding(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "")

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, BindFile), "# only a comment\n")

	// An .ocp that declares no profile is an error, not a hint to ignore:
	// moving on to the next criterion would hide the broken file.
	if _, err := s.Select(dir); err == nil {
		t.Fatal("expected an error from the unreadable binding")
	}
}

func TestSelectDoesNotValidateExistence(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "does-not-exist")

	// The caller decides what to do with a broken pointer: the launch errors
	// out, the doctor diagnoses.
	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "does-not-exist" || sel.Source != SourceEnv {
		t.Fatalf("Select = %+v", sel)
	}
}
