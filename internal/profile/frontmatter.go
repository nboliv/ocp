package profile

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Frontmatter is the YAML block at the top of a markdown file.
type Frontmatter map[string]any

// String returns the scalar value of a key as text, or "" if the key does not
// exist or is not a scalar.
func (f Frontmatter) String(key string) string {
	if f == nil {
		return ""
	}
	v, ok := f[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case bool, int, int64, float64:
		return fmt.Sprint(t)
	default:
		return ""
	}
}

// splitFrontmatter separates the YAML block delimited by "---" from the rest of
// the file. It returns ok=false when the file has no frontmatter.
func splitFrontmatter(data []byte) (block string, startLine, endLine int, ok bool) {
	text := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r ") != "---" {
		return "", 0, 0, false
	}
	for i := 1; i < len(lines); i++ {
		switch strings.TrimRight(lines[i], "\r ") {
		case "---", "...":
			return strings.Join(lines[1:i], "\n"), 1, i, true
		}
	}
	return "", 0, 0, false
}

// ParseFrontmatter reads the YAML frontmatter of a markdown file. Files without
// frontmatter (or with invalid YAML) return an empty map, with no error: a
// listing must not break because of one malformed file.
func ParseFrontmatter(data []byte) Frontmatter {
	block, _, _, ok := splitFrontmatter(data)
	if !ok || strings.TrimSpace(block) == "" {
		return Frontmatter{}
	}
	var m map[string]any
	if err := yaml.Unmarshal([]byte(block), &m); err != nil || m == nil {
		return Frontmatter{}
	}
	return Frontmatter(m)
}

var fieldRe = regexp.MustCompile(`^(\s*)([A-Za-z0-9_.-]+)(\s*):(.*)$`)

// SetFrontmatterField replaces the value of a scalar frontmatter key,
// preserving the rest of the file byte for byte. It returns changed=false when
// the file has no frontmatter or the key does not exist.
func SetFrontmatterField(data []byte, key, value string) ([]byte, bool) {
	_, start, end, ok := splitFrontmatter(data)
	if !ok {
		return data, false
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(text, "\n")

	for i := start; i < end; i++ {
		m := fieldRe.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil || m[2] != key {
			continue
		}
		lines[i] = fmt.Sprintf("%s%s%s: %s", m[1], m[2], m[3], yamlScalar(value))
		return []byte(strings.Join(lines, "\n")), true
	}
	return data, false
}

var plainScalarRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\-/ ]*$`)

// yamlScalar returns the value ready to be written as YAML, quoted only when
// necessary.
func yamlScalar(v string) string {
	if plainScalarRe.MatchString(v) && v == strings.TrimSpace(v) {
		return v
	}
	return fmt.Sprintf("%q", v)
}
