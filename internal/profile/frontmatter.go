package profile

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Frontmatter é o bloco YAML no topo de um arquivo markdown.
type Frontmatter map[string]any

// String devolve o valor escalar de uma chave como texto, ou "" se a chave
// não existir ou não for escalar.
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

// splitFrontmatter separa o bloco YAML delimitado por "---" do restante do
// arquivo. Retorna ok=false quando o arquivo não tem frontmatter.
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

// ParseFrontmatter lê o frontmatter YAML de um markdown. Arquivos sem
// frontmatter (ou com YAML inválido) devolvem um mapa vazio, sem erro: a
// listagem não deve quebrar por causa de um arquivo mal formado.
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

// SetFrontmatterField substitui o valor de uma chave escalar do frontmatter,
// preservando o resto do arquivo byte a byte. Devolve changed=false quando o
// arquivo não tem frontmatter ou a chave não existe.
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

// yamlScalar devolve o valor pronto para ser escrito em YAML, com aspas
// apenas quando necessário.
func yamlScalar(v string) string {
	if plainScalarRe.MatchString(v) && v == strings.TrimSpace(v) {
		return v
	}
	return fmt.Sprintf("%q", v)
}
