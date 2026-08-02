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
			name:            "completo",
			input:           "---\nname: backend\ndescription: Agente de backend\n---\n\ncorpo\n",
			wantName:        "backend",
			wantDescription: "Agente de backend",
		},
		{
			name:     "sem description",
			input:    "---\nname: backend\n---\n",
			wantName: "backend",
		},
		{
			name:  "sem frontmatter",
			input: "# título\n\ntexto\n",
		},
		{
			name:  "delimitador de abertura ausente",
			input: "name: backend\n---\n",
		},
		{
			name:  "frontmatter não fechado",
			input: "---\nname: backend\n",
		},
		{
			name:            "fechado com reticências",
			input:           "---\nname: backend\ndescription: x\n...\n",
			wantName:        "backend",
			wantDescription: "x",
		},
		{
			name:            "com CRLF",
			input:           "---\r\nname: backend\r\ndescription: Agente\r\n---\r\n",
			wantName:        "backend",
			wantDescription: "Agente",
		},
		{
			name:            "description com aspas e dois-pontos",
			input:           "---\ndescription: \"Faz X: rápido\"\n---\n",
			wantDescription: "Faz X: rápido",
		},
		{
			name:            "description multilinha",
			input:           "---\ndescription: >-\n  linha um\n  linha dois\n---\n",
			wantDescription: "linha um linha dois",
		},
		{
			name:  "yaml inválido não quebra",
			input: "---\nname: [isso: não\n---\n",
		},
		{
			name:  "frontmatter vazio",
			input: "---\n---\n",
		},
		{
			name:  "description não escalar é ignorada",
			input: "---\ndescription:\n  - a\n  - b\n---\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fm := ParseFrontmatter([]byte(tc.input))
			if got := fm.String("name"); got != tc.wantName {
				t.Errorf("name = %q, quer %q", got, tc.wantName)
			}
			if got := fm.String("description"); got != tc.wantDescription {
				t.Errorf("description = %q, quer %q", got, tc.wantDescription)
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
			name:        "substitui preservando o corpo",
			input:       "---\nname: backend\ndescription: x\n---\n\n# backend\n",
			value:       "backend-v2",
			want:        "---\nname: backend-v2\ndescription: x\n---\n\n# backend\n",
			wantChanged: true,
		},
		{
			name:        "preserva indentação e espaçamento",
			input:       "---\n  name   : backend\n---\n",
			value:       "novo",
			want:        "---\n  name   : novo\n---\n",
			wantChanged: true,
		},
		{
			name:        "aspas quando o valor precisa",
			input:       "---\nname: backend\n---\n",
			value:       "com: dois-pontos",
			want:        "---\nname: \"com: dois-pontos\"\n---\n",
			wantChanged: true,
		},
		{
			name:  "sem frontmatter não altera nada",
			input: "# só markdown\nname: backend\n",
			value: "novo",
			want:  "# só markdown\nname: backend\n",
		},
		{
			name:  "chave ausente não altera nada",
			input: "---\ndescription: x\n---\n",
			value: "novo",
			want:  "---\ndescription: x\n---\n",
		},
		{
			name:  "não mexe em ocorrências fora do frontmatter",
			input: "---\ndescription: x\n---\n\nname: backend\n",
			value: "novo",
			want:  "---\ndescription: x\n---\n\nname: backend\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := SetFrontmatterField([]byte(tc.input), "name", tc.value)
			if changed != tc.wantChanged {
				t.Errorf("changed = %v, quer %v", changed, tc.wantChanged)
			}
			if string(got) != tc.want {
				t.Errorf("resultado =\n%q\nquer\n%q", got, tc.want)
			}
		})
	}
}

func TestSetFrontmatterFieldRoundTrips(t *testing.T) {
	input := []byte("---\nname: antigo\ndescription: mantida\nmode: primary\n---\n\ncorpo\n")
	out, changed := SetFrontmatterField(input, "name", "novo")
	if !changed {
		t.Fatal("esperava changed=true")
	}
	fm := ParseFrontmatter(out)
	if got := fm.String("name"); got != "novo" {
		t.Errorf("name = %q", got)
	}
	if got := fm.String("description"); got != "mantida" {
		t.Errorf("description = %q", got)
	}
	if got := fm.String("mode"); got != "primary" {
		t.Errorf("mode = %q", got)
	}
}
