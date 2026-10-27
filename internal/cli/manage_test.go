package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// seed creates a profile with one item of each kind.
func (h *harness) seed(name string) string {
	h.t.Helper()
	h.mustRun("new", name)
	dir := h.store.Path(name)
	write(h.t, filepath.Join(dir, profile.AgentDir, "reviewer.md"),
		"---\nname: reviewer\ndescription: Reviews PRs\n---\n")
	write(h.t, filepath.Join(dir, profile.SkillsDir, "deploy", profile.SkillFile),
		"---\nname: deploy\ndescription: Publishes\n---\n")
	write(h.t, filepath.Join(dir, profile.CommandDir, "commit.md"),
		"---\ndescription: Commits\n---\n")
	write(h.t, filepath.Join(dir, profile.PluginDir, "hooks.ts"), "export default {}\n")
	return dir
}

func TestCommandsListing(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	out := h.mustRun("commands", "backend")
	if !strings.Contains(out, "commit") || !strings.Contains(out, "Commits") {
		t.Errorf("commands = %q", out)
	}

	h2 := newHarness(t)
	h2.mustRun("new", "empty")
	if out := h2.mustRun("commands", "empty"); !strings.Contains(out, "no commands") {
		t.Errorf("commands on an empty profile = %q", out)
	}
}

func TestKindRemoveCommands(t *testing.T) {
	tests := []struct {
		kind    string
		name    string
		gone    string
		summary string
	}{
		{"agents", "reviewer", filepath.Join(profile.AgentDir, "reviewer.md"), "1 agent removed"},
		{"skills", "deploy", filepath.Join(profile.SkillsDir, "deploy"), "1 skill removed"},
		{"commands", "commit", filepath.Join(profile.CommandDir, "commit.md"), "1 command removed"},
		{"plugins", "hooks", filepath.Join(profile.PluginDir, "hooks.ts"), "1 plugin removed"},
	}
	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			dir := h.seed("backend")

			// -f: without it the deletion asks for confirmation, and the
			// harness's empty stdin would cancel it.
			out := h.mustRun(tc.kind, "rm", "backend", tc.name, "-f")
			path := filepath.Join(dir, tc.gone)
			if !strings.Contains(out, "removed "+path) {
				t.Errorf("output = %q, missing %q", out, "removed "+path)
			}
			if !strings.Contains(out, tc.summary+` from "backend"`) {
				t.Errorf("output = %q, missing the summary", out)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("%s still exists", tc.gone)
			}
			// The other kinds are still intact.
			for _, other := range tests {
				if other.kind == tc.kind {
					continue
				}
				if _, err := os.Stat(filepath.Join(dir, other.gone)); err != nil {
					t.Errorf("%s was removed along with it: %v", other.gone, err)
				}
			}
		})
	}
}

func TestKindRemoveMissingSuggests(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	_, err := h.run("agents", "rm", "backend", "ghost")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"ghost", "reviewer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

// The wording of the messages belongs to the CLI: the domain returns which
// names were missing (profile.EntriesNotFoundError) and text.go turns that into
// a sentence naming the kind.
func TestKindRemoveMessagesNameTheKind(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	// "ocp new" already creates the main agent, so the profile is only really
	// empty after the clear.
	h.mustRun("new", "empty")
	h.mustRun("clear", "empty", "--force")

	for _, tc := range []struct {
		name  string
		args  []string
		wants []string
	}{
		{
			name:  "agent with suggestions",
			args:  []string{"agents", "rm", "backend", "ghost"},
			wants: []string{"agent not found: ghost", "available agents:", "reviewer"},
		},
		{
			name:  "skill with suggestions",
			args:  []string{"skills", "rm", "backend", "ghost"},
			wants: []string{"skill not found: ghost", "available skills:", "deploy"},
		},
		{
			name:  "profile with no agents at all",
			args:  []string{"agents", "rm", "empty", "ghost"},
			wants: []string{"agent not found: ghost", "no agents in this profile"},
		},
		{
			name:  "profile with no skills at all",
			args:  []string{"skills", "rm", "empty", "ghost"},
			wants: []string{"skill not found: ghost", "no skills in this profile"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.run(tc.args...)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err.Error(), want)
				}
			}
		})
	}
}

func TestKindRemoveMissingProfile(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	if _, err := h.run("skills", "rm", "nope", "deploy"); err == nil {
		t.Fatal("expected an error")
	} else if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %q", err.Error())
	}
}

// With no name and no terminal there is no picker to show: the command prompts
// nothing and exits with an error naming what could have been removed.
func TestKindRemoveNoNameNonTTY(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	out, err := h.run("agents", "rm", "backend")
	if err == nil {
		t.Fatal("rm with no name and no terminal should fail")
	}
	if out != "" {
		t.Errorf("it should not prompt: output = %q", out)
	}
	for _, want := range []string{"give the agents to remove", "available: backend, reviewer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err.Error(), want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, profile.AgentDir, "reviewer.md")); statErr != nil {
		t.Errorf("a failed rm removed something: %v", statErr)
	}
}

func TestKindRemoveNoNameEmptyProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")

	if _, err := h.run("skills", "rm", "backend"); err == nil {
		t.Fatal("expected an error")
	} else if !strings.Contains(err.Error(), "no skills in this profile") {
		t.Errorf("error = %q", err.Error())
	}
}

// A name that does not exist fails before anything is asked — even a "yes"
// waiting on stdin cannot let the other names through.
func TestKindRemoveMissingDeletesNothing(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	h.stdin.WriteString("y\n")
	_, err := h.run("agents", "rm", "backend", "reviewer", "ghost")
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"ghost", "reviewer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(dir, profile.AgentDir, "reviewer.md")); statErr != nil {
		t.Errorf("the matched name was removed despite the missing one: %v", statErr)
	}
}

func TestKindRemoveAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	h.stdin.WriteString("n\n")
	out := h.mustRun("agents", "rm", "backend", "reviewer")
	if !strings.Contains(out, "cancelled") {
		t.Errorf("output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, profile.AgentDir, "reviewer.md")); err != nil {
		t.Errorf("a cancelled rm removed something: %v", err)
	}

	h.stdin.WriteString("y\n")
	out = h.mustRun("agents", "rm", "backend", "reviewer")
	if !strings.Contains(out, "removed") {
		t.Errorf("output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, profile.AgentDir, "reviewer.md")); !os.IsNotExist(err) {
		t.Error("a confirmed rm did not remove it")
	}
}

// --dry-run shows and never asks, so it stays usable from a script with no
// terminal at all.
func TestKindRemoveDryRun(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")
	path := filepath.Join(dir, profile.AgentDir, "reviewer.md")

	out := h.mustRun("agents", "rm", "backend", "reviewer", "--dry-run")
	for _, want := range []string{"would be deleted", path, "nothing was deleted (--dry-run)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output = %q, missing %q", out, want)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("--dry-run deleted something: %v", err)
	}
}

// AC-1: the picker rows reuse the listing's two columns, name first.
func TestKindRemoveLabel(t *testing.T) {
	dir := "/profiles/backend"
	agent := profile.Entry{Name: "reviewer", Description: "Reviews PRs", Path: filepath.Join(dir, "agents", "reviewer.md")}
	if got, want := entryLabel(agent, dir), "reviewer — Reviews PRs"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
	plugin := profile.Entry{Kind: profile.KindPlugin, Name: "hooks", Path: filepath.Join(dir, "plugins", "hooks.ts")}
	if got, want := entryLabel(plugin, dir), "hooks — plugins/hooks.ts"; got != want {
		t.Errorf("plugin label = %q, want %q", got, want)
	}
}

// The picker needs a terminal; the seam stands in for the choice so the flow
// after it — an empty selection, the confirmation, the deletion — is
// exercised for real.
func TestKindRemoveEmptySelection(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")
	withPicker(t, func(*cobra.Command, string, string, profile.Kind, kindText) ([]profile.Entry, error) {
		return nil, nil
	})

	out := h.mustRun("agents", "rm", "backend")
	if !strings.Contains(out, "no agents selected") {
		t.Errorf("output = %q", out)
	}
	if _, err := os.Stat(filepath.Join(dir, profile.AgentDir, "reviewer.md")); err != nil {
		t.Errorf("an empty selection removed something: %v", err)
	}
}

func TestKindRemovePickedEntriesAreDeleted(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")
	withPicker(t, func(_ *cobra.Command, _, dir string, k profile.Kind, _ kindText) ([]profile.Entry, error) {
		entries, err := profile.List(dir, k)
		if err != nil {
			return nil, err
		}
		var chosen []profile.Entry
		for _, e := range entries {
			if e.Name == "reviewer" {
				chosen = append(chosen, e)
			}
		}
		return chosen, nil
	})

	h.stdin.WriteString("y\n")
	out := h.mustRun("agents", "rm", "backend")
	path := filepath.Join(dir, profile.AgentDir, "reviewer.md")
	if !strings.Contains(out, "removed "+path) || !strings.Contains(out, `1 agent removed from "backend"`) {
		t.Errorf("output = %q", out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the picked entry was not removed")
	}
}

// withPicker swaps the real chooseEntries for one the tests can drive: the
// picker itself needs a terminal, everything after the choice does not.
func withPicker(t *testing.T, fn func(*cobra.Command, string, string, profile.Kind, kindText) ([]profile.Entry, error)) {
	t.Helper()
	restore := chooseEntries
	chooseEntries = fn
	t.Cleanup(func() { chooseEntries = restore })
}

// AC-9: the deletion never reaches beyond the profile it was pointed at.
func TestKindRemoveTouchesOnlyTheProfile(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	other := h.seed("other")

	for _, args := range [][]string{
		{"agents", "rm", "backend", "reviewer", "-f"},
		{"skills", "rm", "backend", "deploy", "-f"},
		{"commands", "rm", "backend", "commit", "-f"},
		{"plugins", "rm", "backend", "hooks", "-f"},
	} {
		out := h.mustRun(args...)
		for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
			if path, ok := strings.CutPrefix(line, "removed "); ok {
				if !strings.HasPrefix(path, h.store.Path("backend")) {
					t.Errorf("removed a path outside the profile: %q", path)
				}
			}
		}
	}

	for _, gone := range []string{
		filepath.Join(profile.AgentDir, "reviewer.md"),
		filepath.Join(profile.SkillsDir, "deploy"),
		filepath.Join(profile.CommandDir, "commit.md"),
		filepath.Join(profile.PluginDir, "hooks.ts"),
	} {
		if _, err := os.Stat(filepath.Join(other, gone)); err != nil {
			t.Errorf("the other profile lost %s: %v", gone, err)
		}
	}
}

func TestClearCommand(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	out := h.mustRun("clear", "backend", "-f")
	if !strings.Contains(out, "removed") {
		t.Errorf("output = %q", out)
	}
	for _, k := range profile.AllKinds {
		if entries, _ := profile.List(dir, k); len(entries) != 0 {
			t.Errorf("%s still has items: %+v", k, entries)
		}
	}
	// The profile and the opencode.json stay.
	if !h.store.Exists("backend") {
		t.Error("clear deleted the profile")
	}
	if _, err := os.Stat(filepath.Join(dir, profile.ConfigFile)); err != nil {
		t.Errorf("clear deleted the opencode.json: %v", err)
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
		t.Errorf("agents = %+v, they should survive", entries)
	}
	if entries, _ := profile.List(dir, profile.KindCommand); len(entries) != 1 {
		t.Errorf("commands = %+v, they should survive", entries)
	}
}

func TestClearOnlyRejectsUnknownKind(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	if _, err := h.run("clear", "backend", "-f", "--only", "mcp"); err == nil {
		t.Fatal("an unknown kind should fail")
	}
}

func TestClearAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	dir := h.seed("backend")

	h.stdin.WriteString("n\n")
	out := h.mustRun("clear", "backend")
	if !strings.Contains(out, "cancelled") {
		t.Errorf("output = %q", out)
	}
	if entries, _ := profile.List(dir, profile.KindAgent); len(entries) != 2 {
		t.Error("a cancelled clear must not remove anything")
	}

	h.stdin.WriteString("y\n")
	h.mustRun("clear", "backend")
	if entries, _ := profile.List(dir, profile.KindAgent); len(entries) != 0 {
		t.Error("a confirmed clear should have removed them")
	}
}

func TestClearOnEmptyProfile(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "empty")
	h.mustRun("agents", "rm", "empty", "empty", "-f")

	out := h.mustRun("clear", "empty")
	if !strings.Contains(out, "nothing to remove") {
		t.Errorf("output = %q", out)
	}
}

func TestRemoveProfileCommand(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	h.mustRun("new", "frontend")

	// Builds the shadow HOME by running the profile once.
	h.mustRun("open", "backend")
	shadow := h.store.HomePath("backend")
	if _, err := os.Stat(shadow); err != nil {
		t.Fatalf("the shadow HOME was not built: %v", err)
	}

	h.mustRun("rm", "backend", "-f")

	if h.store.Exists("backend") {
		t.Error("the profile was not removed")
	}
	if _, err := os.Stat(shadow); !os.IsNotExist(err) {
		t.Error("the shadow HOME was not removed along with it")
	}
	if !h.store.Exists("frontend") {
		t.Error("rm deleted the wrong profile")
	}
	if _, err := h.run("current"); err == nil {
		t.Error("current should have been cleared")
	}
}

func TestRemoveProfileAsksForConfirmation(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")

	h.stdin.WriteString("n\n")
	out := h.mustRun("rm", "backend")
	if !strings.Contains(out, "cancelled") {
		t.Errorf("output = %q", out)
	}
	if !h.store.Exists("backend") {
		t.Fatal("a cancelled rm deleted the profile")
	}

	h.stdin.WriteString("y\n")
	h.mustRun("rm", "backend")
	if h.store.Exists("backend") {
		t.Error("a confirmed rm did not delete the profile")
	}
}

func TestRemoveProfileIsAllOrNothing(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "backend")
	h.mustRun("new", "frontend")

	// "ghost" does not exist: nothing may be deleted.
	if _, err := h.run("rm", "backend", "ghost", "-f"); err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"backend", "frontend"} {
		if !h.store.Exists(name) {
			t.Errorf("profile %q was deleted despite the error", name)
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
		t.Errorf("profiles = %v, want [c]", names)
	}
}

func TestImportCommand(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), `{"plugin":["superpowers"]}`)
	write(t, filepath.Join(src, "agents", "commit.md"), "---\nname: commit\ndescription: Commits\n---\n")
	write(t, filepath.Join(src, "node_modules", "x", "index.js"), "// heavy")

	out := h.mustRun("import", "lab", "--from", src)
	if !strings.Contains(out, "node_modules") {
		t.Errorf("the output should report what was skipped: %q", out)
	}

	dir := h.store.Path("lab")
	if _, err := os.Stat(filepath.Join(dir, "node_modules")); !os.IsNotExist(err) {
		t.Error("node_modules was copied")
	}
	if got := h.mustRun("agents", "lab"); !strings.Contains(got, "commit") {
		t.Errorf("imported agents = %q", got)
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
		t.Fatal("a duplicate import should fail")
	}
}

func TestImportedProfileIsUsable(t *testing.T) {
	h := newHarness(t)
	src := filepath.Join(t.TempDir(), "opencode")
	write(t, filepath.Join(src, profile.ConfigFile), "{}")
	write(t, filepath.Join(src, "skills", "graphify", profile.SkillFile), "---\nname: graphify\n---\n")

	h.mustRun("import", "lab", "--from", src)
	h.mustRun("open", "lab")

	// The imported profile also runs isolated.
	shadow := h.launcher.envValue("HOME")
	target, err := os.Readlink(filepath.Join(shadow, ".config", "opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if want := h.store.Path("lab"); target != want {
		t.Errorf(".config/opencode -> %q, want %q", target, want)
	}
	if got := h.mustRun("skills", "lab"); !strings.Contains(got, "graphify") {
		t.Errorf("skills = %q", got)
	}
}

func TestRemoveCompletionSuggestsItems(t *testing.T) {
	h := newHarness(t)
	h.seed("backend")
	env := &Env{Store: h.store, Launcher: h.launcher}
	root := NewRootCmd(env)

	// The first argument: profiles.
	got, _ := completeKindRemove(env, profile.KindAgent)(root, nil, "")
	if strings.Join(got, ",") != "backend" {
		t.Errorf("profile completion = %v", got)
	}

	// From the second on: that profile's items, without repeating the ones
	// already chosen.
	got, _ = completeKindRemove(env, profile.KindAgent)(root, []string{"backend"}, "")
	if strings.Join(got, ",") != "backend,reviewer" {
		t.Errorf("agent completion = %v", got)
	}
	got, _ = completeKindRemove(env, profile.KindAgent)(root, []string{"backend", "reviewer"}, "")
	if strings.Join(got, ",") != "backend" {
		t.Errorf("completion did not filter out the already chosen one: %v", got)
	}
	got, _ = completeKindRemove(env, profile.KindSkill)(root, []string{"backend"}, "dep")
	if strings.Join(got, ",") != "deploy" {
		t.Errorf("skill completion = %v", got)
	}

	// A missing profile must not blow up.
	got, directive := completeKindRemove(env, profile.KindAgent)(root, []string{"nope"}, "")
	if len(got) != 0 || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("completion for a missing profile = %v, %v", got, directive)
	}
}
