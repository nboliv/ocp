package profile

import "testing"

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name            string
		input           string
		wantName        string
		wantDescription string
	}{
		{
			name:            "complete",
			input:           "---\nname: backend\ndescription: Backend agent\n---\n\nbody\n",
			wantName:        "backend",
			wantDescription: "Backend agent",
		},
		{
			name:     "no description",
			input:    "---\nname: backend\n---\n",
			wantName: "backend",
		},
		{
			name:  "no frontmatter",
			input: "# title\n\ntext\n",
		},
		{
			name:  "missing opening delimiter",
			input: "name: backend\n---\n",
		},
		{
			name:  "unclosed frontmatter",
			input: "---\nname: backend\n",
		},
		{
			name:            "closed with ellipsis",
			input:           "---\nname: backend\ndescription: x\n...\n",
			wantName:        "backend",
			wantDescription: "x",
		},
		{
			name:            "with CRLF",
			input:           "---\r\nname: backend\r\ndescription: Agent\r\n---\r\n",
			wantName:        "backend",
			wantDescription: "Agent",
		},
		{
			name:            "description with quotes and a colon",
			input:           "---\ndescription: \"Does X: fast\"\n---\n",
			wantDescription: "Does X: fast",
		},
		{
			name:            "multiline description",
			input:           "---\ndescription: >-\n  line one\n  line two\n---\n",
			wantDescription: "line one line two",
		},
		{
			name:  "invalid yaml does not break",
			input: "---\nname: [this: not\n---\n",
		},
		{
			name:  "empty frontmatter",
			input: "---\n---\n",
		},
		{
			name:  "non-scalar description is ignored",
			input: "---\ndescription:\n  - a\n  - b\n---\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fm := ParseFrontmatter([]byte(tc.input))
			if got := fm.String("name"); got != tc.wantName {
				t.Errorf("name = %q, want %q", got, tc.wantName)
			}
			if got := fm.String("description"); got != tc.wantDescription {
				t.Errorf("description = %q, want %q", got, tc.wantDescription)
			}
		})
	}
}

func TestSetFrontmatterField(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		value       string
		want        string
		wantChanged bool
	}{
		{
			name:        "replaces while preserving the body",
			input:       "---\nname: backend\ndescription: x\n---\n\n# backend\n",
			value:       "backend-v2",
			want:        "---\nname: backend-v2\ndescription: x\n---\n\n# backend\n",
			wantChanged: true,
		},
		{
			name:        "preserves indentation and spacing",
			input:       "---\n  name   : backend\n---\n",
			value:       "new",
			want:        "---\n  name   : new\n---\n",
			wantChanged: true,
		},
		{
			name:        "quotes when the value needs it",
			input:       "---\nname: backend\n---\n",
			value:       "with: a colon",
			want:        "---\nname: \"with: a colon\"\n---\n",
			wantChanged: true,
		},
		{
			name:  "no frontmatter changes nothing",
			input: "# just markdown\nname: backend\n",
			value: "new",
			want:  "# just markdown\nname: backend\n",
		},
		{
			name:  "a missing key changes nothing",
			input: "---\ndescription: x\n---\n",
			value: "new",
			want:  "---\ndescription: x\n---\n",
		},
		{
			name:  "does not touch occurrences outside the frontmatter",
			input: "---\ndescription: x\n---\n\nname: backend\n",
			value: "new",
			want:  "---\ndescription: x\n---\n\nname: backend\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := SetFrontmatterField([]byte(tc.input), "name", tc.value)
			if changed != tc.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tc.wantChanged)
			}
			if string(got) != tc.want {
				t.Errorf("result =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestSetFrontmatterFieldRoundTrips(t *testing.T) {
	input := []byte("---\nname: old\ndescription: kept\nmode: primary\n---\n\nbody\n")
	out, changed := SetFrontmatterField(input, "name", "new")
	if !changed {
		t.Fatal("expected changed=true")
	}
	fm := ParseFrontmatter(out)
	if got := fm.String("name"); got != "new" {
		t.Errorf("name = %q", got)
	}
	if got := fm.String("description"); got != "kept" {
		t.Errorf("description = %q", got)
	}
	if got := fm.String("mode"); got != "primary" {
		t.Errorf("mode = %q", got)
	}
}
