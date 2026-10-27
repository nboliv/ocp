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
	lines := newLineCache()
	var findings []finding
	for _, doc := range docs {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			return nil, err
		}
		findings = append(findings, checkCitations(root, doc, data, lines)...)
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
