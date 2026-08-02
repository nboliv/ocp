package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill é um subdiretório de skills/ contendo (idealmente) um SKILL.md.
type Skill struct {
	// Name é o campo "name:" do SKILL.md, ou o nome do diretório.
	Name string
	// Description é o campo "description:" do SKILL.md (pode ser vazio).
	Description string
	// Dir é o caminho absoluto do diretório da skill.
	Dir string
	// HasManifest indica se o SKILL.md existe.
	HasManifest bool
}

// ListSkills devolve as skills de um perfil em ordem alfabética.
// Um perfil sem diretório skills/ devolve lista vazia, sem erro.
func ListSkills(profileDir string) ([]Skill, error) {
	dir := filepath.Join(profileDir, SkillsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
	}

	skills := make([]Skill, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		sub := filepath.Join(dir, name)
		if !e.IsDir() {
			info, err := os.Stat(sub)
			if err != nil || !info.IsDir() {
				continue
			}
		}

		skill := Skill{Name: name, Dir: sub}
		if data, err := os.ReadFile(filepath.Join(sub, SkillFile)); err == nil {
			skill.HasManifest = true
			fm := ParseFrontmatter(data)
			if v := fm.String("name"); v != "" {
				skill.Name = v
			}
			skill.Description = fm.String("description")
		}
		skills = append(skills, skill)
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills, nil
}
