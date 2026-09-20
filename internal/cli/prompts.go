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

// interactive reports whether a huh prompt may run. Both ends have to be a
// real terminal: huh reads the keyboard and writes the form, and a prompt
// against a pipe either hangs or fails. The writers go into the form
// explicitly, so what is checked here is what the form will use.
func interactive(in io.Reader, out io.Writer) bool {
	return term.IsTerminalReader(in) && term.IsTerminal(out)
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
	form := huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Choose a profile").
			Options(options...).
			Height(10).
			Value(&selected),
	)).WithInput(in).WithOutput(out)
	if err := form.Run(); err != nil {
		return "", err
	}
	return selected, nil
}

func askYesNoPrompt(in io.Reader, out io.Writer, question string) (bool, error) {
	var yes bool
	form := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title(question).
			Affirmative("Yes").
			Negative("No").
			Value(&yes),
	)).WithInput(in).WithOutput(out)
	if err := form.Run(); err != nil {
		return false, err
	}
	return yes, nil
}

func askYesNoFallback(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprintf(out, "%s [y/N]: ", question)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(line), "y") || strings.EqualFold(strings.TrimSpace(line), "yes"), nil
}

// createAnswers are the answers "ocp new", "ocp import" and "ocp clone" ask
// for when they run without arguments: the profile name and the two profile
// options. Source is the import source directory, which only "ocp import" has.
type createAnswers struct {
	name    string
	source  string
	isolate bool
	strict  bool
}

// askCreateForm asks what a creation command was not told on the command line.
// The answers arrive seeded — with the flags already given, or with the source
// profile's own choices in the clone — so the form shows the default and the
// user changes only what they mean to. askSource adds the import source field.
func askCreateForm(in io.Reader, out io.Writer, a createAnswers, askSource bool) (createAnswers, error) {
	fields := []huh.Field{
		huh.NewInput().
			Title("Profile name").
			Placeholder("backend").
			Value(&a.name).
			Validate(profile.ValidateName),
	}
	if askSource {
		fields = append(fields, huh.NewInput().
			Title("Import from").
			Description("OpenCode's global configuration directory").
			Value(&a.source))
	}
	fields = append(fields,
		huh.NewConfirm().
			Title("Isolate data?").
			Description(dataFlagHelp).
			Value(&a.isolate),
		huh.NewConfirm().
			Title("Strict mode?").
			Description(strictFlagHelp).
			Value(&a.strict),
	)

	form := huh.NewForm(huh.NewGroup(fields...)).WithInput(in).WithOutput(out)
	if err := form.Run(); err != nil {
		return createAnswers{}, err
	}
	a.name = strings.TrimSpace(a.name)
	a.source = strings.TrimSpace(a.source)
	return a, nil
}
