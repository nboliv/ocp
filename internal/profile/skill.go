package profile

// Bringing one global skill into a profile.
//
// A profile is isolated: the shadow HOME hides every global skill root, so a
// freshly created profile sees only the built-in skill. This file holds the
// domain half of "ocp skills add" — find the skills in the global roots, decide
// which one the user meant, and copy it into the profile the way "ocp skills"
// manages it. The wording and the terminal live in internal/cli.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Candidate is a skill found in one of OpenCode's global roots, ready to be
// copied into a profile's skills/.
type Candidate struct {
	// Name is the directory name — what lands on disk and identifies the skill
	// for the destination.
	Name string
	// Alias is the frontmatter "name:", accepted as an input alias the same way
	// "ocp skills rm" matches either. Empty when it equals Name.
	Alias string
	// Dir is the skill directory in the global root: the source of the copy.
	Dir string
}

// SkillAmbiguousError is returned when one name matches more than one global
// root. Same-named copies diverge, so picking one silently would be a bug — the
// source is always chosen explicitly.
type SkillAmbiguousError struct {
	Name  string
	Paths []string
}

func (e *SkillAmbiguousError) Error() string {
	return fmt.Sprintf("skill %q exists in more than one place:\n  %s\nchoose one with --from <path>",
		e.Name, strings.Join(e.Paths, "\n  "))
}

// SkillNotFoundError is returned when a name — or a --from path — matches no
// discovered skill.
type SkillNotFoundError struct {
	Name      string
	Available []string
}

func (e *SkillNotFoundError) Error() string {
	if len(e.Available) == 0 {
		return fmt.Sprintf("skill %q not found in the global skill roots", e.Name)
	}
	return fmt.Sprintf("skill %q not found in the global skill roots (available: %s)",
		e.Name, strings.Join(e.Available, ", "))
}

// DiscoverSkills lists every skill — a directory holding a SKILL.md — one level
// under the skill/ or skills/ directory of each root. A missing root contributes
// nothing. Only the given roots are read; the working directory is never
// consulted, so discovery cannot drift from what the roots actually hold.
func DiscoverSkills(roots []string) ([]Candidate, error) {
	var out []Candidate
	for _, root := range roots {
		entries, err := List(root, KindSkill)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.HasManifest {
				continue
			}
			c := Candidate{Name: filepath.Base(e.Path), Dir: e.Path}
			if e.Name != c.Name {
				c.Alias = e.Name
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// ResolveSkills turns the command-line input into the candidates to copy.
//
// With from set it resolves to the candidate at that path — the path printed in
// a collision error, so it is always unique. With names it matches each by
// directory name or frontmatter alias; a name with no match, or with more than
// one, is an error and nothing is copied. With neither it returns every
// candidate — the same set the interactive picker and the "no name" message
// share.
//
// It reads only the filesystem and never a terminal, so the interactive and the
// non-interactive paths see exactly the same candidates.
func ResolveSkills(roots, names []string, from string) ([]Candidate, error) {
	all, err := DiscoverSkills(roots)
	if err != nil {
		return nil, err
	}
	if from != "" {
		want := filepath.Clean(from)
		for _, c := range all {
			if filepath.Clean(c.Dir) == want {
				return []Candidate{c}, nil
			}
		}
		return nil, &SkillNotFoundError{Name: from, Available: CandidateDirs(all)}
	}
	if len(names) == 0 {
		return all, nil
	}
	out := make([]Candidate, 0, len(names))
	for _, name := range names {
		matches := matchCandidates(all, name)
		switch len(matches) {
		case 0:
			return nil, &SkillNotFoundError{Name: name, Available: CandidateNames(all)}
		case 1:
			out = append(out, matches[0])
		default:
			return nil, &SkillAmbiguousError{Name: name, Paths: CandidateDirs(matches)}
		}
	}
	return out, nil
}

func matchCandidates(all []Candidate, name string) []Candidate {
	var out []Candidate
	for _, c := range all {
		if c.Name == name || c.Alias == name {
			out = append(out, c)
		}
	}
	return out
}

// CandidateDirs returns the source directory of each candidate, in order.
func CandidateDirs(cs []Candidate) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Dir)
	}
	return out
}

// CandidateNames returns the distinct candidate names, sorted. The frontmatter
// alias does not add a second entry: the directory name is the identity.
func CandidateNames(cs []Candidate) []string {
	seen := make(map[string]bool, len(cs))
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		if seen[c.Name] {
			continue
		}
		seen[c.Name] = true
		out = append(out, c.Name)
	}
	sort.Strings(out)
	return out
}

// AddResult is one skill the command added, or one it skipped because the
// profile already had it.
type AddResult struct {
	Name    string
	Source  string
	Dest    string
	Skipped bool
}

// AddSkills copies each candidate into <profileDir>/skills/<Name>/, the
// directory "ocp skills" manages. An existing destination is skipped unless
// force, in which case it is replaced.
//
// Every destination is validated before anything is written: a duplicate
// destination or an existing one without force aborts with no partial copy. Each
// copy lands in a temporary directory beside the destination and is renamed into
// place, so an interrupted copy never leaves a half-written skill — and the only
// writes happen under <profileDir>/skills/.
func AddSkills(profileDir string, candidates []Candidate, force bool) ([]AddResult, error) {
	dest := func(c Candidate) string {
		return filepath.Join(profileDir, SkillsDir, c.Name)
	}

	seen := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		if seen[c.Name] {
			return nil, fmt.Errorf("two skills would land in %s: %s", dest(c), c.Dir)
		}
		seen[c.Name] = true
	}

	results := make([]AddResult, 0, len(candidates))
	var pending []Candidate
	for _, c := range candidates {
		d := dest(c)
		switch _, err := os.Stat(d); {
		case err == nil && !force:
			results = append(results, AddResult{Name: c.Name, Source: c.Dir, Dest: d, Skipped: true})
			continue
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		pending = append(pending, c)
	}
	if len(pending) == 0 {
		return results, nil
	}

	parent := filepath.Join(profileDir, SkillsDir)
	if err := os.MkdirAll(parent, dirPerm); err != nil {
		return nil, fmt.Errorf("could not create %s: %w", parent, err)
	}
	for _, c := range pending {
		d := dest(c)
		// A skill directory may itself be a symlink in a global root; copy the
		// tree it points at, not a fresh link back into the machine's config.
		src, err := filepath.EvalSymlinks(c.Dir)
		if err != nil {
			return results, err
		}
		tmp, err := os.MkdirTemp(parent, ".ocp-add-*")
		if err != nil {
			return results, err
		}
		if err := copyDir(src, tmp); err != nil {
			os.RemoveAll(tmp)
			return results, err
		}
		if err := replaceDir(tmp, d); err != nil {
			os.RemoveAll(tmp)
			return results, err
		}
		results = append(results, AddResult{Name: c.Name, Source: c.Dir, Dest: d})
	}
	return results, nil
}

// replaceDir moves src into dst. An existing dst — reached only under --force —
// is parked beside the new one under a unique hidden name and restored if the
// move fails, so a failed replacement never destroys the skill the user already
// had.
//
// The backup name is unique (a fresh MkdirTemp container) rather than derived
// from the destination: a fixed path would have to be cleared before each
// replacement, and clearing it would delete the recovery copy an earlier failure
// left behind — or an unrelated entry that happened to sit there.
func replaceDir(src, dst string) error {
	var container string
	if _, err := os.Stat(dst); err == nil {
		b, err := os.MkdirTemp(filepath.Dir(dst), ".ocp-old-*")
		if err != nil {
			return err
		}
		if err := os.Rename(dst, filepath.Join(b, "skill")); err != nil {
			os.RemoveAll(b)
			return err
		}
		container = b
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if err := os.Rename(src, dst); err != nil {
		// Put the previous skill back before giving up. If even that fails, say
		// where the old copy was parked rather than losing it silently.
		if container != "" {
			backup := filepath.Join(container, "skill")
			if rerr := os.Rename(backup, dst); rerr != nil {
				return fmt.Errorf("could not restore %s, kept at %s: %w", dst, backup, err)
			}
			os.RemoveAll(container)
		}
		return err
	}
	if container != "" {
		return os.RemoveAll(container)
	}
	return nil
}
