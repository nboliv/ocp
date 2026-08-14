package main

// Remoções que pedem confirmação.
//
// "ocp rm" e "ocp clear" apagam coisas diferentes, mas seguem o mesmo
// protocolo: mostrar o que vai embora, sair sem tocar em nada quando é
// --dry-run, perguntar quando não é --force, e só então apagar. O protocolo
// mora aqui para que os dois não possam divergir — e para que a próxima
// remoção nasça com ele pronto.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// destructive é uma remoção prestes a acontecer.
type destructive struct {
	// Targets descrevem, uma por linha, o que será apagado.
	Targets []string
	// DryRun mostra e não apaga; Force apaga sem perguntar.
	DryRun bool
	Force  bool
	// Header monta a frase que introduz a lista. hypothetical distingue o
	// "seria apagado" do --dry-run do "será apagado" da confirmação.
	Header func(n int, hypothetical bool) string
}

// confirm mostra os alvos e diz se a remoção deve seguir. Devolve false quando
// nada deve ser apagado — porque é um --dry-run, ou porque o usuário desistiu.
func (d destructive) confirm(cmd *cobra.Command) (bool, error) {
	out := cmd.OutOrStdout()

	if d.DryRun {
		fmt.Fprintln(out, d.Header(len(d.Targets), true))
		d.list(out)
		fmt.Fprintln(out, "nada foi apagado (--dry-run)")
		return false, nil
	}
	if d.Force {
		return true, nil
	}

	fmt.Fprintln(out, d.Header(len(d.Targets), false))
	d.list(out)

	ok, err := askYesNo(cmd.InOrStdin(), out, "apagar?")
	if err != nil {
		return false, err
	}
	if !ok {
		fmt.Fprintln(out, "cancelado")
	}
	return ok, nil
}

func (d destructive) list(w io.Writer) {
	for _, t := range d.Targets {
		fmt.Fprintf(w, "  %s\n", t)
	}
}

// addDestructiveFlags pendura as duas flags que todo comando destrutivo tem.
func addDestructiveFlags(cmd *cobra.Command, force, dryRun *bool) {
	cmd.Flags().BoolVarP(force, "force", "f", false, "não pedir confirmação")
	cmd.Flags().BoolVar(dryRun, "dry-run", false, "mostra o que seria apagado, sem apagar")
}

// askYesNo faz uma pergunta sim/não. Qualquer coisa diferente de "s"/"y"/"sim"
// conta como não.
func askYesNo(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [s/N]: ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "s", "sim", "y", "yes":
		return true, nil
	}
	return false, nil
}
