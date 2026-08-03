package profile

// Agent é um arquivo .md dentro de agent/ (ou agents/).
type Agent struct {
	// Name é o campo "name:" do frontmatter, ou o nome do arquivo sem .md.
	Name string
	// Description é o campo "description:" do frontmatter (pode ser vazio).
	Description string
	// File é o caminho absoluto do arquivo.
	File string
}

// ListAgents devolve os agentes de um perfil em ordem alfabética.
// Um perfil sem diretório de agentes devolve lista vazia, sem erro.
func ListAgents(profileDir string) ([]Agent, error) {
	entries, err := List(profileDir, KindAgent)
	if err != nil {
		return nil, err
	}
	agents := make([]Agent, 0, len(entries))
	for _, e := range entries {
		agents = append(agents, Agent{Name: e.Name, Description: e.Description, File: e.Path})
	}
	return agents, nil
}
