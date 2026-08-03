package profile

// Skill é um subdiretório de skills/ (ou skill/) contendo um SKILL.md.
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
// Um perfil sem diretório de skills devolve lista vazia, sem erro.
func ListSkills(profileDir string) ([]Skill, error) {
	entries, err := List(profileDir, KindSkill)
	if err != nil {
		return nil, err
	}
	skills := make([]Skill, 0, len(entries))
	for _, e := range entries {
		skills = append(skills, Skill{
			Name:        e.Name,
			Description: e.Description,
			Dir:         e.Path,
			HasManifest: e.HasManifest,
		})
	}
	return skills, nil
}
