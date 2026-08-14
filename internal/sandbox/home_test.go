package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/xdg"
)

// fakeHome monta um home real de mentira, com as entradas que importam.
func fakeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".gitconfig"), "[user]\n")
	mustWrite(t, filepath.Join(home, ".ssh", "id_ed25519"), "chave")
	mustWrite(t, filepath.Join(home, ".config", "gh", "hosts.yml"), "github.com:\n")
	mustWrite(t, filepath.Join(home, ".config", "opencode", "opencode.json"), `{"plugin":["global"]}`)
	mustWrite(t, filepath.Join(home, ".config", "opencode", "agent", "global.md"), "---\nname: global\n---\n")
	mustWrite(t, filepath.Join(home, ".opencode", "agent", "home.md"), "---\nname: home\n---\n")
	mustWrite(t, filepath.Join(home, ".claude", "skills", "x", "SKILL.md"), "---\nname: x\n---\n")
	// Onde o "npx skills add -g" instala.
	mustWrite(t, filepath.Join(home, ".agents", "skills", "grill-me", "SKILL.md"), "---\nname: grill-me\n---\n")
	return home
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildIsolatesOpencodeRoots(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")

	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	// As raízes de configuração global não podem existir no sombra. Duas delas
	// são remontadas apontando para o perfil e têm teste próprio.
	remontadas := map[string]bool{".config": true, AgentsDir: true}
	for _, name := range Isolated {
		if remontadas[name] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(h.Dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s deveria estar ausente do HOME sombra", name)
		}
	}

	// .config/opencode aponta para o perfil, não para o global.
	target, err := os.Readlink(filepath.Join(h.ConfigDir, "opencode"))
	if err != nil {
		t.Fatalf("link .config/opencode: %v", err)
	}
	if target != prof {
		t.Errorf(".config/opencode -> %q, quer %q", target, prof)
	}
	if _, err := os.Stat(filepath.Join(h.ConfigDir, "opencode", "agent", "global.md")); !os.IsNotExist(err) {
		t.Error("o agente global vazou para dentro do perfil")
	}
}

// ~/.agents é onde o "npx skills -g" instala e o OpenCode lê como
// ~/.agents/**/SKILL.md. Dentro do sandbox ele tem que ser o do perfil.
func TestBuildApontaAgentsParaOPerfil(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")

	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(prof, AgentsDir)
	target, err := os.Readlink(filepath.Join(h.Dir, AgentsDir))
	if err != nil {
		t.Fatalf("link .agents: %v", err)
	}
	if target != want {
		t.Errorf(".agents -> %q, quer %q", target, want)
	}
	if h.AgentsDir != want {
		t.Errorf("Home.AgentsDir = %q, quer %q", h.AgentsDir, want)
	}
	// O destino existe: um link quebrado faria o instalador falhar.
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Errorf("%s não é um diretório: %v", want, err)
	}
	// E as skills globais não estão visíveis por ele.
	leak := filepath.Join(h.Dir, AgentsDir, "skills", "grill-me", "SKILL.md")
	if _, err := os.Stat(leak); !os.IsNotExist(err) {
		t.Error("as skills de ~/.agents vazaram para o perfil")
	}
}

// Remontar não pode acumular lixo nem quebrar os links já corretos.
func TestBuildRemontagemEIdempotente(t *testing.T) {
	home := fakeHome(t)
	prof := filepath.Join(t.TempDir(), "backend")
	mustWrite(t, filepath.Join(prof, "opencode.json"), "{}")
	dir := filepath.Join(t.TempDir(), "sombra")

	first, err := Build(dir, home, prof)
	if err != nil {
		t.Fatal(err)
	}
	// Uma skill instalada pelo perfil sobrevive à remontagem.
	mustWrite(t, filepath.Join(first.AgentsDir, "skills", "tdd", "SKILL.md"), "---\nname: tdd\n---\n")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatalf("segunda montagem: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, AgentsDir, "skills", "tdd", "SKILL.md")); err != nil {
		t.Errorf("a skill do perfil sumiu na remontagem: %v", err)
	}
}

func TestBuildMirrorsEverythingElse(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()

	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	// git e ssh precisam continuar funcionando dentro do sandbox.
	for _, rel := range []string{".gitconfig", ".ssh/id_ed25519", ".config/gh/hosts.yml"} {
		path := filepath.Join(h.Dir, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s não acessível no sombra: %v", rel, err)
		}
	}
}

func TestBuildIsIdempotentAndPrunes(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	dir := filepath.Join(t.TempDir(), "sombra")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	// Uma entrada nova no home real aparece; uma removida some.
	mustWrite(t, filepath.Join(home, ".netrc"), "machine x")
	if err := os.Remove(filepath.Join(home, ".gitconfig")); err != nil {
		t.Fatal(err)
	}

	h, err := Build(dir, home, prof)
	if err != nil {
		t.Fatalf("segundo Build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.Dir, ".netrc")); err != nil {
		t.Errorf(".netrc novo não foi espelhado: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(h.Dir, ".gitconfig")); !os.IsNotExist(err) {
		t.Error("link obsoleto de .gitconfig não foi podado")
	}
}

func TestBuildFollowsProfileChange(t *testing.T) {
	home := fakeHome(t)
	dir := filepath.Join(t.TempDir(), "sombra")
	primeiro := t.TempDir()
	segundo := t.TempDir()

	if _, err := Build(dir, home, primeiro); err != nil {
		t.Fatal(err)
	}
	h, err := Build(dir, home, segundo)
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(filepath.Join(h.ConfigDir, "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if target != segundo {
		t.Errorf(".config/opencode -> %q, quer %q", target, segundo)
	}
}

func TestBuildNeverTouchesRealHome(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	dir := filepath.Join(t.TempDir(), "sombra")

	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	// Poda agressiva: um segundo Build não pode apagar nada do home real.
	if _, err := Build(dir, home, prof); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		".gitconfig", ".ssh/id_ed25519",
		".config/opencode/opencode.json", ".opencode/agent/home.md", ".claude/skills/x/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(rel))); err != nil {
			t.Errorf("home real perdeu %s: %v", rel, err)
		}
	}
}

func TestBuildRejectsRealHome(t *testing.T) {
	home := fakeHome(t)
	if _, err := Build(home, home, t.TempDir()); err == nil {
		t.Fatal("Build no próprio home deveria falhar")
	}
}

func TestEnvKeepsDataDirsShared(t *testing.T) {
	home := fakeHome(t)
	prof := t.TempDir()
	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, prof)
	if err != nil {
		t.Fatal(err)
	}

	env := h.Env([]string{"PATH=/bin", "HOME=" + home}, home, "")
	get := func(key string) string { return xdg.Lookup(env, key) }

	if got := get("HOME"); got != h.Dir {
		t.Errorf("HOME = %q, quer %q", got, h.Dir)
	}
	if got := get("XDG_CONFIG_HOME"); got != h.ConfigDir {
		t.Errorf("XDG_CONFIG_HOME = %q, quer %q", got, h.ConfigDir)
	}
	// Auth, sessões e banco continuam compartilhados com o home real.
	for key, want := range map[string]string{
		"XDG_DATA_HOME":  filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME": filepath.Join(home, ".cache"),
		"XDG_STATE_HOME": filepath.Join(home, ".local", "state"),
	} {
		if got := get(key); got != want {
			t.Errorf("%s = %q, quer %q", key, got, want)
		}
	}
	if strings.Count(strings.Join(env, " "), "HOME=") == 0 {
		t.Error("HOME sumiu do ambiente")
	}
	if got := get("PATH"); got != "/bin" {
		t.Errorf("PATH = %q, deveria ser preservado", got)
	}
}

func TestEnvRespectsExistingXDG(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	env := h.Env([]string{"XDG_DATA_HOME=/dados/meus"}, home, "")
	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != "/dados/meus" {
		t.Errorf("XDG_DATA_HOME = %q, quer preservar o valor do usuário", got)
	}
}

// Um perfil com dados isolados tem credenciais, sessões e banco próprios.
func TestEnvIsolaDadosQuandoPedido(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dados := filepath.Join(t.TempDir(), "dados", "backend")

	env := h.Env([]string{"PATH=/bin"}, home, dados)

	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != dados {
		t.Errorf("XDG_DATA_HOME = %q, quer %q", got, dados)
	}
	// Cache e estado seguem compartilhados: o que separa contas é o data.
	if got, want := xdg.Lookup(env, "XDG_CACHE_HOME"), filepath.Join(home, ".cache"); got != want {
		t.Errorf("XDG_CACHE_HOME = %q, quer %q", got, want)
	}
}

// Herdar o XDG_DATA_HOME do ambiente devolveria o perfil justamente aos dados
// de onde ele deveria estar saindo.
func TestEnvIsolamentoDeDadosVenceOAmbiente(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dados := filepath.Join(t.TempDir(), "dados", "backend")

	env := h.Env([]string{"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share")}, home, dados)
	if got := xdg.Lookup(env, "XDG_DATA_HOME"); got != dados {
		t.Errorf("XDG_DATA_HOME = %q, quer %q", got, dados)
	}
	if strings.Count(strings.Join(env, " "), "XDG_DATA_HOME=") != 1 {
		t.Errorf("XDG_DATA_HOME duplicado no ambiente: %v", env)
	}
}

func TestEnvOverridesInheritedConfigHome(t *testing.T) {
	home := fakeHome(t)
	h, err := Build(filepath.Join(t.TempDir(), "sombra"), home, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Um XDG_CONFIG_HOME herdado apontando para o real destruiria o isolamento.
	env := h.Env([]string{"XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}, home, "")
	if got := xdg.Lookup(env, "XDG_CONFIG_HOME"); got != h.ConfigDir {
		t.Errorf("XDG_CONFIG_HOME = %q, quer %q", got, h.ConfigDir)
	}
}
