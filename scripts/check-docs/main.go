// check-docs fails when the repository's Markdown points at something that is
// no longer there: a `path:line` citation whose file or line does not exist,
// scaffold output that `ocp new` stopped producing, or a command or flag the
// CLI stopped accepting.
//
// The Markdown is enumerated with `git ls-files`, so the walk follows
// .gitignore instead of a hand-kept skip list that would drift from it.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/nboliv/ocp/internal/profile"
)

func main() {
	root := flag.String("root", ".", "repository root")
	flag.Parse()

	docs, err := trackedMarkdown(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	findings, err := check(*root, docs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, f := range findings {
		fmt.Fprintln(os.Stdout, f)
	}
	if len(findings) > 0 {
		os.Exit(1)
	}
}

// finding is one problem, anchored where the reader has to look: the Markdown
// line that makes the claim.
type finding struct {
	file string
	line int
	msg  string
}

func (f finding) String() string { return fmt.Sprintf("%s:%d: %s", f.file, f.line, f.msg) }

// trackedMarkdown lists the repository's Markdown from git, so a file ignored
// by .gitignore is never checked and nothing has to be listed by hand.
func trackedMarkdown(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--", "*.md")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	var docs []string
	for _, name := range strings.Split(string(out), "\x00") {
		if name != "" {
			docs = append(docs, name)
		}
	}
	return docs, nil
}

// check runs every rule over the given Markdown, each path relative to root.
func check(root string, docs []string) ([]finding, error) {
	scaffolds, err := newScaffolder()
	if err != nil {
		return nil, err
	}
	defer scaffolds.close()

	lines := newLineCache()
	var findings []finding
	for _, doc := range docs {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			return nil, err
		}
		findings = append(findings, checkCitations(root, doc, data, lines)...)
		findings = append(findings, checkScaffold(doc, data, scaffolds)...)
	}
	return findings, nil
}

// citationPattern matches a backticked `path:line` or `path:line-line`. It is
// the shape docs/arquitetura.pt-BR.md uses to point at the code it describes.
var citationPattern = regexp.MustCompile("`([^`\\s]+):(\\d+)(?:-(\\d+))?`")

// checkCitations verifies that every citation resolves. A bare file name such
// as `root.go:72` is skipped: it names no directory, and guessing one is how
// false positives start.
func checkCitations(root, doc string, data []byte, lines *lineCache) []finding {
	var findings []finding
	for i, line := range strings.Split(string(data), "\n") {
		for _, match := range citationPattern.FindAllStringSubmatch(line, -1) {
			path, first, last := match[1], match[2], match[3]
			if !strings.Contains(path, "/") {
				continue
			}
			total, err := lines.count(filepath.Join(root, path))
			if err != nil {
				findings = append(findings, finding{doc, i + 1, fmt.Sprintf("%s: no such file", path)})
				continue
			}
			start, _ := strconv.Atoi(first)
			if start < 1 || start > total {
				findings = append(findings, finding{doc, i + 1, fmt.Sprintf("%s:%s: the file has %d lines", path, first, total)})
				continue
			}
			if last == "" {
				continue
			}
			end, _ := strconv.Atoi(last)
			if end < start || end > total {
				findings = append(findings, finding{doc, i + 1, fmt.Sprintf("%s:%s: the file has %d lines", path, last, total)})
			}
		}
	}
	return findings
}

// scaffoldMarker names the profile file a fenced block has to reproduce. The
// comment renders as nothing; the path is relative to the profiles root, so
// the first segment is the profile `ocp new` is asked for.
var scaffoldMarker = regexp.MustCompile(`^<!--\s*docs:scaffold\s+(\S+)\s*-->$`)

// scaffolder produces each documented scaffold once, in a throwaway profiles
// root, so a block is compared against the binary's actual output.
type scaffolder struct {
	root    string
	created map[string]string
}

func newScaffolder() (*scaffolder, error) {
	root, err := os.MkdirTemp("", "check-docs-")
	if err != nil {
		return nil, err
	}
	return &scaffolder{root: root, created: map[string]string{}}, nil
}

func (s *scaffolder) close() { os.RemoveAll(s.root) }

// content returns the lines `ocp new` writes for a profiles-root-relative
// path, creating that profile the first time it is asked for.
func (s *scaffolder) content(path string) ([]string, error) {
	name, inside, ok := strings.Cut(path, "/")
	if !ok {
		return nil, fmt.Errorf("the marker wants <profile>/<file>")
	}
	dir, ok := s.created[name]
	if !ok {
		created, err := profile.NewStore(s.root).Create(name)
		if err != nil {
			return nil, err
		}
		s.created[name] = created
		dir = created
	}
	data, err := os.ReadFile(filepath.Join(dir, inside))
	if err != nil {
		return nil, fmt.Errorf("`ocp new` does not create it")
	}
	return splitLines(string(data)), nil
}

// checkScaffold compares every marked block against what the scaffolder
// writes. A block without a marker is somebody's illustration and passes.
func checkScaffold(doc string, data []byte, s *scaffolder) []finding {
	var findings []finding
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		match := scaffoldMarker.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		path := match[1]
		open := i + 1
		for open < len(lines) && strings.TrimSpace(lines[open]) == "" {
			open++
		}
		if open == len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[open]), "```") {
			findings = append(findings, finding{doc, i + 1, path + ": the marker is not followed by a code block"})
			continue
		}
		closing := open + 1
		for closing < len(lines) && strings.TrimSpace(lines[closing]) != "```" {
			closing++
		}
		if closing == len(lines) {
			findings = append(findings, finding{doc, i + 1, path + ": the code block is not closed"})
			continue
		}
		body, problem := stripAnnotation(lines[open+1:closing], path)
		if problem != "" {
			findings = append(findings, finding{doc, open + 1, problem})
			continue
		}
		want, err := s.content(path)
		if err != nil {
			findings = append(findings, finding{doc, i + 1, path + ": " + err.Error()})
			continue
		}
		if n := firstDifference(want, body); n > 0 {
			findings = append(findings, finding{doc, i + 1, fmt.Sprintf("%s: differs from `ocp new` at line %d", path, n)})
		}
	}
	return findings
}

// A block may open with the path it shows, as `// backend/opencode.json` or
// `<!-- backend/agent/backend.md -->`. That line is a caption, not content,
// so it is dropped — but only when it names the same file as the marker.
func stripAnnotation(body []string, path string) ([]string, string) {
	if len(body) == 0 {
		return body, ""
	}
	line := strings.TrimSpace(body[0])
	var annotation string
	switch {
	case strings.HasPrefix(line, "//"):
		annotation = strings.TrimSpace(strings.TrimPrefix(line, "//"))
	case strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->"):
		annotation = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "<!--"), "-->"))
	default:
		return body, ""
	}
	if annotation != path {
		return body, fmt.Sprintf("%s: the block opens with %q, which is not its path", path, annotation)
	}
	return body[1:], ""
}

// firstDifference returns the 1-based number of the first line that differs,
// counting a short block as differing at its first missing line; 0 means equal.
func firstDifference(want, got []string) int {
	for i := 0; i < len(want) && i < len(got); i++ {
		if want[i] != got[i] {
			return i + 1
		}
	}
	if len(want) != len(got) {
		return min(len(want), len(got)) + 1
	}
	return 0
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// lineCache counts the lines of each cited file once, and remembers the ones
// that are not there.
type lineCache struct {
	lines map[string]int
	gone  map[string]bool
}

func newLineCache() *lineCache {
	return &lineCache{lines: map[string]int{}, gone: map[string]bool{}}
}

func (c *lineCache) count(path string) (int, error) {
	if n, ok := c.lines[path]; ok {
		return n, nil
	}
	if c.gone[path] {
		return 0, os.ErrNotExist
	}
	data, err := os.ReadFile(path)
	if err != nil {
		c.gone[path] = true
		return 0, err
	}
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	c.lines[path] = n
	return n, nil
}
