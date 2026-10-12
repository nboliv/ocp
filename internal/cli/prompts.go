package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/huh/v2"

	"github.com/nboliv/ocp/internal/launch"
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

// profileOption is one row of the picker, built from the domain before any huh
// type exists. Keeping it primitive is what lets the labels be tested without a
// terminal — and what keeps *profile.Store out of huh's callbacks.
type profileOption struct {
	name     string
	current  bool
	strict   bool
	isolated bool
	engine   string
}

// optionsFromStore reads the list once and turns it into the picker's data.
func optionsFromStore(store *profile.Store, names []string, current string) []profileOption {
	opts := make([]profileOption, 0, len(names))
	for _, n := range names {
		opts = append(opts, profileOption{
			name:     n,
			current:  n == current,
			strict:   store.Strict(n),
			isolated: store.DataIsolated(n),
			engine:   launch.Engine(store, n),
		})
	}
	return opts
}

// label renders the option: the name, a marker for the current profile, and the
// modes in parentheses.
func (o profileOption) label() string {
	label := o.name
	if o.current {
		label += " * current"
	}
	marks := []string{o.engine}
	if o.strict {
		marks = append(marks, "strict")
	}
	if o.isolated {
		marks = append(marks, "isolated")
	}
	if len(marks) > 0 {
		label += " (" + strings.Join(marks, ", ") + ")"
	}
	return label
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
	options := make([]huh.Option[string], 0, len(names))
	for _, o := range optionsFromStore(store, names, current) {
		options = append(options, huh.NewOption(o.label(), o.name).Selected(o.current))
	}
	var selected string
	form := huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Choose a profile").
			Options(options...).
			Height(10).
			Value(&selected),
	)).WithInput(in).WithOutput(out).WithTheme(ocpTheme)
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
	)).WithInput(in).WithOutput(out).WithTheme(ocpTheme)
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
	engine  string
}

// askCreateForm asks what a creation command was not told on the command line.
// The answers arrive seeded — with the flags already given, or with the source
// profile's own choices in the clone — so the form shows the default and the
// user changes only what they mean to. askSource adds the import source field.
func askCreateForm(in io.Reader, out io.Writer, a createAnswers, askSource bool) (createAnswers, error) {
	if a.engine == "" {
		// Default to what the binary in use actually is, so a fresh profile is
		// not born pinned to the wrong engine.
		a.engine = launch.DefaultEngine()
	}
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
		huh.NewSelect[string]().
			Title("OpenCode engine").
			Options(
				huh.NewOption("V1", profile.EngineV1),
				huh.NewOption("V2 (private service state)", profile.EngineV2),
			).
			Value(&a.engine),
		huh.NewConfirm().
			Title("Isolate data?").
			Description(dataFlagHelp).
			Value(&a.isolate),
		huh.NewConfirm().
			Title("Strict mode?").
			Description(strictFlagHelp).
			Value(&a.strict),
	)

	form := huh.NewForm(huh.NewGroup(fields...)).WithInput(in).WithOutput(out).WithTheme(ocpTheme)
	if err := form.Run(); err != nil {
		return createAnswers{}, err
	}
	a.name = strings.TrimSpace(a.name)
	a.source = strings.TrimSpace(a.source)
	return a, nil
}
