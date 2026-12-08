// check-docs fails when the repository's Markdown points at something that is
// no longer there: a `path:line` citation whose file or line does not exist, a
// relative link to a file or heading that was moved or renamed, scaffold output
// that `ocp new` stopped producing, or a command or flag the CLI stopped
// accepting.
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
	"unicode"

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
	anchors := newAnchorCache()
	surface := cliSurface()
	var findings []finding
	for _, doc := range docs {
		data, err := os.ReadFile(filepath.Join(root, doc))
		if err != nil {
			return nil, err
		}
		findings = append(findings, checkCitations(root, doc, data, lines)...)
		findings = append(findings, checkLinks(root, doc, data, anchors)...)
		findings = append(findings, checkScaffold(doc, data, scaffolds)...)
		findings = append(findings, checkCommands(doc, data, surface)...)
	}
	return findings, nil
}

// citationPattern matches a backticked `path:line` or `path:line-line`. It is
// the shape the architecture notes use to point at the code they describe.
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

// linkPattern matches an inline Markdown link's destination, with or without
// the image marker: either an angle-bracketed target (which may hold spaces) or
// a bare one, followed by an optional title.
var linkPattern = regexp.MustCompile(`\]\(\s*(?:<([^>]*)>|([^()\s]+))(?:\s+"[^"]*")?\s*\)`)

// refPattern matches a reference definition, `[label]: target`, which is how a
// destination defined once is linked many times.
var refPattern = regexp.MustCompile(`^\s*\[[^\]]+\]:\s*<?([^>\s]+)>?`)

// linkTargets returns the destinations a line claims: every inline link plus a
// reference definition. Raw HTML anchors are not Markdown links and a bare
// destination holding spaces or parentheses is not either; no page here uses
// those forms.
func linkTargets(line string) []string {
	var targets []string
	for _, match := range linkPattern.FindAllStringSubmatch(line, -1) {
		if match[1] != "" {
			targets = append(targets, match[1])
			continue
		}
		targets = append(targets, match[2])
	}
	if match := refPattern.FindStringSubmatch(line); match != nil {
		targets = append(targets, match[1])
	}
	return targets
}

// checkLinks holds every relative link to the tree it lives in. A `#anchor`
// that no heading produces is the failure mode of a split: the file moves,
// the heading moves, and the link keeps pointing at the old README.
func checkLinks(root, doc string, data []byte, c *anchorCache) []finding {
	if !strings.HasSuffix(doc, ".md") {
		return nil
	}
	var findings []finding
	dir := filepath.Dir(doc)
	var f fenced
	for i, line := range strings.Split(string(data), "\n") {
		if f.step(line) {
			continue
		}
		for _, target := range linkTargets(line) {
			if !repoLink(target) {
				continue
			}
			path, anchor, hasAnchor := strings.Cut(target, "#")
			if path == "" {
				path = doc
			} else {
				path = filepath.ToSlash(filepath.Clean(filepath.Join(dir, path)))
			}
			if !exists(root, path) {
				findings = append(findings, finding{doc, i + 1, target + ": no such file"})
				continue
			}
			if !hasAnchor || anchor == "" || !strings.HasSuffix(path, ".md") {
				continue
			}
			ok, err := c.produces(root, path, anchor)
			if err != nil {
				findings = append(findings, finding{doc, i + 1, target + ": " + err.Error()})
				continue
			}
			if !ok {
				findings = append(findings, finding{doc, i + 1, target + ": no such heading"})
			}
		}
	}
	return findings
}

// exists reports whether path exists under root with exactly the case written.
// os.Stat folds case on macOS and Windows, so a link to "docs/Isolation.md"
// would pass here and 404 on the case-sensitive Linux CI; comparing the names a
// directory actually lists is exact on every filesystem.
func exists(root, path string) bool {
	dir := root
	for name := range strings.SplitSeq(path, "/") {
		if name == "" || name == "." {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		found := false
		for _, entry := range entries {
			if entry.Name() == name {
				found = true
				break
			}
		}
		if !found {
			return false
		}
		dir = filepath.Join(dir, name)
	}
	return true
}

// repoLink reports whether the destination names a file in this repository.
// Absolute URLs, mailto links and site-absolute paths are somebody else's to
// break.
func repoLink(target string) bool {
	if target == "" || strings.HasPrefix(target, "/") || strings.HasPrefix(target, "<") {
		return false
	}
	if i := strings.Index(target, ":"); i >= 0 && !strings.Contains(target[:i], "/") {
		return false
	}
	return true
}

// fenced tracks a CommonMark fenced block: it opens on three or more backticks
// or tildes and closes only on the same character, repeated at least as many
// times as the opener and with nothing else on the line. A ``` block closed
// with ~~~ stays fenced instead of flipping the state.
type fenced struct {
	char byte
	run  int
}

// step feeds one line to the state and reports whether the line belongs to a
// fenced block, opener and closer included.
func (f *fenced) step(line string) bool {
	trimmed := strings.TrimSpace(line)
	char, run := fenceRun(trimmed)
	if f.run == 0 {
		if run < 3 {
			return false
		}
		f.char, f.run = char, run
		return true
	}
	if char == f.char && run >= f.run && run == len(trimmed) {
		f.char, f.run = 0, 0
	}
	return true
}

// fenceRun returns the fence character a line starts with and how many of it.
func fenceRun(s string) (byte, int) {
	if s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	n := 0
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return s[0], n
}

// anchorCache reads each linked Markdown file once and keeps the set of
// headings it produces.
type anchorCache struct {
	anchors map[string]map[string]bool
}

func newAnchorCache() *anchorCache {
	return &anchorCache{anchors: map[string]map[string]bool{}}
}

func (c *anchorCache) produces(root, path, anchor string) (bool, error) {
	set, ok := c.anchors[path]
	if !ok {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
		set = headings(data)
		c.anchors[path] = set
	}
	return set[anchor], nil
}

// headings collects the anchors GitHub generates for a file, skipping fenced
// blocks so an illustrative `# comment` in a code sample is not a heading.
// Repeated headings are not de-duplicated (`-1`): no document here repeats one,
// and a miss only means the anchor is reported, never silently accepted.
func headings(data []byte) map[string]bool {
	set := map[string]bool{}
	var f fenced
	for line := range strings.SplitSeq(string(data), "\n") {
		if f.step(line) {
			continue
		}
		text, ok := heading(strings.TrimSpace(line))
		if ok {
			set[slug(text)] = true
		}
	}
	return set
}

// heading returns the text of an ATX heading, `#` through `######`, without the
// optional closing `#` run that GitHub does not read as text.
func heading(line string) (string, bool) {
	i := 0
	for i < len(line) && line[i] == '#' {
		i++
	}
	if i == 0 || i > 6 || i >= len(line) || line[i] != ' ' {
		return "", false
	}
	text := strings.TrimSpace(line[i:])
	if closing := strings.TrimRight(text, "#"); len(closing) < len(text) {
		// A closing run is only a closing run when nothing but spaces precedes
		// it: `## Foo ##` closes, `## Foo#` keeps the hash as text.
		if closing == "" || strings.HasSuffix(closing, " ") {
			text = strings.TrimSpace(closing)
		}
	}
	return text, true
}

// inlineLink matches a Markdown link; GitHub keeps the text and drops the URL
// when it slugs a heading.
var inlineLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// slug follows GitHub: lower case, letters and digits kept (accents included),
// spaces turned into dashes, everything else dropped.
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(inlineLink.ReplaceAllString(text, "$1")) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune('-')
		}
	}
	return b.String()
}

// surface is the command tree the binary actually exposes, read from the same
// constructor the binary runs.
type surface struct {
	commands map[string]*cobra.Command
	root     map[string]bool
	launch   map[string]bool
}

// launchCommand passes everything after the profile name to opencode, so only
// the flags in front of it are claims about ocp's own surface.
const launchCommand = "open"

func cliSurface() *surface {
	root := cli.NewRootCmd(&cli.Env{})
	// Cobra adds help and completion lazily, during Execute; without them the
	// documented `ocp help` and `ocp completion bash` would look like typos.
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	s := &surface{
		commands: map[string]*cobra.Command{},
		root:     map[string]bool{},
		launch:   map[string]bool{},
	}
	for _, name := range cli.RootFlags() {
		s.root[name] = true
	}
	for _, name := range cli.LaunchFlags() {
		s.launch[name] = true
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
	if path == launchCommand {
		// The launch command parses its own flags by hand, because
		// DisableFlagParsing keeps opencode's away from cobra; the table it
		// reads is the one exported here.
		return s.launch[flag]
	}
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

// checkCommands holds every `ocp` line to the command tree: the first token is
// a command, so there is nothing to tell a profile name from a command.
func checkCommands(doc string, data []byte, s *surface) []finding {
	lines := strings.Split(string(data), "\n")
	var findings []finding
	for i, line := range lines {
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
				"unknown command %q", args[0])})
			continue
		}
		if path == launchCommand {
			// Everything after the profile belongs to opencode.
			rest = beforeProfile(rest)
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

// beforeProfile keeps the flags in front of the profile name; from there on the
// line is opencode's, and its flags are not ours to check.
func beforeProfile(args []string) []string {
	for i, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return args[:i]
		}
	}
	return args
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
