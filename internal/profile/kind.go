package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Kind is a type of configuration OpenCode loads from a profile.
type Kind string

const (
	KindAgent   Kind = "agent"
	KindSkill   Kind = "skill"
	KindCommand Kind = "command"
	KindPlugin  Kind = "plugin"
)

// kindSpec gathers everything that tells one kind from the others. Adding a
// kind means adding a line to kindSpecs — and, if the format is a new one, a
// scanner.
//
// What is not here is the user-facing wording. Labels and pluralization belong
// to the CLI (see internal/cli/text.go), because they are the only part that
// changes with the language. The names accepted on the command line stay,
// because they are identifiers and not prose.
type kindSpec struct {
	kind Kind
	// dirs are the directories OpenCode reads for the kind. It accepts both the
	// singular and the plural form — verified with "opencode agent list", which
	// loads agent/ as well as agents/.
	dirs []string
	// primary is the directory created by "ocp new".
	primary string
	// cli is the subcommand ("ocp agents"); aliases are any further spellings
	// accepted by ParseKind and by --only. Since dirs already cover the
	// singular and plural forms, no kind currently needs one.
	cli     string
	aliases []string
	// scan reads a directory entry as an item of the kind.
	scan scanner
}

var kindSpecs = []kindSpec{
	{
		kind: KindAgent, dirs: []string{"agent", "agents"}, primary: AgentDir,
		cli: "agents", scan: scanMarkdown,
	},
	{
		kind: KindSkill, dirs: []string{"skill", "skills"}, primary: SkillsDir,
		cli: "skills", scan: scanSkill,
	},
	{
		kind: KindCommand, dirs: []string{"command", "commands"}, primary: CommandDir,
		cli: "commands", scan: scanMarkdown,
	},
	{
		kind: KindPlugin, dirs: []string{"plugin", "plugins"}, primary: PluginDir,
		cli: "plugins", scan: scanPlugin,
	},
}

// AllKinds lists every kind, in the order that makes sense to the user.
var AllKinds = func() []Kind {
	out := make([]Kind, 0, len(kindSpecs))
	for _, s := range kindSpecs {
		out = append(out, s.kind)
	}
	return out
}()

var specs = func() map[Kind]kindSpec {
	m := make(map[Kind]kindSpec, len(kindSpecs))
	for _, s := range kindSpecs {
		m[s.kind] = s
	}
	return m
}()

// ParseKind converts the name used on the CLI into a Kind. It accepts the
// subcommand, both directory forms and the aliases declared in the spec.
func ParseKind(s string) (Kind, error) {
	want := strings.ToLower(strings.TrimSpace(s))
	for _, spec := range kindSpecs {
		if want == spec.cli || want == string(spec.kind) {
			return spec.kind, nil
		}
		for _, name := range append(spec.dirs, spec.aliases...) {
			if want == name {
				return spec.kind, nil
			}
		}
	}
	names := make([]string, 0, len(kindSpecs))
	for _, spec := range kindSpecs {
		names = append(names, spec.cli)
	}
	return "", fmt.Errorf("unknown kind %q (use %s)", s, joinOr(names))
}

// joinOr enumerates the options of an error: "a, b, c or d".
func joinOr(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// Dirs returns the directories OpenCode reads for this kind.
func (k Kind) Dirs() []string { return specs[k].dirs }

// PrimaryDir is the directory created by "ocp new" for this kind.
func (k Kind) PrimaryDir() string {
	if spec, ok := specs[k]; ok {
		return spec.primary
	}
	return string(k)
}

// CLIName is the subcommand that lists the kind ("agents", "skills", ...).
func (k Kind) CLIName() string {
	if spec, ok := specs[k]; ok {
		return spec.cli
	}
	return string(k)
}

// Entry is a configuration item of a profile: an agent, a skill, a command or a
// plugin.
type Entry struct {
	Kind Kind
	// Name is the frontmatter "name:" when there is one, otherwise the file or
	// directory name.
	Name string
	// Description is the frontmatter "description:" (it may be empty).
	Description string
	// Path is the path to remove: the file, or the directory in the case of
	// skills.
	Path string
	// IsDir tells whether Path is a directory.
	IsDir bool
	// HasManifest only applies to skills: it tells whether SKILL.md exists.
	HasManifest bool
}

// EntriesNotFoundError says which names do not exist in the profile, and what
// exists in their place.
//
// It carries data instead of a ready-made sentence: formatting is the CLI's
// job, since it knows the language and whether the output is text or JSON.
type EntriesNotFoundError struct {
	Kind      Kind
	Missing   []string
	Available []string
}

// Error describes the failure plainly — the well-written version is assembled
// by the CLI. This text exists so the error stays readable if it shows up in a
// log or in a test.
func (e *EntriesNotFoundError) Error() string {
	missing := strings.Join(e.Missing, ", ")
	if len(e.Available) == 0 {
		return fmt.Sprintf("%s: not found: %s (the profile has no items of this kind)",
			e.Kind, missing)
	}
	return fmt.Sprintf("%s: not found: %s (available: %s)",
		e.Kind, missing, strings.Join(e.Available, ", "))
}

// scanner reads a directory entry as an item of a kind. It is the only real
// difference between the kinds — the rest is directory names.
type scanner func(c scanCtx) (Entry, bool)

// scanCtx is the entry already resolved: the symlink followed, the path built.
type scanCtx struct {
	kind  Kind
	name  string
	path  string
	isDir bool
}

// scanMarkdown reads a .md file with frontmatter — agents and commands.
func scanMarkdown(c scanCtx) (Entry, bool) {
	if c.isDir || !strings.EqualFold(filepath.Ext(c.name), ".md") {
		return Entry{}, false
	}
	entry := Entry{
		Kind: c.kind,
		Name: strings.TrimSuffix(c.name, filepath.Ext(c.name)),
		Path: c.path,
	}
	if data, err := os.ReadFile(c.path); err == nil {
		fm := ParseFrontmatter(data)
		if v := fm.String("name"); v != "" {
			entry.Name = v
		}
		entry.Description = fm.String("description")
	}
	return entry, true
}

// scanSkill reads a directory with a SKILL.md inside. A skill without a
// manifest makes the list anyway: it exists on disk, and that is what the user
// needs to know in order to fix it or remove it.
func scanSkill(c scanCtx) (Entry, bool) {
	if !c.isDir {
		return Entry{}, false
	}
	entry := Entry{Kind: c.kind, Name: c.name, Path: c.path, IsDir: true}
	if data, err := os.ReadFile(filepath.Join(c.path, SkillFile)); err == nil {
		entry.HasManifest = true
		fm := ParseFrontmatter(data)
		if v := fm.String("name"); v != "" {
			entry.Name = v
		}
		entry.Description = fm.String("description")
	}
	return entry, true
}

// pluginExts are the extensions OpenCode recognizes in plugin/.
var pluginExts = map[string]bool{".js": true, ".ts": true}

// scanPlugin reads a .js/.ts file. Plugins have no frontmatter.
func scanPlugin(c scanCtx) (Entry, bool) {
	if c.isDir || !pluginExts[strings.ToLower(filepath.Ext(c.name))] {
		return Entry{}, false
	}
	return Entry{
		Kind: c.kind,
		Name: strings.TrimSuffix(c.name, filepath.Ext(c.name)),
		Path: c.path,
	}, true
}

// List returns the items of a kind inside a profile, in alphabetical order.
// Missing directories are not an error: they return an empty list.
func List(profileDir string, k Kind) ([]Entry, error) {
	var out []Entry
	for _, sub := range k.Dirs() {
		dir := filepath.Join(profileDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("could not read %s: %w", dir, err)
		}
		for _, e := range entries {
			if entry, ok := scanEntry(dir, e, k); ok {
				out = append(out, entry)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// scanEntry resolves what is common to every kind — hidden entries, symlinks to
// directories — and hands the rest to the kind's scanner.
func scanEntry(dir string, e fs.DirEntry, k Kind) (Entry, bool) {
	spec, ok := specs[k]
	if !ok {
		return Entry{}, false
	}
	name := e.Name()
	if strings.HasPrefix(name, ".") {
		return Entry{}, false
	}
	path := filepath.Join(dir, name)

	isDir := e.IsDir()
	if !isDir && e.Type()&fs.ModeSymlink != 0 {
		if info, err := os.Stat(path); err == nil {
			isDir = info.IsDir()
		}
	}
	return spec.scan(scanCtx{kind: k, name: name, path: path, isDir: isDir})
}

// ResolveEntries matches each name against the profile's items — by frontmatter
// name or by file name, the resolution "ocp <kind> rm" always had. A name with
// no match makes an *EntriesNotFoundError listing what exists, and the matches
// made by the other names are discarded with it: callers resolve everything
// before showing, asking and deleting.
func ResolveEntries(profileDir string, k Kind, names []string) ([]Entry, error) {
	entries, err := List(profileDir, k)
	if err != nil {
		return nil, err
	}

	var targets []Entry
	var missing []string
	for _, name := range names {
		matches := matchEntries(entries, name)
		if len(matches) == 0 {
			missing = append(missing, name)
			continue
		}
		targets = append(targets, matches...)
	}

	if len(missing) > 0 {
		available := make([]string, 0, len(entries))
		for _, e := range entries {
			available = append(available, e.Name)
		}
		return nil, &EntriesNotFoundError{Kind: k, Missing: missing, Available: available}
	}
	return targets, nil
}

// RemoveEntries deletes items that were already resolved, returning the removed
// paths. Resolution and deletion are split so a caller can show what is going
// away before deleting anything — and so a picker's selection is deleted
// exactly as chosen, even when two entries share a frontmatter name and the
// name alone would match both.
func RemoveEntries(entries []Entry) ([]string, error) {
	removed := make([]string, 0, len(entries))
	for _, e := range entries {
		if err := os.RemoveAll(e.Path); err != nil {
			return removed, fmt.Errorf("could not remove %s: %w", e.Path, err)
		}
		removed = append(removed, e.Path)
	}
	return removed, nil
}

// Remove deletes the items whose name (or file name) matches names. It returns
// the removed paths. Names with no match become an *EntriesNotFoundError, and
// nothing is removed in that case.
func Remove(profileDir string, k Kind, names []string) ([]string, error) {
	targets, err := ResolveEntries(profileDir, k, names)
	if err != nil {
		return nil, err
	}
	return RemoveEntries(targets)
}

// matchEntries matches by logical name (frontmatter) or by the file name
// without its extension, so that "ocp agents rm profile reviewer" works either
// way.
func matchEntries(entries []Entry, name string) []Entry {
	var out []Entry
	for _, e := range entries {
		base := filepath.Base(e.Path)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if e.Name == name || base == name || stem == name {
			out = append(out, e)
		}
	}
	return out
}

// Clear empties the directories of the given kinds, keeping the profile and the
// opencode.json. It returns the removed paths.
func Clear(profileDir string, kinds ...Kind) ([]string, error) {
	if len(kinds) == 0 {
		kinds = AllKinds
	}
	var removed []string
	for _, k := range kinds {
		entries, err := List(profileDir, k)
		if err != nil {
			return removed, err
		}
		for _, e := range entries {
			if err := os.RemoveAll(e.Path); err != nil {
				return removed, fmt.Errorf("could not remove %s: %w", e.Path, err)
			}
			removed = append(removed, e.Path)
		}
	}
	return removed, nil
}
