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

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cli"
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
	for name := range strings.SplitSeq(string(out), "\x00") {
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
	surface := cliSurface()
	var findings []finding
	for _, doc := range docs {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			return nil, err
		}
		findings = append(findings, checkCitations(root, doc, data, lines)...)
		findings = append(findings, checkScaffold(doc, data, scaffolds)...)
		findings = append(findings, checkCommands(doc, data, surface)...)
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
			// A bare name points at no directory, so it is only knowable when
			// that file sits at the repository root: `Makefile:9` resolves,
			// `root.go:72` is skipped rather than guessed.
			if !strings.Contains(path, "/") {
				if _, err := os.Stat(filepath.Join(root, path)); err != nil {
					continue
				}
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

// illustrativeMarker marks a fenced block whose `ocp` lines are not claims
// about the command surface: a profile passed through to opencode, a typo the
// page is demonstrating, shell completion.
var illustrativeMarker = regexp.MustCompile(`^<!--\s*docs:illustrative\s*-->$`)

const illustrativeMarkerText = "<!-- docs:illustrative -->"

// surface is the command tree the binary actually exposes, read from the same
// constructor the binary runs.
type surface struct {
	commands map[string]*cobra.Command
	root     map[string]bool
}

func cliSurface() *surface {
	root := cli.NewRootCmd(&cli.Env{})
	// Cobra adds help and completion lazily, during Execute; without them the
	// documented `ocp help` and `ocp completion bash` would look like typos.
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	s := &surface{commands: map[string]*cobra.Command{}, root: map[string]bool{}}
	for _, name := range cli.RootFlags() {
		s.root[name] = true
	}
	var walk func(*cobra.Command, string)
	walk = func(c *cobra.Command, path string) {
		c.InitDefaultHelpFlag()
		s.commands[path] = c
		parent := ""
		if i := strings.LastIndex(path, " "); i >= 0 {
			parent = path[:i]
		}
		// An alias names the same command at its parent's level ("ls" beside
		// "list"), not beneath its canonical path.
		for _, alias := range c.Aliases {
			s.commands[joinPath(parent, alias)] = c
		}
		for _, child := range c.Commands() {
			walk(child, joinPath(path, child.Name()))
		}
	}
	walk(root, "")
	delete(s.commands, "")
	return s
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + " " + name
}

// resolve follows the longest path the tree knows and returns it with what is
// left: the arguments and the flags.
func (s *surface) resolve(args []string) (string, []string) {
	path := ""
	for i, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return path, args[i:]
		}
		candidate := joinPath(path, arg)
		if _, ok := s.commands[candidate]; !ok {
			return path, args[i:]
		}
		path = candidate
	}
	return path, nil
}

// accepts reports whether the command at path takes the flag as written.
func (s *surface) accepts(path, flag string) bool {
	c, ok := s.commands[path]
	if !ok {
		return false
	}
	switch {
	case strings.HasPrefix(flag, "--"):
		return c.Flags().Lookup(strings.TrimPrefix(flag, "--")) != nil
	case len(flag) == 2 && strings.HasPrefix(flag, "-"):
		return c.Flags().ShorthandLookup(string(flag[1])) != nil
	}
	return false
}

// checkCommands holds every `ocp` line to the command tree, unless the block
// it sits in is marked illustrative.
func checkCommands(doc string, data []byte, s *surface) []finding {
	lines := strings.Split(string(data), "\n")
	illustrative := illustrativeLines(lines)
	var findings []finding
	for i, line := range lines {
		if illustrative[i] {
			continue
		}
		args, ok := invocation(line)
		if !ok || len(args) == 0 {
			continue
		}
		path, rest := s.resolve(args)
		if path == "" {
			if strings.HasPrefix(args[0], "-") {
				// Every leading flag is checked, not just the first: a run like
				// `ocp --shared --nope backend` used to pass.
				for _, arg := range args {
					if !strings.HasPrefix(arg, "-") {
						break
					}
					if name := flagName(arg); !s.root[name] {
						findings = append(findings, finding{doc, i + 1, "unknown root flag " + name})
					}
				}
				continue
			}
			findings = append(findings, finding{doc, i + 1, fmt.Sprintf(
				"unknown command %q — if this line shows something else, mark the block with %s",
				args[0], illustrativeMarkerText)})
			continue
		}
		for _, arg := range rest {
			if arg == "--" {
				break
			}
			if !strings.HasPrefix(arg, "-") {
				continue
			}
			if name := flagName(arg); !s.accepts(path, name) {
				findings = append(findings, finding{doc, i + 1, fmt.Sprintf("`ocp %s` does not accept %s", path, name)})
			}
		}
		// The positional count is what catches a removed nested command: with
		// `agents rm` gone, `ocp agents rm backend reviewer` resolves to
		// `agents` and hands it three arguments where it takes one.
		command := s.commands[path]
		got := positionals(command, rest)
		if min, max, unbounded := arity(command); got < min || (!unbounded && got > max) {
			findings = append(findings, finding{doc, i + 1, fmt.Sprintf(
				"`ocp %s` takes %s, the line passes %d", path, arityText(min, max, unbounded), got)})
		}
	}
	return findings
}

// arity reads the positional shape out of the command's Use string, the only
// place cobra keeps it: `<x>` required, `[x]` optional, a trailing `...`
// unbounded. The literal `[--]` separator is not a positional.
func arity(c *cobra.Command) (min, max int, unbounded bool) {
	fields := strings.Fields(c.Use)
	if len(fields) > 0 {
		fields = fields[1:]
	}
	for _, field := range fields {
		if field == "--" || field == "[--]" {
			continue
		}
		if field[0] != '<' && field[0] != '[' {
			continue
		}
		if field[0] == '<' {
			min++
		}
		if strings.HasSuffix(field, "...") || strings.HasSuffix(field, "...]") {
			unbounded = true
			continue
		}
		max++
	}
	return min, max, unbounded
}

func arityText(min, max int, unbounded bool) string {
	plural := func(n int) string {
		if n == 1 {
			return ""
		}
		return "s"
	}
	switch {
	case min == 0 && max == 0 && !unbounded:
		return "no arguments"
	case unbounded:
		return fmt.Sprintf("at least %d argument%s", min, plural(min))
	case min == max:
		return fmt.Sprintf("%d argument%s", min, plural(min))
	case min == 0:
		return fmt.Sprintf("at most %d argument%s", max, plural(max))
	}
	return fmt.Sprintf("%d to %d arguments", min, max)
}

// positionals counts the arguments the line passes, skipping flags and the
// values of the flags that take one.
func positionals(c *cobra.Command, args []string) int {
	count := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return count + len(args) - i - 1
		}
		if !strings.HasPrefix(arg, "-") {
			count++
			continue
		}
		if strings.Contains(arg, "=") {
			continue
		}
		name := strings.TrimLeft(flagName(arg), "-")
		takesValue := false
		if strings.HasPrefix(arg, "--") {
			flag := c.Flags().Lookup(name)
			takesValue = flag != nil && flag.NoOptDefVal == ""
		} else if name != "" {
			flag := c.Flags().ShorthandLookup(name[:1])
			takesValue = flag != nil && flag.NoOptDefVal == ""
		}
		if takesValue && i+1 < len(args) {
			i++
		}
	}
	return count
}

// illustrativeLines flags every line inside a block the page marked as not a
// claim about the CLI.
func illustrativeLines(lines []string) []bool {
	marked := make([]bool, len(lines))
	for i, line := range lines {
		if !illustrativeMarker.MatchString(strings.TrimSpace(line)) {
			continue
		}
		open := i + 1
		for open < len(lines) && strings.TrimSpace(lines[open]) == "" {
			open++
		}
		if open == len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[open]), "```") {
			continue
		}
		for j := open + 1; j < len(lines) && strings.TrimSpace(lines[j]) != "```"; j++ {
			marked[j] = true
		}
	}
	return marked
}

// invocation returns the arguments of an `ocp` command line, or false when the
// line is prose that merely mentions it.
func invocation(line string) ([]string, bool) {
	s := strings.TrimSpace(line)
	s = strings.TrimSpace(strings.TrimPrefix(s, "$ "))
	if s != "ocp" && !strings.HasPrefix(s, "ocp ") && !strings.HasPrefix(s, "ocp\t") {
		return nil, false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(s, "ocp"))
	if i := strings.Index(rest, "|"); i >= 0 {
		rest = rest[:i]
	}
	return splitArgs(rest), true
}

// splitArgs splits a shell line, honouring quotes so a quoted argument is one
// token, and dropping everything after a `#` comment.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	started := false
	flush := func() {
		if started {
			out = append(out, cur.String())
			cur.Reset()
			started = false
		}
	}
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			started = true
		case r == ' ' || r == '\t':
			flush()
		case r == '#' && !started:
			return out
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	flush()
	return out
}

func flagName(arg string) string {
	if before, _, ok := strings.Cut(arg, "="); ok {
		return before
	}
	return arg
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
