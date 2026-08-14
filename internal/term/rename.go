// Package term fala com o terminal em que o ocp está rodando.
package term

// Identificação da janela.
//
// Saber em qual perfil se está é o problema que o OPENCODE_PROFILE resolve para
// plugins e prompts de shell — mas não para os olhos de quem tem quatro abas
// abertas. Renomear a janela resolve para os olhos.
//
// Onde renomear importa: o opencode escreve o próprio título de terminal
// enquanto roda (é o que a OPENCODE_DISABLE_TERMINAL_TITLE desliga), então um
// título escrito pelo ocp antes do exec seria substituído logo em seguida. Já o
// nome da janela do tmux é outro canal: definido por comando, ele desliga o
// automatic-rename daquela janela e sobrevive ao que o opencode escreve. Por
// isso o tmux é o caminho principal, e o título ANSI só o melhor esforço para
// quem não usa tmux.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

// EnvNoRename desliga a renomeação da janela.
const EnvNoRename = "OCP_NO_RENAME"

// RenameWindow identifica a janela com o nome do perfil.
//
// É tudo melhor esforço: qualquer falha é silenciosa, porque renomear a janela
// jamais pode impedir o perfil de abrir.
func RenameWindow(w io.Writer, name string, enabled bool) {
	if !enabled || os.Getenv(EnvNoRename) != "" {
		return
	}
	if os.Getenv("TMUX") != "" {
		// Ignoramos o erro de propósito: sem tmux no PATH não há o que fazer.
		_ = exec.Command("tmux", "rename-window", name).Run()
		return
	}
	if !isTerminal(w) {
		// Fora de um terminal a sequência viraria lixo na saída de quem for
		// consumir o stdout do ocp.
		return
	}
	// OSC 2: define o título da janela.
	fmt.Fprintf(w, "\033]2;%s\007", name)
}

// isTerminal informa se w é um terminal de verdade.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
