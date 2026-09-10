package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/huh/v2"

	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/term"
)

func interactive(in io.Reader, out io.Writer) bool {
	return term.IsTerminal(out)
}

func pickProfilePrompt(store *profile.Store, in io.Reader, out io.Writer) (string, error) {
	names, err := store.List()
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no profiles in %s — create one with: ocp new <profile>", store.Root)
	}
	current, _ := store.Current()
	options := make([]huh.Option[string], len(names))
	for i, name := range names {
		label := name
		if name == current {
			label += " * current"
		}
		if store.Strict(name) {
			label += " strict"
		}
		if store.DataIsolated(name) {
			label += " isolated"
		}
		options[i] = huh.NewOption(label, name)
	}
	var selected string
	err = huh.NewSelect[string]().Title("Choose a profile").Options(options...).Value(&selected).Height(10).Run()
	return selected, err
}

func askYesNoPrompt(in io.Reader, out io.Writer, question string) (bool, error) {
	var yes bool
	err := huh.NewConfirm().Title(question).Affirmative("Yes").Negative("No").Value(&yes).Run()
	return yes, err
}

func askYesNoFallback(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N]: ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes"), nil
}
