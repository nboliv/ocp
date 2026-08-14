package profile

import (
	"path/filepath"
	"testing"
)

// projectDir devolve um diretório de projeto com um .ocp apontando para name.
func projectDir(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := WriteBinding(dir, name); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSelectVinculoVenceOResto(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "do-projeto")
	mustCreate(t, s, "do-ambiente")
	mustCreate(t, s, "o-ultimo")
	if err := s.SetCurrent("o-ultimo"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "do-ambiente")

	dir := projectDir(t, "do-projeto")
	sel, err := s.Select(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "do-projeto" || sel.Source != SourceBinding {
		t.Fatalf("Select = %+v", sel)
	}
	if want := filepath.Join(dir, BindFile); sel.Origin() != want {
		t.Errorf("Origin = %q, quer %q", sel.Origin(), want)
	}
}

func TestSelectAmbienteVenceOUltimoUsado(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "do-ambiente")
	mustCreate(t, s, "o-ultimo")
	if err := s.SetCurrent("o-ultimo"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "do-ambiente")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "do-ambiente" || sel.Source != SourceEnv {
		t.Fatalf("Select = %+v", sel)
	}
	if sel.Origin() != EnvSelect {
		t.Errorf("Origin = %q, quer %q", sel.Origin(), EnvSelect)
	}
}

func TestSelectCaiNoUltimoUsado(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "o-ultimo")
	if err := s.SetCurrent("o-ultimo"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvSelect, "")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// O último usado é uma resposta mais fraca: quem abre decide se ela basta
	// ou se vale perguntar. Por isso a origem é vazia.
	if sel.Name != "o-ultimo" || sel.Source != SourceCurrent {
		t.Fatalf("Select = %+v", sel)
	}
	if sel.Origin() != "" {
		t.Errorf("Origin = %q, quer vazio", sel.Origin())
	}
}

func TestSelectSemNada(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "")

	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "" || sel.Source != SourceNone {
		t.Fatalf("Select = %+v, quer vazio", sel)
	}
}

func TestSelectSemCwdIgnoraOVinculo(t *testing.T) {
	s := newTestStore(t)
	mustCreate(t, s, "do-projeto")
	mustCreate(t, s, "do-ambiente")
	t.Setenv(EnvSelect, "do-ambiente")

	// Sem diretório de trabalho legível não há por onde subir procurando o .ocp.
	projectDir(t, "do-projeto")
	sel, err := s.Select("")
	if err != nil {
		t.Fatal(err)
	}
	if sel.Source != SourceEnv {
		t.Fatalf("Select = %+v, quer o do ambiente", sel)
	}
}

func TestSelectPropagaVinculoIlegivel(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "")

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, BindFile), "# só comentário\n")

	// Um .ocp que não declara perfil é erro, e não uma dica a ignorar: seguir
	// para o próximo critério esconderia o arquivo quebrado.
	if _, err := s.Select(dir); err == nil {
		t.Fatal("esperava erro do vínculo ilegível")
	}
}

func TestSelectNaoValidaExistencia(t *testing.T) {
	s := newTestStore(t)
	t.Setenv(EnvSelect, "nao-existe")

	// Quem chama decide o que fazer com um apontamento quebrado: o launch erra,
	// o doctor diagnostica.
	sel, err := s.Select(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if sel.Name != "nao-existe" || sel.Source != SourceEnv {
		t.Fatalf("Select = %+v", sel)
	}
}
