package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nboliv/ocp/internal/profile"
)

// writeGlobalSkill lays a skill under <home>/<rootRel>/skills/<name>/, the way
// a real global root holds one: a SKILL.md with frontmatter plus an extra file so
// the whole-tree copy can be told from a manifest-only one.
func writeGlobalSkill(t *testing.T, home, rootRel, name, description string) string {
	t.Helper()
	dir := filepath.Join(home, rootRel, "skills", name)
	write(t, filepath.Join(dir, profile.SkillFile),
		"---\nname: "+name+"\ndescription: "+description+"\n---\n\nbody\n")
	write(t, filepath.Join(dir, "assets", "extra.txt"), description+"\n")
	return dir
}

func (h *harness) addSkillHome(t *testing.T) string {
	t.Helper()
	h.home = t.TempDir()
	return h.home
}

func TestSkillAddCopiesWholeTree(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	src := writeGlobalSkill(t, home, ".claude", "deploy", "Publishes the app")
	h.mustRun("new", "backend")

	out := h.mustRun("skills", "add", "backend", "deploy")

	dest := filepath.Join(h.store.Path("backend"), profile.SkillsDir, "deploy")
	if !strings.Contains(out, src) || !strings.Contains(out, dest) {
		t.Errorf("output %q should name both %q and %q", out, src, dest)
	}
	data, err := os.ReadFile(filepath.Join(dest, "assets", "extra.txt"))
	if err != nil || string(data) != "Publishes the app\n" {
		t.Errorf("the whole tree was not copied: %q (%v)", data, err)
	}
}

func TestSkillAddListedWithDescription(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "Publishes the app")
	h.mustRun("new", "backend")

	h.mustRun("skills", "add", "backend", "deploy")

	out := h.mustRun("skills", "backend")
	if !strings.Contains(out, "deploy") || !strings.Contains(out, "Publishes the app") {
		t.Errorf("skills = %q, the copy is not listed with its description", out)
	}
}

// A name in exactly one root is added with no source choice.
func TestSkillAddSingleRootNeedsNoChoice(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".agents", "solo", "the only one")
	h.mustRun("new", "backend")

	if out := h.mustRun("skills", "add", "backend", "solo"); !strings.Contains(out, "added solo") {
		t.Errorf("output = %q", out)
	}
}

func TestSkillAddCollisionFails(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	a := writeGlobalSkill(t, home, ".claude", "graphify", "one")
	b := writeGlobalSkill(t, home, ".agents", "graphify", "two")
	h.mustRun("new", "backend")

	_, err := h.run("skills", "add", "backend", "graphify")
	if err == nil {
		t.Fatal("a name in more than one root should fail non-interactively")
	}
	for _, path := range []string{a, b} {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("error %q does not list candidate %q", err, path)
		}
	}
	if _, statErr := os.Stat(filepath.Join(h.store.Path("backend"), profile.SkillsDir, "graphify")); !os.IsNotExist(statErr) {
		t.Error("a colliding add copied something")
	}
}

func TestSkillAddFromResolves(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "graphify", "one")
	b := writeGlobalSkill(t, home, ".agents", "graphify", "two")
	h.mustRun("new", "backend")

	h.mustRun("skills", "add", "backend", "--from", b)

	dest := filepath.Join(h.store.Path("backend"), profile.SkillsDir, "graphify")
	data, err := os.ReadFile(filepath.Join(dest, profile.SkillFile))
	if err != nil || !strings.Contains(string(data), "two") {
		t.Errorf("--from copied the wrong candidate: %q (%v)", data, err)
	}
}

func TestSkillAddFromRejectsUnknown(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "graphify", "one")
	h.mustRun("new", "backend")

	_, err := h.run("skills", "add", "backend", "--from", filepath.Join(home, "nowhere"))
	if err == nil {
		t.Fatal("a --from path that is not a candidate should be rejected")
	}
	if _, statErr := os.Stat(filepath.Join(h.store.Path("backend"), profile.SkillsDir, "graphify")); !os.IsNotExist(statErr) {
		t.Error("a rejected --from copied something")
	}
}

func TestSkillAddSkipsExisting(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "new")
	h.mustRun("new", "backend")
	dest := filepath.Join(h.store.Path("backend"), profile.SkillsDir, "deploy")
	write(t, filepath.Join(dest, profile.SkillFile), "---\nname: deploy\n---\n\nmine\n")

	out := h.mustRun("skills", "add", "backend", "deploy")
	if !strings.Contains(out, "skipped deploy") {
		t.Errorf("output = %q, an existing skill should be skipped", out)
	}
	data, _ := os.ReadFile(filepath.Join(dest, profile.SkillFile))
	if !strings.Contains(string(data), "mine") {
		t.Errorf("the existing skill was overwritten: %q", data)
	}
}

func TestSkillAddForceReplaces(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "from the root")
	h.mustRun("new", "backend")
	dest := filepath.Join(h.store.Path("backend"), profile.SkillsDir, "deploy")
	write(t, filepath.Join(dest, "stale.txt"), "old\n")

	h.mustRun("skills", "add", "backend", "--force", "deploy")

	if _, err := os.Stat(filepath.Join(dest, "stale.txt")); !os.IsNotExist(err) {
		t.Error("--force left the stale file behind")
	}
	data, err := os.ReadFile(filepath.Join(dest, profile.SkillFile))
	if err != nil || !strings.Contains(string(data), "from the root") {
		t.Errorf("--force did not replace the skill: %q (%v)", data, err)
	}
}

// AC-9: one row per source, labelled "name (source)".
func TestSkillOptionLabels(t *testing.T) {
	c := profile.Candidate{Name: "graphify", Dir: "/home/u/.claude/skills/graphify"}
	if got, want := skillLabel(c), "graphify (/home/u/.claude/skills/graphify)"; got != want {
		t.Errorf("label = %q, want %q", got, want)
	}
}

// A --from path selects one skill on its own; pairing it with a name is
// rejected rather than silently ignoring one of them.
func TestSkillAddFromWithNameRejected(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "Publishes")
	h.mustRun("new", "backend")

	path := filepath.Join(home, ".claude", "skills", "deploy")
	if _, err := h.run("skills", "add", "backend", "deploy", "--from", path); err == nil {
		t.Fatal("--from combined with a name should be rejected")
	}
}

// AC-10: no name and no terminal prompts nothing and says what is available.
func TestSkillAddNoNameNonTTY(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "Publishes")
	h.mustRun("new", "backend")

	_, err := h.run("skills", "add", "backend")
	if err == nil {
		t.Fatal("no name without a terminal should fail with a message")
	}
	if !strings.Contains(err.Error(), "deploy") {
		t.Errorf("error %q should list the available skills", err)
	}
}

// AC-12: the global roots are never modified; only the profile changes.
func TestSkillAddDoesNotTouchRoots(t *testing.T) {
	h := newHarness(t)
	home := h.addSkillHome(t)
	writeGlobalSkill(t, home, ".claude", "deploy", "Publishes")
	h.mustRun("new", "backend")
	before := homeTree(t, home)

	h.mustRun("skills", "add", "backend", "deploy")

	if after := homeTree(t, home); after != before {
		t.Errorf("the global roots changed:\n before %s\n after  %s", before, after)
	}
}

// homeTree fingerprints every path, mode and byte size under the fake home.
func homeTree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		fmt.Fprintf(&b, "%s:%s:%d\n", rel, info.Mode(), info.Size())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}
