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

// pluginExts são as extensões reconhecidas pelo OpenCode em plugin/.
var pluginExts = map[string]bool{".js": true, ".ts": true}

// Plugin é um arquivo .js/.ts dentro de plugin/.
type Plugin struct {
	// Name é o nome do arquivo sem extensão.
	Name string
	// File é o caminho absoluto do arquivo.
	File string
}

// ListPlugins devolve os plugins de um perfil em ordem alfabética.
// Um perfil sem diretório plugin/ devolve lista vazia, sem erro.
func ListPlugins(profileDir string) ([]Plugin, error) {
	dir := filepath.Join(profileDir, PluginDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("não foi possível ler %s: %w", dir, err)
	}

	plugins := make([]Plugin, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !pluginExts[ext] {
			continue
		}
		plugins = append(plugins, Plugin{
			Name: strings.TrimSuffix(name, filepath.Ext(name)),
			File: filepath.Join(dir, name),
		})
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Name < plugins[j].Name })
	return plugins, nil
}
