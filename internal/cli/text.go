package cli

// User-facing wording.
//
// Labels, pluralization and the sentences that depend on a kind live here, and
// not in package profile: they are the only part of ocp that would change if
// the language changed. The domain carries data — profile.EntriesNotFoundError
// says which names are missing, not how to tell someone about it — and this
// layer turns that into sentences.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nboliv/ocp/internal/profile"
)

// kindText holds the labels of a configuration kind.
type kindText struct {
	singular string
	plural   string
}

// kindTexts names the kinds declared in profile.AllKinds. A new kind shows up
// here with one line; without it, the messages come out with the kind's
// identifier — ugly, but nothing breaks.
var kindTexts = map[profile.Kind]kindText{
	profile.KindAgent:   {singular: "agent", plural: "agents"},
	profile.KindSkill:   {singular: "skill", plural: "skills"},
	profile.KindCommand: {singular: "command", plural: "commands"},
	profile.KindPlugin:  {singular: "plugin", plural: "plugins"},
}

func textFor(k profile.Kind) kindText {
	if t, ok := kindTexts[k]; ok {
		return t
	}
	return kindText{singular: string(k), plural: string(k)}
}

// n agrees the number with the kind: "1 skill", "3 skills".
func (t kindText) n(count int) string {
	return fmt.Sprintf("%d %s", count, pluralize(count, t.singular, t.plural))
}

// describe turns the errors the domain returns as data into the message the
// user sees. Errors of any other type pass through untouched.
func describe(err error) error {
	var missing *profile.EntriesNotFoundError
	if !errors.As(err, &missing) {
		return err
	}
	t := textFor(missing.Kind)
	msg := fmt.Sprintf("%s not found: %s", t.singular, strings.Join(missing.Missing, ", "))

	if len(missing.Available) == 0 {
		return fmt.Errorf("%s\nno %s in this profile", msg, t.plural)
	}
	return fmt.Errorf("%s\navailable %s:\n  %s",
		msg, t.plural, strings.Join(missing.Available, "\n  "))
}

// capitalize raises the first letter, for when a sentence starts with a label.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func pluralize(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

// count formats "1 profile" / "3 profiles".
func count(n int, singular, plural string) string {
	return fmt.Sprintf("%d %s", n, pluralize(n, singular, plural))
}
