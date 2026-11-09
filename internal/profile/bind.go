package profile

// Project binding.
//
// ocp's "current" profile (.current, at the profiles root) is global state: two
// terminals open in different projects fight over the same record, and whoever
// opened last decides what a bare "ocp" is going to do.
//
// An .ocp file at the project root solves that by tying the profile to the
// place where you work, rather than to the clock. It holds only the profile
// name.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nboliv/ocp/internal/vcs"
)

// BindFile is the file that ties a directory to a profile.
const BindFile = ".ocp"

const maxBindingDepth = 6

// EnvSelect picks the profile when there is neither a name on the command line
// nor a binding in the project. The name mirrors ocx's OCX_PROFILE; it is read
// by ocp, unlike OPENCODE_PROFILE, which ocp merely exports.
const EnvSelect = "OCP_PROFILE"

// Binding describes the binding found starting from a directory.
type Binding struct {
	// Name is the profile declared in the file.
	Name string
	// Path is the .ocp that declared the binding.
	Path string
}

// FindBinding walks up from startDir looking for an .ocp file, stopping at the
// directory containing .git (inclusive) or at the filesystem root. It returns
// nil when there is no binding — the common case.
//
// The walk mirrors OpenCode's own when looking for project configuration:
// working in a subdirectory of the repository finds the .ocp at the root.
func FindBinding(startDir string) (*Binding, error) {
	dir := filepath.Clean(startDir)
	for {
		path := filepath.Join(dir, BindFile)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			name, err := readBinding(path)
			if err != nil {
				return nil, err
			}
			return &Binding{Name: name, Path: path}, nil
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}

		// The repository is the ceiling of the search: an .ocp above it belongs
		// to another context, not to this project.
		if vcs.IsRepoRoot(dir) {
			return nil, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, nil
		}
		dir = parent
	}
}

// readBinding reads and validates the profile name declared in path.
func readBinding(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// Only the first non-empty line: the rest may be a comment.
	var name string
	for line := range strings.SplitSeq(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			name = line
			break
		}
	}
	if name == "" {
		return "", fmt.Errorf("%s declares no profile", path)
	}
	if err := ValidateName(name); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return name, nil
}

// WriteBinding writes the binding from dir to the profile name.
func WriteBinding(dir, name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	path := filepath.Join(dir, BindFile)
	content := fmt.Sprintf("%s\n\n# ocp profile for this project. Created by \"ocp bind\".\n", name)
	if err := os.WriteFile(path, []byte(content), filePerm); err != nil {
		return "", fmt.Errorf("could not write %s: %w", path, err)
	}
	return path, nil
}

// RemoveBinding deletes dir's binding. It returns the removed path, or "" when
// there was no binding there.
func RemoveBinding(dir string) (string, error) {
	path := filepath.Join(dir, BindFile)
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("could not remove %s: %w", path, err)
	}
	return path, nil
}

// FixBindings rewrites .ocp files containing exactly oldName under roots.
func FixBindings(roots []string, oldName, newName string) ([]string, error) {
	var fixed []string
	for _, root := range roots {
		root = filepath.Clean(root)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
					return fs.SkipDir
				}
				if bindingDepth(path, root) > maxBindingDepth {
					return fs.SkipDir
				}
				return nil
			}
			if d.Name() != BindFile || bindingDepth(path, root) > maxBindingDepth {
				return nil
			}
			// The walk root is a project directory the user named, and a
			// `.ocp` file is one the user could edit directly.
			// #nosec G122 -- the walk root is a directory the user named.
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.TrimSpace(string(data)) != oldName {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if err := writeBindingAtomic(path, []byte(newName+"\n"), info.Mode().Perm()); err != nil {
				return err
			}
			fixed = append(fixed, path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return fixed, nil
}

func bindingDepth(path, root string) int {
	rel, _ := filepath.Rel(root, path)
	if rel == "." {
		return 0
	}
	return len(strings.Split(rel, string(filepath.Separator)))
}

func writeBindingAtomic(path string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ocp-tmp-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
