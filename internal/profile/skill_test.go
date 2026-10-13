package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeTree(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// globalSkill lays a skill at <root>/skills/<name>/ with a SKILL.md and one
// extra file, the way a real global root holds one.
func globalSkill(t *testing.T, root, name, description string) string {
	t.Helper()
	dir := filepath.Join(root, "skills", name)
	writeTree(t, filepath.Join(dir, SkillFile),
		"---\nname: "+name+"\ndescription: "+description+"\n---\n\nbody\n")
	writeTree(t, filepath.Join(dir, "assets", "extra.txt"), "payload\n")
	return dir
}

func TestResolveSkillsFiltersAndRoots(t *testing.T) {
	home := t.TempDir()
	roots := []string{
		filepath.Join(home, ".config", "opencode"),
		filepath.Join(home, ".opencode"),
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".agents"),
	}
	// One skill in each form of the root; a directory with no SKILL.md in
	// another; and a skill in the working directory, which must be ignored.
	want := map[string]string{
		"from-config":   globalSkill(t, roots[0], "from-config", "in config"),
		"from-opencode": globalSkill(t, roots[1], "from-opencode", "in dot opencode"),
		"from-claude":   globalSkill(t, roots[2], "from-claude", "in claude"),
		"from-agents":   globalSkill(t, roots[3], "from-agents", "in agents"),
	}
	// .opencode uses the singular "skill" directory too.
	writeTree(t, filepath.Join(roots[1], "skill", "singular", SkillFile), "---\nname: singular\n---\n")
	want["singular"] = filepath.Join(roots[1], "skill", "singular")
	// No SKILL.md: not a skill.
	writeTree(t, filepath.Join(roots[2], "skills", "incomplete", "notes.md"), "x")

	cwd := t.TempDir()
	writeTree(t, filepath.Join(cwd, ".claude", "skills", "cwd-only", SkillFile), "---\nname: cwd-only\n---\n")
	chdir(t, cwd)

	got, err := DiscoverSkills(roots)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, c := range got {
		found[c.Name] = c.Dir
	}
	for name, dir := range want {
		if found[name] != dir {
			t.Errorf("candidate %q = %q, want %q", name, found[name], dir)
		}
	}
	if _, ok := found["incomplete"]; ok {
		t.Error("a directory without SKILL.md was offered")
	}
	if _, ok := found["cwd-only"]; ok {
		t.Error("a skill from the working directory was offered")
	}
}

func TestResolveSkillsByName(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".claude")
	dir := globalSkill(t, root, "deploy", "Publishes")
	// Frontmatter name differs from the directory name: accepted as an alias.
	writeTree(t, filepath.Join(root, "skills", "aliasdir", SkillFile),
		"---\nname: odd-name\n---\n")

	t.Run("directory name", func(t *testing.T) {
		got, err := ResolveSkills([]string{root}, []string{"deploy"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Dir != dir {
			t.Errorf("got = %+v, want %s", got, dir)
		}
	})
	t.Run("frontmatter alias", func(t *testing.T) {
		got, err := ResolveSkills([]string{root}, []string{"odd-name"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Name != "aliasdir" {
			t.Errorf("got = %+v, want the aliasdir candidate", got)
		}
	})
	t.Run("missing name", func(t *testing.T) {
		_, err := ResolveSkills([]string{root}, []string{"ghost"}, "")
		var nf *SkillNotFoundError
		if !errors.As(err, &nf) {
			t.Fatalf("error = %T (%v), want *SkillNotFoundError", err, err)
		}
		if !strings.Contains(err.Error(), "ghost") || !strings.Contains(err.Error(), "deploy") {
			t.Errorf("error %q does not name the miss and the options", err)
		}
	})
}

func TestResolveSkillsCollisionRequiresSource(t *testing.T) {
	home := t.TempDir()
	rootA := filepath.Join(home, ".claude")
	rootB := filepath.Join(home, ".agents")
	a := globalSkill(t, rootA, "graphify", "one")
	b := globalSkill(t, rootB, "graphify", "two")

	_, err := ResolveSkills([]string{rootA, rootB}, []string{"graphify"}, "")
	var amb *SkillAmbiguousError
	if !errors.As(err, &amb) {
		t.Fatalf("error = %T (%v), want *SkillAmbiguousError", err, err)
	}
	for _, path := range []string{a, b} {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("error %q does not list candidate %s", err, path)
		}
	}

	// The same name resolves once a source is given.
	got, err := ResolveSkills([]string{rootA, rootB}, nil, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Dir != b {
		t.Errorf("--from %s gave %+v", b, got)
	}

	// A path that is not a candidate is rejected.
	if _, err := ResolveSkills([]string{rootA, rootB}, nil, filepath.Join(home, "nope")); err == nil {
		t.Error("an unknown --from path was accepted")
	}
}

// ResolveSkills is the single source of truth for both paths: no names returns
// exactly what was discovered, and each name resolves to a member of that set.
func TestResolveSkillsIsTerminalFree(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".claude")
	globalSkill(t, root, "a", "one")
	globalSkill(t, root, "b", "two")

	all, err := ResolveSkills([]string{root}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	discovered, err := DiscoverSkills([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(discovered) {
		t.Fatalf("no-name set = %d, discovered = %d", len(all), len(discovered))
	}
	for _, c := range all {
		one, err := ResolveSkills([]string{root}, []string{c.Name}, "")
		if err != nil || len(one) != 1 || one[0].Dir != c.Dir {
			t.Errorf("name %q resolved to %+v (%v), want %+v", c.Name, one, err, c)
		}
	}
}

func TestAddSkillsCopiesWholeTree(t *testing.T) {
	src := globalSkill(t, filepath.Join(t.TempDir(), ".claude"), "deploy", "Publishes")
	root := t.TempDir()
	profileDir := filepath.Join(root, "backend")
	if err := os.MkdirAll(filepath.Join(profileDir, SkillsDir), 0o755); err != nil {
		t.Fatal(err)
	}

	results, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: src}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Skipped {
		t.Fatalf("results = %+v", results)
	}
	dest := filepath.Join(profileDir, SkillsDir, "deploy")
	if results[0].Dest != dest {
		t.Errorf("dest = %q, want %q", results[0].Dest, dest)
	}
	if results[0].Source != src {
		t.Errorf("source = %q, want %q", results[0].Source, src)
	}
	// Every file, not just SKILL.md.
	if _, err := os.Stat(filepath.Join(dest, SkillFile)); err != nil {
		t.Errorf("SKILL.md missing: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "assets", "extra.txt"))
	if err != nil || string(data) != "payload\n" {
		t.Errorf("extra file = %q (%v)", data, err)
	}
}

func TestAddSkillsSkipsExisting(t *testing.T) {
	src := globalSkill(t, filepath.Join(t.TempDir(), ".claude"), "deploy", "new")
	profileDir := t.TempDir()
	dest := filepath.Join(profileDir, SkillsDir, "deploy")
	writeTree(t, filepath.Join(dest, SkillFile), "---\nname: deploy\n---\n\nmine\n")

	results, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: src}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !results[0].Skipped {
		t.Fatalf("results = %+v, want a skip", results)
	}
	data, _ := os.ReadFile(filepath.Join(dest, SkillFile))
	if !strings.Contains(string(data), "mine") {
		t.Errorf("the existing skill was overwritten: %q", data)
	}
}

func TestAddSkillsForceReplaces(t *testing.T) {
	src := globalSkill(t, filepath.Join(t.TempDir(), ".claude"), "deploy", "new")
	profileDir := t.TempDir()
	dest := filepath.Join(profileDir, SkillsDir, "deploy")
	writeTree(t, filepath.Join(dest, "stale.txt"), "old\n")

	results, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: src}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Skipped {
		t.Fatalf("results = %+v", results)
	}
	if _, err := os.Stat(filepath.Join(dest, "stale.txt")); !os.IsNotExist(err) {
		t.Error("--force left the stale file behind")
	}
	if _, err := os.Stat(filepath.Join(dest, SkillFile)); err != nil {
		t.Errorf("the source did not replace the target: %v", err)
	}
	// The parked copy is cleaned up: only the one skill remains.
	entries, err := os.ReadDir(filepath.Join(profileDir, SkillsDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "deploy" {
		t.Errorf("--force left extra entries: %v", entries)
	}
}

// A backup left by an earlier failure is a recovery copy, and the destination's
// own name is not reserved: a later --force add must disturb neither.
func TestAddSkillsForceKeepsEarlierBackup(t *testing.T) {
	src := globalSkill(t, filepath.Join(t.TempDir(), ".claude"), "deploy", "from the root")
	profileDir := t.TempDir()
	skills := filepath.Join(profileDir, SkillsDir)

	// A recovery copy in the shape replaceDir actually leaves on a failed
	// restore (<container>/skill/), and an unrelated entry at the path the
	// fixed-backup implementation would have cleared.
	recovery := filepath.Join(skills, ".ocp-old-previous", "skill", SkillFile)
	twin := filepath.Join(skills, ".deploy.ocp-old", "keep.txt")
	writeTree(t, recovery, "---\nname: deploy\n---\n\nold\n")
	writeTree(t, twin, "do not touch\n")
	writeTree(t, filepath.Join(skills, "deploy", SkillFile), "---\nname: deploy\n---\n\nmine\n")

	if _, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: src}}, true); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{recovery, twin} {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("a pre-existing entry was disturbed: %v", err)
		}
	}
	data, _ := os.ReadFile(filepath.Join(skills, "deploy", SkillFile))
	if !strings.Contains(string(data), "from the root") {
		t.Errorf("the skill was not replaced: %q", data)
	}
}

// A skill directory that is itself a symlink in the global root is copied as the
// tree it points at, not recreated as a link back into the machine's config.
func TestAddSkillsFollowsSymlinkedSource(t *testing.T) {
	real := globalSkill(t, filepath.Join(t.TempDir(), ".claude"), "deploy", "Publishes")
	link := filepath.Join(t.TempDir(), "linked-deploy")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unsupported here: %v", err)
	}

	profileDir := t.TempDir()
	if _, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: link}}, false); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(profileDir, SkillsDir, "deploy")
	info, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Error("a symlinked source was copied as a symlink, not as a tree")
	}
	if _, err := os.Stat(filepath.Join(dest, "assets", "extra.txt")); err != nil {
		t.Errorf("the tree was not copied: %v", err)
	}
}

func TestAddSkillsDuplicateDestinationFails(t *testing.T) {
	profileDir := t.TempDir()
	err := addTwo(t, profileDir)
	if err == nil {
		t.Fatal("two candidates with the same destination were accepted")
	}
	if _, statErr := os.Stat(filepath.Join(profileDir, SkillsDir)); !os.IsNotExist(statErr) {
		t.Error("a rejected add still wrote into the profile")
	}
}

func addTwo(t *testing.T, profileDir string) error {
	t.Helper()
	a := globalSkill(t, filepath.Join(t.TempDir(), "a"), "same", "one")
	b := globalSkill(t, filepath.Join(t.TempDir(), "b"), "same", "two")
	_, err := AddSkills(profileDir, []Candidate{{Name: "same", Dir: a}, {Name: "same", Dir: b}}, false)
	return err
}

func TestAddSkillsLeavesRootsUntouched(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".claude")
	src := globalSkill(t, root, "deploy", "Publishes")
	before := treeState(t, root)

	profileDir := t.TempDir()
	if _, err := AddSkills(profileDir, []Candidate{{Name: "deploy", Dir: src}}, false); err != nil {
		t.Fatal(err)
	}
	if after := treeState(t, root); after != before {
		t.Errorf("the global root changed:\n before %s\n after  %s", before, after)
	}
	// And the only thing the profile gained is skills/deploy.
	entries, err := os.ReadDir(profileDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != SkillsDir {
		t.Errorf("the profile gained %v, want only %s", entries, SkillsDir)
	}
}

// treeState is a cheap fingerprint of every path, mode and byte size under dir.
func treeState(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		b.WriteString(rel + ":" + info.Mode().String() + ":" + strconv.FormatInt(info.Size(), 10) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
