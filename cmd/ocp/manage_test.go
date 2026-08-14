package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
)

// seed cria um perfil com um item de cada tipo.
func (h *harness) seed(name string) string {
	h.t.Helper()
	h.mustRun("new", name)
	dir := h.store.Path(name)
	write(h.t, filepath.Join(dir, profile.AgentDir, "revisor.md"),
		"---\nname: revisor\ndescription: Revisa PRs\n---\n")
	write(h.t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publica\n---\n")
	write(h.t, filepath.Join(dir, profile.CommandDir, "commit.md"),
		"---\ndescription: Faz commit\n---\n")
	write(h.t, filepath.Join(dir, profile.PluginDir, "hooks.ts"), "export default {}\n")
	return dir
}

func TestCommandsListing(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	out := h.mustRun("commands", "backend")
	if !strings.Contains(out, "commit") || !strings.Contains(out, "Faz commit") {
		t.Errorf("commands = %q", out)
	}

	h2 := newHarness(t)
	h2.mustRun("new", "vazio")
	if out := h2.mustRun("commands", "vazio"); !strings.Contains(out, "nenhum comando") {
		t.Errorf("commands vazio = %q", out)
	}
}

func TestKindRemoveCommands(t *testing.T) {
	tests := []struct {
		kind string
		name string
		gone string
	}{
		{"agents", "revisor", filepath.Join(profile.AgentDir, "revisor.md")},
		{"skills", "deploy", filepath.Join(profile.SkillsDir, "deploy")},
		{"commands", "commit", filepath.Join(profile.CommandDir, "commit.md")},
		{"plugins", "hooks", filepath.Join(profile.PluginDir, "hooks.ts")},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			dir := h.seed("backend")

			out := h.mustRun(tc.kind, "rm", "backend", tc.name)
			if !strings.Contains(out, "removido") {
				t.Errorf("saída = %q", out)
			}
			if _, err := os.Stat(filepath.Join(dir, tc.gone)); !os.IsNotExist(err) {
				t.Errorf("%s ainda existe", tc.gone)
			}
			// Os outros tipos continuam intactos.
			for _, other := range tests {
				if other.kind == tc.kind {
					continue
				}
				if _, err := os.Stat(filepath.Join(dir, other.gone)); err != nil {
					t.Errorf("%s foi removido junto: %v", other.gone, err)
				}
			}
		})
	}
}

func TestKindRemoveMissingSuggests(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	_, err := h.run("agents", "rm", "backend", "fantasma")
	if err == nil {
		t.Fatal("esperava erro")
	}
	for _, want := range []string{"fantasma", "revisor"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("erro %q não menciona %q", err.Error(), want)
		}
	}
}

// A concordância das mensagens é da CLI: o domínio devolve os nomes que
// faltaram (profile.EntriesNotFoundError) e quem sabe que skill é feminino e
// agente é masculino é o text.go.
func TestKindRemoveMessagesAgreeInGender(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	// "ocp new" já cria o agente principal, então o perfil só fica vazio de
	// verdade depois do clear.
	h.mustRun("new", "vazio")
	h.mustRun("clear", "vazio", "--force")

	for _, tc := range []struct {
		name  string
		args  []string
		wants []string
	}{
		{
			name:  "agente com sugestões",
			args:  []string{"agents", "rm", "backend", "fantasma"},
			wants: []string{"agente não encontrado: fantasma", "agentes disponíveis:", "revisor"},
		},
		{
			name:  "skill com sugestões",
			args:  []string{"skills", "rm", "backend", "fantasma"},
			wants: []string{"skill não encontrada: fantasma", "skills disponíveis:", "deploy"},
		},
		{
			name:  "perfil sem nenhum agente",
			args:  []string{"agents", "rm", "vazio", "fantasma"},
			wants: []string{"agente não encontrado: fantasma", "nenhum agente neste perfil"},
		},
		{
			name:  "perfil sem nenhuma skill",
			args:  []string{"skills", "rm", "vazio", "fantasma"},
			wants: []string{"skill não encontrada: fantasma", "nenhuma skill neste perfil"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.run(tc.args...)
			if err == nil {
				t.Fatal("esperava erro")
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("erro %q não contém %q", err.Error(), want)
				}
			}
		})
	}
}

func TestKindRemoveMissingProfile(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	if _, err := h.run("skills", "rm", "nope", "deploy"); err == nil {
		t.Fatal("esperava erro")
	} else if !strings.Contains(err.Error(), "não encontrado") {
		t.Errorf("erro = %q", err.Error())
	}
}

func TestKindRemoveRequiresName(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	if _, err := h.run("agents", "rm", "backend"); err == nil {
		t.Fatal("rm sem nome deveria falhar")
	}
}

func TestClearCommand(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	out := h.mustRun("clear", "backend", "-f")
	if !strings.Contains(out, "removid") {
		t.Errorf("saída = %q", out)
	}
	for _, k := range profile.AllKinds {
		if entries, _ := profile.List(dir, k); len(entries) != 0 {
			t.Errorf("%s ainda tem itens: %+v", k, entries)
		}
	}
	// O perfil e o opencode.json ficam.
	if !h.store.Exists("backend") {
		t.Error("clear apagou o perfil")
	}
	if _, err := os.Stat(filepath.Join(dir, profile.ConfigFile)); err != nil {
		t.Errorf("clear apagou o opencode.json: %v", err)
	}
}

func TestClearOnly(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	h.mustRun("clear", "backend", "-f", "--only", "skills,plugins")

	if entries, _ := profile.List(dir, profile.KindSkill); len(entries) != 0 {
		t.Errorf("skills = %+v", entries)
	}
	if entries, _ := profile.List(dir, profile.KindPlugin); len(entries) != 0 {
		t.Errorf("plugins = %+v", entries)
	}
	if entries, _ := profile.List(dir, profile.KindAgent); len(entries) != 2 {
		t.Errorf("agentes = %+v, deveriam sobreviver", entries)
	}
	if entries, _ := profile.List(dir, profile.KindCommand); len(entries) != 1 {
		t.Errorf("comandos = %+v, deveriam sobreviver", entries)
	}
}

func TestClearOnlyRejectsUnknownKind(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	if _, err := h.run("clear", "backend", "-f", "--only", "mcp"); err == nil {
		t.Fatal("tipo desconhecido deveria falhar")
	}
}

func TestClearAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	h.stdin.WriteString("n\n")
	out := h.mustRun("clear", "backend")
	if !strings.Contains(out, "cancelado") {
		t.Errorf("saída = %q", out)
	}
	if entries, _ := profile.List(dir, profile.KindAgent); len(entries) != 2 {
		t.Error("clear cancelado não pode remover nada")
	}

	h.stdin.WriteString("s\n")
	h.mustRun("clear", "backend")
	if entries, _ := profile.List(dir, profile.KindAgent); len(entries) != 0 {
		t.Error("clear confirmado deveria ter removido")
	}
}

func TestClearOnEmptyProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "vazio")
	h.mustRun("agents", "rm", "vazio", "vazio")

	out := h.mustRun("clear", "vazio")
	if !strings.Contains(out, "nada a remover") {
		t.Errorf("saída = %q", out)
	}
}

func TestRemoveProfileCommand(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	h.mustRun("new", "frontend")

	// Monta o HOME sombra rodando o perfil uma vez.
	h.mustRun("backend")
	shadow := h.store.HomePath("backend")
	if _, err := os.Stat(shadow); err != nil {
		t.Fatalf("HOME sombra não foi montado: %v", err)
	}

	h.mustRun("rm", "backend", "-f")

	if h.store.Exists("backend") {
		t.Error("perfil não foi removido")
	}
	if _, err := os.Stat(shadow); !os.IsNotExist(err) {
		t.Error("HOME sombra não foi removido junto")
	}
	if !h.store.Exists("frontend") {
		t.Error("rm apagou o perfil errado")
	}
	if _, err := h.run("current"); err == nil {
		t.Error("current deveria ter sido limpo")
	}
}

func TestRemoveProfileAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	h.stdin.WriteString("n\n")
	out := h.mustRun("rm", "backend")
	if !strings.Contains(out, "cancelado") {
		t.Errorf("saída = %q", out)
	}
	if !h.store.Exists("backend") {
		t.Fatal("rm cancelado apagou o perfil")
	}

	h.stdin.WriteString("s\n")
	h.mustRun("rm", "backend")
	if h.store.Exists("backend") {
		t.Error("rm confirmado não apagou o perfil")
	}
}

func TestRemoveProfileIsAllOrNothing(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	// "fantasma" não existe: nada pode ser apagado.
	if _, err := h.run("rm", "backend", "fantasma", "-f"); err == nil {
		t.Fatal("esperava erro")
	}
	for _, name := range []string{"backend", "frontend"} {
		if !h.store.Exists(name) {
			t.Errorf("perfil %q foi apagado apesar do erro", name)
		}
	}
}

func TestRemoveMultipleProfiles(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "a")
	h.mustRun("new", "b")
	h.mustRun("new", "c")

	h.mustRun("rm", "a", "b", "-f")

	names, _ := h.store.List()
	if strings.Join(names, ",") != "c" {
		t.Errorf("perfis = %v, quer [c]", names)
	}
}

func TestImportCommand(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), `{"plugin":["superpowers"]}`)
	write(t, filepath.Join(src, "agents", "commit.md"), "---\nname: commit\ndescription: Commita\n---\n")
	write(t, filepath.Join(src, "node_modules", "x", "index.js"), "// pesado")

	out := h.mustRun("import", "lab", "--from", src)
	if !strings.Contains(out, "node_modules") {
		t.Errorf("a saída deveria avisar o que foi ignorado: %q", out)
	}

	dir := h.store.Path("lab")
	if _, err := os.Stat(filepath.Join(dir, "node_modules")); !os.IsNotExist(err) {
		t.Error("node_modules foi copiado")
	}
	if got := h.mustRun("agents", "lab"); !strings.Contains(got, "commit") {
		t.Errorf("agentes importados = %q", got)
	}
	cfg, err := os.ReadFile(filepath.Join(dir, profile.ConfigFile))
	if err != nil || !strings.Contains(string(cfg), "superpowers") {
		t.Errorf("opencode.json = %s (%v)", cfg, err)
	}
}

func TestImportUsesGlobalConfigByDefault(t *testing.T) {
	h := newHarness(t)
	fakeConfig := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", fakeConfig)
	write(t, filepath.Join(fakeConfig, "opencode", profile.ConfigFile), `{"model":"x"}`)

	h.mustRun("import", "lab")

	cfg, err := os.ReadFile(filepath.Join(h.store.Path("lab"), profile.ConfigFile))
	if err != nil || !strings.Contains(string(cfg), `"model":"x"`) {
		t.Errorf("opencode.json = %s (%v)", cfg, err)
	}
}

func TestImportDuplicateFails(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")

	h.mustRun("import", "lab", "--from", src)
	if _, err := h.run("import", "lab", "--from", src); err == nil {
		t.Fatal("import duplicado deveria falhar")
	}
}

func TestImportedProfileIsUsable(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")
	write(t, filepath.Join(src, "skills", "graphify", profile.SkillFile), "---\nname: graphify\n---\n")

	h.mustRun("import", "lab", "--from", src)
	h.mustRun("lab")

	// O perfil importado também roda isolado.
	shadow := h.launcher.envValue("HOME")
	target, err := os.Readlink(filepath.Join(shadow, ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if want := h.store.Path("lab"); target != want {
		t.Errorf(".config/opencode -> %q, quer %q", target, want)
	}
	if got := h.mustRun("skills", "lab"); !strings.Contains(got, "graphify") {
		t.Errorf("skills = %q", got)
	}
}

func TestRemoveCompletionSuggestsItems(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	env := &cmdutil.Env{Store: h.store, Launcher: h.launcher}
	root := newRootCmd(env)

	// Primeiro argumento: perfis.
	got, _ := completeKindRemove(env, profile.KindAgent)(root, nil, "")
	if strings.Join(got, ",") != "backend" {
		t.Errorf("completion de perfil = %v", got)
	}

	// Segundo em diante: os itens daquele perfil, sem repetir os já escolhidos.
	got, _ = completeKindRemove(env, profile.KindAgent)(root, []string{"backend"}, "")
	if strings.Join(got, ",") != "backend,revisor" {
		t.Errorf("completion de agentes = %v", got)
	}
	got, _ = completeKindRemove(env, profile.KindAgent)(root, []string{"backend", "revisor"}, "")
	if strings.Join(got, ",") != "backend" {
		t.Errorf("completion não filtrou o já escolhido: %v", got)
	}
	got, _ = completeKindRemove(env, profile.KindSkill)(root, []string{"backend"}, "dep")
	if strings.Join(got, ",") != "deploy" {
		t.Errorf("completion de skills = %v", got)
	}

	// Perfil inexistente não pode explodir.
	got, directive := completeKindRemove(env, profile.KindAgent)(root, []string{"nope"}, "")
	if len(got) != 0 || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("completion de perfil inexistente = %v, %v", got, directive)
	}
}
