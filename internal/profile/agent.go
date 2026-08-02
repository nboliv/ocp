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

// Agent é um arquivo .md dentro de agent/.
type Agent struct {
	// Name é o campo "name:" do frontmatter, ou o nome do arquivo sem .md.
	Name string
	// Description é o campo "description:" do frontmatter (pode ser vazio).
	Description string
	// File é o caminho absoluto do arquivo.
	File string
}

// ListAgents devolve os agentes de um perfil em ordem alfabética.
// Um perfil sem diretório agent/ devolve lista vazia, sem erro.
func ListAgents(profileDir string) ([]Agent, error) {
	dir := filepath.Join(profileDir, AgentDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
	}

	agents := make([]Agent, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		path := filepath.Join(dir, name)
		base := strings.TrimSuffix(name, filepath.Ext(name))

		agent := Agent{Name: base, File: path}
		if data, err := os.ReadFile(path); err == nil {
			fm := ParseFrontmatter(data)
			if v := fm.String("name"); v != "" {
				agent.Name = v
			}
			agent.Description = fm.String("description")
		}
		agents = append(agents, agent)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	return agents, nil
}
