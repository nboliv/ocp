package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// leakyHome monta um home real com as pastas que o OpenCode acha pelo cwd.
func leakyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".claude", "skills", "graphify", "SKILL.md"), "---\nname: graphify\n---\n")
	mustWrite(t, filepath.Join(home, ".opencode", "skill", "task", "SKILL.md"), "---\nname: task\n---\n")
	return home
}

func mustMkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckCwdDetectaHomeComoProjeto(t *testing.T) {
	home := leakyHome(t)

	leak := CheckCwd(home, home)
	if leak == nil {
		t.Fatal("CheckCwd = nil, quer vazamento: o cwd é o próprio home")
	}
	if strings.Join(leak.Dirs, ",") != ".claude,.opencode" {
		t.Errorf("Dirs = %v, quer .claude e .opencode (sem .agents, que não existe)", leak.Dirs)
	}
	if w := leak.Warning(); !strings.Contains(w, "~/.claude") || !strings.HasSuffix(w, "\n") {
		t.Errorf("Warning = %q", w)
	}
}

func TestCheckCwdSubindoAteOHome(t *testing.T) {
	home := leakyHome(t)
	dir := mustMkdir(t, filepath.Join(home, "projetos", "sem-git"))

	leak := CheckCwd(dir, home)
	if leak == nil {
		t.Fatal("CheckCwd = nil, quer vazamento: nada interrompe a subida até o home")
	}
	if leak.Cwd != dir || leak.Home != home {
		t.Errorf("leak = %+v", leak)
	}
}

func TestCheckCwdParaNaRaizDoRepo(t *testing.T) {
	home := leakyHome(t)
	repo := mustMkdir(t, filepath.Join(home, "projetos", "app"))
	mustMkdir(t, filepath.Join(repo, ".git"))
	sub := mustMkdir(t, filepath.Join(repo, "internal", "api"))

	for _, dir := range []string{repo, sub} {
		if leak := CheckCwd(dir, home); leak != nil {
			t.Errorf("CheckCwd(%s) = %+v, quer nil: o .git interrompe a subida", dir, leak)
		}
	}
}

// Em worktrees e submódulos o .git é um arquivo, não um diretório.
func TestCheckCwdAceitaGitComoArquivo(t *testing.T) {
	home := leakyHome(t)
	repo := mustMkdir(t, filepath.Join(home, "worktree"))
	mustWrite(t, filepath.Join(repo, ".git"), "gitdir: /outro/lugar\n")

	if leak := CheckCwd(repo, home); leak != nil {
		t.Errorf("CheckCwd = %+v, quer nil", leak)
	}
}

func TestCheckCwdForaDoHome(t *testing.T) {
	home := leakyHome(t)
	fora := mustMkdir(t, filepath.Join(t.TempDir(), "trabalho"))

	if leak := CheckCwd(fora, home); leak != nil {
		t.Errorf("CheckCwd = %+v, quer nil: o cwd está fora do home", leak)
	}
}

// Sem nenhuma das pastas de LeakSources não há o que vazar, mesmo abrindo o
// opencode dentro do home.
func TestCheckCwdHomeSemConfigDeAgente(t *testing.T) {
	home := t.TempDir()
	mustWrite(t, filepath.Join(home, ".gitconfig"), "[user]\n")

	if leak := CheckCwd(home, home); leak != nil {
		t.Errorf("CheckCwd = %+v, quer nil", leak)
	}
}

// Um .opencode/ solto não interrompe a busca — só o .git interrompe.
func TestCheckCwdIgnoraOpencodeComoMarcador(t *testing.T) {
	home := leakyHome(t)
	dir := mustMkdir(t, filepath.Join(home, "projeto"))
	mustMkdir(t, filepath.Join(dir, ".opencode"))

	if leak := CheckCwd(dir, home); leak == nil {
		t.Error("CheckCwd = nil, quer vazamento: .opencode não é raiz de projeto")
	}
}
