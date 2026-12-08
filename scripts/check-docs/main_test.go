package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// tree writes files under a temporary root and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func findingsFor(t *testing.T, root string, docs ...string) []string {
	t.Helper()
	got, err := check(root, docs)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(got))
	for i, f := range got {
		out[i] = f.String()
	}
	return out
}

func wantOne(t *testing.T, got []string, parts ...string) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("findings = %v, want exactly one", got)
	}
	for _, part := range parts {
		if !strings.Contains(got[0], part) {
			t.Errorf("%q does not mention %q", got[0], part)
		}
	}
}

func TestCitationMissingFile(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/gone/file.go:3` for the detail.\n",
		"internal/kept/file.go": "package kept\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "README.md:1:", "internal/gone/file.go", "no such file")
}

func TestCitationLineOutOfRange(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/kept/file.go:5`.\n",
		"internal/kept/file.go": "package kept\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "internal/kept/file.go:5", "1 lines")
}

func TestCitationRangeEndOutOfRange(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/kept/file.go:1-9`.\n",
		"internal/kept/file.go": "package kept\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "internal/kept/file.go:9", "1 lines")
}

func TestCitationValid(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/kept/file.go:1` and `internal/kept/file.go:1-1`.\n",
		"internal/kept/file.go": "package kept\n",
	})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// A bare file name names no directory, so the rule cannot resolve it without
// guessing; it is skipped rather than reported.
func TestCitationIgnoresBareName(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "See `root.go:72`.\n"})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// The rules apply per file, so a citation broken in one language and not the
// other is reported against the file that carries it.
func TestBothReadmesScanned(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/kept/file.go:1`.\n",
		"README.pt-BR.md":       "Veja `internal/gone/file.go:1`.\n",
		"internal/kept/file.go": "package kept\n",
	})
	got := findingsFor(t, root, "README.md", "README.pt-BR.md")
	wantOne(t, got, "README.pt-BR.md:1:", "internal/gone/file.go")
}

func TestIdempotent(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":             "See `internal/gone/file.go:3` and `internal/kept/file.go:1`.\n",
		"internal/kept/file.go": "package kept\n",
	})
	first := findingsFor(t, root, "README.md")
	second := findingsFor(t, root, "README.md")
	if !reflect.DeepEqual(first, second) {
		t.Errorf("second run = %v, want %v", second, first)
	}
	body, err := os.ReadFile(filepath.Join(root, "internal/kept/file.go"))
	if err != nil || string(body) != "package kept\n" {
		t.Errorf("the tree changed under the checker: %q, %v", body, err)
	}
}

const scaffoldDoc = "`ocp new backend` generates:\n\n" +
	"<!-- docs:scaffold backend/opencode.json -->\n" +
	"```jsonc\n// backend/opencode.json\n{\n" +
	"  \"$schema\": \"https://opencode.ai/config.json\",\n" +
	"  \"default_agent\": \"backend\"\n}\n```\n"

const agentDoc = "<!-- docs:scaffold backend/agent/backend.md -->\n" +
	"```markdown\n<!-- backend/agent/backend.md -->\n---\nname: backend\n" +
	"description: Main agent of the backend profile\nmode: primary\n---\n\n# backend\n\n" +
	"Describe here how this profile's agent should behave: project context,\n" +
	"conventions, preferred tools, and what it should and should not do.\n```\n"

func TestScaffoldClean(t *testing.T) {
	root := tree(t, map[string]string{"README.md": scaffoldDoc + "\n" + agentDoc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// A template that changed and a block that did not is the drift the rule
// exists for: the first differing line says where to look.
func TestScaffoldDrift(t *testing.T) {
	drifted := strings.Replace(scaffoldDoc, `"default_agent": "backend"`, `"default_agent": "staging"`, 1)
	root := tree(t, map[string]string{"README.md": drifted})
	wantOne(t, findingsFor(t, root, "README.md"), "README.md:", "backend/opencode.json", "differs from `ocp new` at line 3")
}

// Prose inside a marked block is part of the contract, not decoration.
func TestScaffoldProseChanged(t *testing.T) {
	drifted := strings.Replace(agentDoc, "conventions, preferred tools", "habits, preferred tools", 1)
	root := tree(t, map[string]string{"README.md": drifted})
	wantOne(t, findingsFor(t, root, "README.md"), "backend/agent/backend.md", "differs from `ocp new`")
}

func TestScaffoldAnnotationMismatch(t *testing.T) {
	drifted := strings.Replace(scaffoldDoc, "// backend/opencode.json", "// backend/other.json", 1)
	root := tree(t, map[string]string{"README.md": drifted})
	wantOne(t, findingsFor(t, root, "README.md"), "backend/opencode.json", "not its path")
}

func TestScaffoldUnmarkedIgnored(t *testing.T) {
	unmarked := strings.Replace(scaffoldDoc, "<!-- docs:scaffold backend/opencode.json -->\n", "", 1)
	root := tree(t, map[string]string{"README.md": unmarked})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

func TestScaffoldFileTheScaffolderDoesNotWrite(t *testing.T) {
	doc := "<!-- docs:scaffold backend/nope.txt -->\n```\nanything\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	wantOne(t, findingsFor(t, root, "README.md"), "backend/nope.txt", "does not create it")
}

func TestCommandUnknownFlag(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp show backend --nope\n```\n"})
	wantOne(t, findingsFor(t, root, "README.md"), "ocp show", "--nope")
}

func TestCommandUnknownCommand(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp inspect backend\n```\n"})
	wantOne(t, findingsFor(t, root, "README.md"), `unknown command "inspect"`)
}

// The rule verifies what the documentation claims, never what it omits.
func TestUndocumentedSurfaceIsFine(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp list\n```\n"})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// The marker bought nothing once the first token became a command, so the
// checker does not honour it: a marked block is a claim like any other.
func TestIllustrativeMarkerHasNoEffect(t *testing.T) {
	doc := "<!-- docs:illustrative -->\n```console\n$ ocp bakend\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	wantOne(t, findingsFor(t, root, "README.md"), `unknown command "bakend"`)
}

// The launch command hands everything after the profile to opencode, so those
// flags are not claims about ocp's own surface.
func TestLaunchPassthroughIsNotChecked(t *testing.T) {
	doc := "```console\n$ ocp open backend --model anthropic/claude-opus-5\n" +
		"$ ocp open backend run \"explain the billing module\"\n" +
		"$ ocp open bakend\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// Before the profile, the flags are ocp's: they come from the same table the
// binary reads.
func TestLaunchFlagsBeforeTheProfile(t *testing.T) {
	doc := "```console\n$ ocp open --shared backend\n$ ocp open --strict backend\n" +
		"$ ocp open --no-rename backend\n$ ocp open --nope backend\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	wantOne(t, findingsFor(t, root, "README.md"), "`ocp open` does not accept --nope")
}

func TestCommandAliasResolves(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp mv backend api\n```\n"})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

func TestCommandFlagForms(t *testing.T) {
	doc := "```console\n$ ocp show backend --json | jq -r .default_agent\n" +
		"$ ocp exec backend -- opencode --anything\n" +
		"$ ocp clear backend -f\n" +
		"$ ocp --version\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

func TestRootFlagUnknown(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp --nope backend\n```\n"})
	wantOne(t, findingsFor(t, root, "README.md"), "unknown root flag", "--nope")
}

// Every leading root flag is a claim, not just the first one on the line.
func TestRootFlagAfterAValidOne(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp --version --nope\n```\n"})
	wantOne(t, findingsFor(t, root, "README.md"), "unknown root flag", "--nope")
}

// An alias names the same command at its parent's level: `ls` is `list`, not
// `list ls`.
func TestAliasAtParentLevel(t *testing.T) {
	doc := "```console\n$ ocp ls --json\n$ ocp move backend api\n$ ocp rm api\n$ ocp agents remove backend reviewer\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// Cobra adds help and completion lazily; the surface has to know them or the
// documentation that shows them looks like a typo.
func TestHelpAndCompletionCommands(t *testing.T) {
	doc := "```console\n$ ocp completion bash\n$ ocp list --help\n$ ocp help list\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

func TestArityTooManyArguments(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "```console\n$ ocp list extra\n```\n"})
	wantOne(t, findingsFor(t, root, "README.md"), "`ocp list` takes no arguments", "passes 1")
}

// A nested command that disappears leaves its name behind as a positional
// argument, so the arity of the command that remains is what catches it.
func TestArityCatchesRemovedNestedCommand(t *testing.T) {
	doc := "```console\n$ ocp agents rm backend reviewer\n$ ocp agents backend reviewer\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	got := findingsFor(t, root, "README.md")
	wantOne(t, got, "README.md:3:", "`ocp agents` takes 1 argument", "passes 2")
}

// A bare name is only knowable when that file sits at the repository root.
func TestCitationBareNameAtRoot(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md": "See `Makefile:1` and `Makefile:999` and `root.go:72`.\n",
		"Makefile":  "all:\n\ttrue\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "Makefile:999", "2 lines")
}

func TestLinkMissingFile(t *testing.T) {
	root := tree(t, map[string]string{"README.md": "See [the split](docs/gone.md).\n"})
	wantOne(t, findingsFor(t, root, "README.md"), "README.md:1:", "docs/gone.md", "no such file")
}

// The default macOS filesystem folds case, so a link that only differs in case
// passes locally and 404s on the case-sensitive Linux CI.
func TestLinkCaseMismatch(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":         "See [isolation](docs/Isolation.md).\n",
		"docs/isolation.md": "# Isolation\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "docs/Isolation.md", "no such file")
}

func TestLinkMissingHeading(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":         "See [isolation](docs/isolation.md#the-gap).\n",
		"docs/isolation.md": "# How the isolation works\n\n## The shadow HOME\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "docs/isolation.md#the-gap", "no such heading")
}

// The anchor is what a split breaks: the heading moves with the section, but
// the link keeps naming the old page.
func TestLinkHeadingResolves(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md": "See [home](docs/isolation.md#the-shadow-home), " +
			"[strict](#strict-mode-closing-the-gap) and [pt](README.pt-BR.md#o-problema).\n" +
			"\n## Strict mode: closing the gap\n",
		"docs/isolation.md": "# Isolation\n\n## The shadow HOME\n\n```\n# not a heading\n```\n",
		"README.pt-BR.md":   "# ocp\n\n## O problema\n",
	})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// Accents and backticks are part of the heading text but not of the anchor.
func TestLinkHeadingSlug(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":         "[strict](docs/isolation.md#strict-mode-fechando-a-brecha)\n",
		"docs/isolation.md": "# Isolamento\n\n## Strict mode: fechando a brecha\n\n## `ocp mv`\n",
	})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// A heading that carries a link keeps the link's text in its anchor, and a
// closing `#` run is not text: GitHub says #foo-bar and #foo here.
func TestLinkHeadingLinkTextAndClosingHashes(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md": "[a](#foo-bar) [b](#foo)\n\n" +
			"## Foo [bar](https://example.com/bar)\n\n## Foo ##\n",
	})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// External links, site-absolute paths and anything inside a fenced block are
// not claims about this tree.
func TestLinkIgnoresWhatItCannotCheck(t *testing.T) {
	doc := "[site](https://opencode.ai/docs) [mail](mailto:x@y.z) [abs](/issues)\n\n" +
		"```\n[example](docs/not-there.md)\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// A reference definition is a link the pages use; it has to resolve too.
func TestLinkReferenceDefinition(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md": "[isolation][iso] and [env][env]\n\n" +
			"[iso]: docs/isolation.md\n[env]: docs/gone.md\n",
		"docs/isolation.md": "# Isolation\n",
	})
	wantOne(t, findingsFor(t, root, "README.md"), "README.md:4:", "docs/gone.md", "no such file")
}

// An angle-bracketed destination may hold spaces, and it is still a claim.
func TestLinkDestinationWithSpaces(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":        "[plan](<docs/the plan.md>)\n",
		"docs/the plan.md": "# The plan\n",
	})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// A page inside docs/ links back up and sideways; both resolve from its own
// directory.
func TestLinkRelativeToTheLinkingFile(t *testing.T) {
	root := tree(t, map[string]string{
		"README.md":           "# ocp\n",
		"docs/isolation.md":   "[back](../README.md) [env](environment.md#variables)\n",
		"docs/environment.md": "# Environment\n\n## Variables\n",
	})
	if got := findingsFor(t, root, "docs/isolation.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// CommonMark closes a fence only with the same character it opened with, so a
// ``` block "closed" by ~~~ is still open: what follows is not a link claim.
func TestFenceMismatchedMarkers(t *testing.T) {
	doc := "```\n[gone](docs/gone.md)\n~~~\n[also-gone](docs/gone2.md)\n```\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}

// The closing fence has to be at least as long as the opener.
func TestFenceShorterCloser(t *testing.T) {
	doc := "````\n```\n[gone](docs/gone.md)\n````\n"
	root := tree(t, map[string]string{"README.md": doc})
	if got := findingsFor(t, root, "README.md"); len(got) != 0 {
		t.Errorf("findings = %v, want none", got)
	}
}
