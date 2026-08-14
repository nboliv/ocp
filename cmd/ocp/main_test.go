package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

// fakeLauncher registra a chamada em vez de executar o opencode.
type fakeLauncher struct {
	called bool
	bin    string
	args   []string
	env    []string
	err    error
}

func (f *fakeLauncher) Launch(bin string, args []string, env []string) error {
	f.called = true
	f.bin = bin
	f.args = args
	f.env = env
	return f.err
}

func (f *fakeLauncher) envValue(key string) string {
	prefix := key + "="
	value := ""
	for _, kv := range f.env {
		if strings.HasPrefix(kv, prefix) {
			value = strings.TrimPrefix(kv, prefix)
		}
	}
	return value
}

type harness struct {
	t        *testing.T
	store    *profile.Store
	launcher *fakeLauncher
	stdin    *bytes.Buffer
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := filepath.Join(t.TempDir(), "profiles")
	// Necessário para as funções de completion, que abrem o Store do ambiente.
	t.Setenv(profile.EnvProfilesDir, root)
	// Evita depender do opencode estar instalado.
	t.Setenv(cmdutil.EnvBin, "/bin/echo")

	// As variáveis que o próprio ocp lê não podem vazar do shell de quem roda
	// os testes: com OCP_PROFILE definida, por exemplo, o menu interativo nunca
	// apareceria. TMUX entra na lista porque o rename da janela chamaria o tmux
	// de verdade durante o teste.
	for _, key := range []string{
		profile.EnvSelect,
		cmdutil.EnvSharedHome,
		cmdutil.EnvStrict,
		cmdutil.EnvNoRename,
		cmdutil.EnvNoCwdWarning,
		"TMUX",
	} {
		t.Setenv(key, "")
	}

	return &harness{
		t:        t,
		store:    profile.NewStore(root),
		launcher: &fakeLauncher{},
		stdin:    &bytes.Buffer{},
	}
}

// run executa o ocp com args e devolve stdout+stderr combinados e o erro.
func (h *harness) run(args ...string) (string, error) {
	h.t.Helper()
	env := &cmdutil.Env{Store: h.store, Launcher: h.launcher}
	cmd := newRootCmd(env)

	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(h.stdin)
	// Slice não-nil: com nil o cobra cai em os.Args, que num teste traz as
	// flags do próprio "go test".
	cmd.SetArgs(append([]string{}, args...))

	err := cmd.Execute()
	return out.String(), err
}

func (h *harness) mustRun(args ...string) string {
	h.t.Helper()
	out, err := h.run(args...)
	if err != nil {
		h.t.Fatalf("ocp %v: %v\n%s", args, err, out)
	}
	return out
}

func TestListEmptyProfilesDir(t *testing.T) {
	h := newHarness(t)
	out := h.mustRun("list")
	if !strings.Contains(out, "nenhum perfil") || !strings.Contains(out, "ocp new") {
		t.Errorf("saída = %q", out)
	}
}

func TestNewThenList(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	out := h.mustRun("list")
	if !strings.Contains(out, "backend") || !strings.Contains(out, "frontend") {
		t.Errorf("list = %q", out)
	}

	// Estrutura no disco.
	dir := h.store.Path("backend")
	for _, p := range []string{
		profile.ConfigFile,
		filepath.Join(profile.AgentDir, "backend.md"),
		profile.SkillsDir,
		profile.PluginDir,
	} {
		if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
			t.Errorf("faltou %s: %v", p, err)
		}
	}
}

func TestNewDuplicateFails(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	if _, err := h.run("new", "backend"); err == nil {
		t.Fatal("esperava erro ao recriar o perfil")
	}
}

func TestListingCommandsOnEmptyProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if out := h.mustRun("agents", "backend"); !strings.Contains(out, "backend") {
		t.Errorf("agents = %q", out)
	}
	if out := h.mustRun("skills", "backend"); !strings.Contains(out, "nenhuma skill") {
		t.Errorf("skills = %q", out)
	}
	if out := h.mustRun("plugins", "backend"); !strings.Contains(out, "nenhum plugin") {
		t.Errorf("plugins = %q", out)
	}
}

func TestListingCommandsWithContent(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	dir := h.store.Path("backend")

	write(t, filepath.Join(dir, profile.AgentDir, "revisor.md"),
		"---\nname: revisor\ndescription: Revisa PRs\n---\n")
	write(t, filepath.Join(dir, profile.AgentDir, "sem-fm.md"), "# cru\n")
	write(t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publica a app\n---\n")
	write(t, filepath.Join(dir, profile.SkillsDir, "incompleta", "notas.md"), "x")
	write(t, filepath.Join(dir, profile.PluginDir, "hooks.ts"), "export default {}\n")

	agents := h.mustRun("agents", "backend")
	for _, want := range []string{"revisor", "Revisa PRs", "sem-fm", "(sem description)"} {
		if !strings.Contains(agents, want) {
			t.Errorf("agents = %q, faltou %q", agents, want)
		}
	}

	skills := h.mustRun("skills", "backend")
	for _, want := range []string{"deploy", "Publica a app", "incompleta", "(sem SKILL.md)"} {
		if !strings.Contains(skills, want) {
			t.Errorf("skills = %q, faltou %q", skills, want)
		}
	}

	if plugins := h.mustRun("plugins", "backend"); !strings.Contains(plugins, "hooks") {
		t.Errorf("plugins = %q", plugins)
	}
}

func TestCommandsOnMissingProfileSuggest(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	for _, args := range [][]string{
		{"agents", "nope"},
		{"skills", "nope"},
		{"plugins", "nope"},
		{"path", "nope"},
		{"show", "nope"},
		{"clone", "nope", "novo"},
	} {
		_, err := h.run(args...)
		if err == nil {
			t.Errorf("ocp %v deveria falhar", args)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "não encontrado") || !strings.Contains(msg, "backend") {
			t.Errorf("ocp %v: erro = %q, deveria sugerir os perfis", args, msg)
		}
	}
}

func TestCloneCommand(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("clone", "backend", "backend-v2")

	dst := h.store.Path("backend-v2")
	data, err := os.ReadFile(filepath.Join(dst, profile.AgentDir, "backend-v2.md"))
	if err != nil {
		t.Fatalf("agente renomeado: %v", err)
	}
	if got := profile.ParseFrontmatter(data).String("name"); got != "backend-v2" {
		t.Errorf("name = %q, quer backend-v2", got)
	}
	cfg, err := os.ReadFile(filepath.Join(dst, profile.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), `"default_agent": "backend-v2"`) {
		t.Errorf("opencode.json = %s", cfg)
	}
}

func TestPathAndCurrent(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if got := strings.TrimSpace(h.mustRun("path", "backend")); got != h.store.Path("backend") {
		t.Errorf("path = %q", got)
	}

	if _, err := h.run("current"); err == nil {
		t.Error("current sem uso prévio deveria falhar")
	}

	h.mustRun("backend")
	if got := strings.TrimSpace(h.mustRun("current")); got != "backend" {
		t.Errorf("current = %q", got)
	}
	if out := h.mustRun("list"); !strings.Contains(out, "* backend") {
		t.Errorf("list deveria marcar o perfil atual: %q", out)
	}
}

func TestRootIsolatesProfileWithShadowHome(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	h.mustRun("backend", "--model", "opus", "-x", "arquivo.md")

	if !h.launcher.called {
		t.Fatal("launcher não foi chamado")
	}
	if got, want := strings.Join(h.launcher.args, " "), "--model opus -x arquivo.md"; got != want {
		t.Errorf("args = %q, quer %q", got, want)
	}

	// O opencode roda num HOME sombra, não no home real.
	shadow := h.launcher.envValue("HOME")
	if want := h.store.HomePath("backend"); shadow != want {
		t.Errorf("HOME = %q, quer %q", shadow, want)
	}
	if got, want := h.launcher.envValue("XDG_CONFIG_HOME"), filepath.Join(shadow, ".config"); got != want {
		t.Errorf("XDG_CONFIG_HOME = %q, quer %q", got, want)
	}

	// E dentro dele, ~/.config/opencode É o perfil.
	target, err := os.Readlink(filepath.Join(shadow, ".config", "opencode"))
	if err != nil {
		t.Fatalf("link .config/opencode: %v", err)
	}
	if want := h.store.Path("backend"); target != want {
		t.Errorf(".config/opencode -> %q, quer %q", target, want)
	}

	// OPENCODE_CONFIG_DIR não é definida: no sandbox ela causaria carga dupla.
	if got := h.launcher.envValue(profile.EnvConfigDir); got != "" {
		t.Errorf("%s = %q, deveria ficar vazia no modo isolado", profile.EnvConfigDir, got)
	}
}

func TestRootSharedModeKeepsGlobalConfig(t *testing.T) {
	for _, args := range [][]string{{"--shared", "backend"}, {"--shared-home", "backend"}} {
		t.Run(args[0], func(t *testing.T) {
			h := newHarness(t)
			h.mustRun("new", "backend")
			h.mustRun(args...)

			if got, want := h.launcher.envValue(profile.EnvConfigDir), h.store.Path("backend"); got != want {
				t.Errorf("%s = %q, quer %q", profile.EnvConfigDir, got, want)
			}
			if got := h.launcher.envValue("HOME"); got == h.store.HomePath("backend") {
				t.Error("modo compartilhado não deveria montar HOME sombra")
			}
		})
	}
}

func TestRootSharedModeViaEnv(t *testing.T) {
	h := newHarness(t)
	t.Setenv(cmdutil.EnvSharedHome, "1")
	h.mustRun("new", "backend")
	h.mustRun("backend")

	if got, want := h.launcher.envValue(profile.EnvConfigDir), h.store.Path("backend"); got != want {
		t.Errorf("%s = %q, quer %q", profile.EnvConfigDir, got, want)
	}
}

func TestRootMissingProfileDoesNotLaunch(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if _, err := h.run("nope"); err == nil {
		t.Fatal("esperava erro")
	}
	if h.launcher.called {
		t.Error("não deveria ter chamado o opencode")
	}
}

func TestRootPropagatesExitCode(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.launcher.err = &cmdutil.ExitError{Code: 42}

	_, err := h.run("backend")
	exitErr, ok := err.(*cmdutil.ExitError)
	if !ok {
		t.Fatalf("erro = %T (%v), quer *cmdutil.ExitError", err, err)
	}
	if exitErr.Code != 42 {
		t.Errorf("código = %d, quer 42", exitErr.Code)
	}
}

func TestRootInteractivePicker(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	h.stdin.WriteString("2\n")
	out := h.mustRun()

	if !strings.Contains(out, "1) backend") || !strings.Contains(out, "2) frontend") {
		t.Errorf("menu = %q", out)
	}
	target, err := os.Readlink(filepath.Join(h.launcher.envValue("HOME"), ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if want := h.store.Path("frontend"); target != want {
		t.Errorf("perfil escolhido = %q, quer %q", target, want)
	}
}

func TestRootInteractivePickerErrors(t *testing.T) {
	h := newHarness(t)

	// Sem perfis.
	if _, err := h.run(); err == nil {
		t.Error("menu sem perfis deveria falhar")
	}

	h.mustRun("new", "backend")
	h.stdin.WriteString("99\n")
	if _, err := h.run(); err == nil {
		t.Error("escolha fora do intervalo deveria falhar")
	}
	if h.launcher.called {
		t.Error("não deveria ter chamado o opencode")
	}
}

func TestRootHelpDoesNotLaunch(t *testing.T) {
	h := newHarness(t)
	for _, arg := range []string{"--help", "-h", "help"} {
		out := h.mustRun(arg)
		if !strings.Contains(out, "ocp") {
			t.Errorf("ocp %s = %q", arg, out)
		}
		if h.launcher.called {
			t.Fatalf("ocp %s não deveria executar o opencode", arg)
		}
	}
}

func TestRootUnknownFlagIsExplained(t *testing.T) {
	h := newHarness(t)
	_, err := h.run("--nao-existe")
	if err == nil {
		t.Fatal("esperava erro")
	}
	if !strings.Contains(err.Error(), "flag desconhecida") {
		t.Errorf("erro = %q", err.Error())
	}
}

func TestProfileCompletion(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "backoffice")
	h.mustRun("new", "frontend")

	env := &cmdutil.Env{Store: h.store, Launcher: h.launcher}
	root := newRootCmd(env)

	tests := []struct {
		name string
		fn   func() ([]string, cobra.ShellCompDirective)
		want []string
	}{
		{
			name: "raiz completa perfis",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeRoot(root, nil, "back") },
			want: []string{"backend", "backoffice"},
		},
		{
			name: "raiz sem prefixo",
			fn:   func() ([]string, cobra.ShellCompDirective) { return completeRoot(root, nil, "") },
			want: []string{"backend", "backoffice", "frontend"},
		},
		{
			name: "raiz não completa argumentos do opencode",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return completeRoot(root, []string{"backend"}, "")
			},
			want: nil,
		},
		{
			name: "path completa perfis",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return cmdutil.CompleteProfiles(1)(root, nil, "front")
			},
			want: []string{"frontend"},
		},
		{
			name: "clone só completa o primeiro argumento",
			fn: func() ([]string, cobra.ShellCompDirective) {
				return cmdutil.CompleteProfiles(1)(root, []string{"backend"}, "")
			},
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := tc.fn()
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("completion = %v, quer %v", got, tc.want)
			}
		})
	}
}

func TestCompletionCommandExists(t *testing.T) {
	h := newHarness(t)
	for _, shell := range []string{"bash", "zsh"} {
		out := h.mustRun("completion", shell)
		if !strings.Contains(out, "ocp") {
			t.Errorf("completion %s não menciona ocp", shell)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
