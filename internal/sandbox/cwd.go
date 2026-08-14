package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LeakSources são os diretórios de configuração que o OpenCode procura
// *subindo a partir do diretório de trabalho*, e não a partir do `$HOME`.
//
// Essa é a única brecha que o HOME sombra não fecha: como esses diretórios são
// achados por caminho relativo ao cwd, trocar o `$HOME` não os esconde. Se você
// abrir o opencode dentro do home real (e não houver repositório git no meio do
// caminho), a busca sobe até lá e carrega `~/.claude/skills`, `~/.agents` e
// `~/.opencode` como se fossem configuração *do projeto*.
//
// Verificado no opencode 1.18.10: a subida para no diretório que contém `.git`
// — e só nele; um `.opencode/` solto não interrompe a busca.
var LeakSources = []string{".claude", ".agents", ".opencode"}

// repoMarker é o que faz o OpenCode parar de subir.
const repoMarker = ".git"

// ProjectLeak descreve um diretório de trabalho a partir do qual o OpenCode
// alcança o home real ao procurar configuração de projeto.
type ProjectLeak struct {
	// Cwd é o diretório de onde o opencode seria aberto.
	Cwd string
	// Home é o home real, que o OpenCode trataria como raiz do projeto.
	Home string
	// Dirs são as entradas de LeakSources que existem no home real. Nunca é
	// vazia: sem nenhuma delas não há o que vazar.
	Dirs []string
}

// CheckCwd informa se rodar o opencode em cwd fura o isolamento do perfil.
// Devolve nil quando não há vazamento — o caso normal, de quem abre o ocp
// dentro de um projeto.
func CheckCwd(cwd, realHome string) *ProjectLeak {
	cwd = filepath.Clean(cwd)
	realHome = filepath.Clean(realHome)
	if !inside(realHome, cwd) {
		// Fora do home real não há o que alcançar.
		return nil
	}

	// A busca do OpenCode sobe de cwd até encontrar um repositório. Se ela
	// parar antes do home, o perfil continua isolado.
	for dir := cwd; dir != realHome; {
		if isRepoRoot(dir) {
			return nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Chegamos na raiz do sistema sem passar pelo home: só acontece se
			// os caminhos forem incoerentes, mas não vamos girar à toa.
			return nil
		}
		dir = parent
	}

	var dirs []string
	for _, name := range LeakSources {
		if info, err := os.Stat(filepath.Join(realHome, name)); err == nil && info.IsDir() {
			dirs = append(dirs, name)
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	return &ProjectLeak{Cwd: cwd, Home: realHome, Dirs: dirs}
}

// Warning devolve o aviso pronto para o stderr, terminado em nova linha.
func (l *ProjectLeak) Warning() string {
	var b strings.Builder
	where := "o diretório atual é o seu home"
	if l.Cwd != l.Home {
		where = fmt.Sprintf("o diretório atual está dentro de %s e não há repositório git acima dele", l.Home)
	}
	fmt.Fprintf(&b, "ocp: aviso: %s.\n", where)
	fmt.Fprintf(&b, "ocp: o opencode vai tratar %s como raiz do projeto e carregar %s de lá,\n",
		l.Home, l.list())
	b.WriteString("ocp: furando o isolamento do perfil. Abra o ocp de dentro do projeto.\n")
	return b.String()
}

// list enumera os diretórios com "~/" na frente, em português: "a, b e c".
func (l *ProjectLeak) list() string {
	names := make([]string, 0, len(l.Dirs))
	for _, d := range l.Dirs {
		names = append(names, "~/"+d)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " e " + names[len(names)-1]
}

// isRepoRoot informa se dir contém um `.git`. Ele pode ser um diretório
// (repositório comum) ou um arquivo (worktree ou submódulo).
func isRepoRoot(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, repoMarker))
	return err == nil
}

// inside informa se child é parent ou está dentro dele.
func inside(parent, child string) bool {
	if parent == child {
		return true
	}
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}
