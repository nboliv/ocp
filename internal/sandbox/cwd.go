package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nboliv/ocp/internal/vcs"
)

// LeakSources are the configuration directories OpenCode looks for *walking up
// from the working directory*, and not from `$HOME`.
//
// This is the one gap the shadow HOME does not close: because those directories
// are found by a path relative to the cwd, swapping `$HOME` does not hide them.
// If you open opencode inside the real home (and there is no git repository
// along the way), the search walks all the way up and loads `~/.claude/skills`,
// `~/.agents` and `~/.opencode` as if they were *project* configuration.
//
// Verified on opencode 1.18.10: the walk stops at the directory containing
// `.git` — and only there; a lone `.opencode/` does not stop the search.
var LeakSources = []string{".claude", ".agents", ".opencode"}

// ProjectLeak describes a working directory from which OpenCode reaches the
// real home while looking for project configuration.
type ProjectLeak struct {
	// Cwd is the directory opencode would be opened from.
	Cwd string
	// Home is the real home, which OpenCode would treat as the project root.
	Home string
	// Dirs are the LeakSources entries that exist in the real home. It is never
	// empty: with none of them there is nothing to leak.
	Dirs []string
}

// CheckCwd reports whether running opencode in cwd pokes a hole in the
// profile's isolation. It returns nil when there is no leak — the normal case,
// for anyone opening ocp inside a project.
func CheckCwd(cwd, realHome string) *ProjectLeak {
	cwd = filepath.Clean(cwd)
	realHome = filepath.Clean(realHome)
	if !inside(realHome, cwd) {
		// Outside the real home there is nothing to reach.
		return nil
	}

	// OpenCode's search walks up from cwd until it finds a repository — which
	// makes it stop. If that happens before the home, the profile stays
	// isolated.
	for dir := cwd; dir != realHome; {
		if vcs.IsRepoRoot(dir) {
			return nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// We reached the filesystem root without passing through the home:
			// that only happens with inconsistent paths, but let's not spin for
			// nothing.
			return nil
		}
		dir = parent
	}

	var dirs []string
	for _, name := range LeakSources {
		if info, err := os.Stat(filepath.Join(realHome, name)); err == nil && info.IsDir() {
			dirs = append(dirs, name)
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	return &ProjectLeak{Cwd: cwd, Home: realHome, Dirs: dirs}
}

// Warning returns the warning ready for stderr, terminated by a newline.
func (l *ProjectLeak) Warning() string {
	var b strings.Builder
	where := "the current directory is your home"
	if l.Cwd != l.Home {
		where = fmt.Sprintf("the current directory is inside %s and there is no git repository above it", l.Home)
	}
	fmt.Fprintf(&b, "ocp: warning: %s.\n", where)
	fmt.Fprintf(&b, "ocp: opencode will treat %s as the project root and load %s from there,\n",
		l.Home, l.list())
	b.WriteString("ocp: breaking the profile isolation. Open ocp from inside the project.\n")
	return b.String()
}

// list enumerates the directories with a "~/" in front: "a, b and c".
func (l *ProjectLeak) list() string {
	names := make([]string, 0, len(l.Dirs))
	for _, d := range l.Dirs {
		names = append(names, "~/"+d)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// inside reports whether child is parent or lives inside it.
func inside(parent, child string) bool {
	if parent == child {
		return true
	}
	return strings.HasPrefix(child, parent+string(filepath.Separator))
}
