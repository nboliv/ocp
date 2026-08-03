package profile

// Command é um arquivo .md dentro de command/ (ou commands/).
type Command struct {
	// Name é o campo "name:" do frontmatter, ou o nome do arquivo sem .md.
	Name string
	// Description é o campo "description:" do frontmatter (pode ser vazio).
	Description string
	// File é o caminho absoluto do arquivo.
	File string
}

// ListCommands devolve os comandos de um perfil em ordem alfabética.
// Um perfil sem diretório de comandos devolve lista vazia, sem erro.
func ListCommands(profileDir string) ([]Command, error) {
	entries, err := List(profileDir, KindCommand)
	if err != nil {
		return nil, err
	}
	commands := make([]Command, 0, len(entries))
	for _, e := range entries {
		commands = append(commands, Command{Name: e.Name, Description: e.Description, File: e.Path})
	}
	return commands, nil
}
