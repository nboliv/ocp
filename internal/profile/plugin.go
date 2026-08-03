package profile

// pluginExts são as extensões reconhecidas pelo OpenCode em plugin/.
var pluginExts = map[string]bool{".js": true, ".ts": true}

// Plugin é um arquivo .js/.ts dentro de plugin/ (ou plugins/).
type Plugin struct {
	// Name é o nome do arquivo sem extensão.
	Name string
	// File é o caminho absoluto do arquivo.
	File string
}

// ListPlugins devolve os plugins de um perfil em ordem alfabética.
// Um perfil sem diretório de plugins devolve lista vazia, sem erro.
func ListPlugins(profileDir string) ([]Plugin, error) {
	entries, err := List(profileDir, KindPlugin)
	if err != nil {
		return nil, err
	}
	plugins := make([]Plugin, 0, len(entries))
	for _, e := range entries {
		plugins = append(plugins, Plugin{Name: e.Name, File: e.Path})
	}
	return plugins, nil
}
