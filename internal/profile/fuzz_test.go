package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzValidateName pins the property SECURITY.md calls the path-traversal
// guard: a name that validates must keep the profile inside the profiles root.
// A single escaping input here is a real isolation bug.
func FuzzValidateName(f *testing.F) {
	for _, seed := range []string{
		"backend", "backend-v2", "a/b", "a\\b", "..", ".", ".hidden",
		"", " ", " spaced ", "a/../b", "a/../../etc", "/etc/passwd", "agent.md",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if ValidateName(name) != nil {
			return
		}
		root := t.TempDir()
		got := filepath.Join(root, name)
		if got != filepath.Clean(root)+string(os.PathSeparator)+name {
			t.Fatalf("ValidateName(%q) accepted a name that escapes the root: %q", name, got)
		}
	})
}

// FuzzParseFrontmatter feeds arbitrary bytes: a listing must never panic on a
// malformed agent/skill file, whatever the walk finds.
func FuzzParseFrontmatter(f *testing.F) {
	for _, seed := range []string{
		"---\nname: backend\ndescription: Backend agent\n---\n\nbody\n",
		"---\nname: backend\n---\n",
		"# title\n\ntext\n",
		"---\nname: [this: not\n---\n",
		"---\r\nname: backend\r\n---\r\n",
		"\ufeff---\nname: x\n...\n",
		"---\n---\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		ParseFrontmatter(data) // must not panic
	})
}

// FuzzSetFrontmatterField is the write side of the rename path. SetFrontmatter-
// Field rewrites a single line inside the frontmatter and must leave every
// other line byte for byte: a bad edit here silently corrupts an agent file.
// The invariant is deliberately about the edit rather than YAML round-tripping,
// because the function is line-based and does not validate YAML.
func FuzzSetFrontmatterField(f *testing.F) {
	for _, seed := range []string{
		"---\nname: backend\ndescription: x\n---\n\n# backend\n",
		"---\n  name   : backend\n---\n",
		"---\ndescription: x\n---\n",
		"---\ndescription: x\n---\n\nname: backend\n",
		"# just markdown\nname: backend\n",
		"---\r\nname: old\r\n---\r\n",
		"---\nname:0\n0\n---",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		const value = "newname"
		out, changed := SetFrontmatterField(data, "name", value)
		if !changed {
			return
		}
		inLines := strings.Split(string(data), "\n")
		outLines := strings.Split(string(out), "\n")
		if len(inLines) != len(outLines) {
			t.Fatalf("changed=true altered the line count: %d -> %d", len(inLines), len(outLines))
		}
		diffs := 0
		for i := range inLines {
			if inLines[i] == outLines[i] {
				continue
			}
			diffs++
			if !strings.Contains(outLines[i], value) {
				t.Fatalf("changed line %q does not carry the new value %q", outLines[i], value)
			}
		}
		if diffs != 1 {
			t.Fatalf("changed=true touched %d lines, want exactly 1\ninput: %q\noutput: %q", diffs, data, out)
		}
	})
}

// Ensure the parser treats a lone UTF-8 BOM as frontmatter-eligible, matching
// splitFrontmatter's TrimPrefix. Kept as a plain test so the fuzz seed above
// has a readable counterpart.
func TestParseFrontmatterBOM(t *testing.T) {
	fm := ParseFrontmatter([]byte("\ufeff---\nname: backend\n---\n"))
	if got := fm.String("name"); got != "backend" {
		t.Fatalf("name = %q, want %q", got, "backend")
	}
}
