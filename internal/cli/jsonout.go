package cli

// Saída em JSON.
//
// Todo comando de leitura aceita --json. A saída legível é feita para os olhos
// e muda quando melhora; o JSON é um contrato com scripts, statuslines e com o
// próprio shell de quem automatiza o ocp. Manter os dois lado a lado evita que
// alguém tenha que reparsear tabelas alinhadas com tabwriter.

import (
	"encoding/json"
	"io"

	"github.com/spf13/cobra"
)

// writeJSON imprime v indentado e terminado em nova linha.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// addJSONFlag pendura o --json no comando.
func addJSONFlag(cmd *cobra.Command, target *bool) {
	cmd.Flags().BoolVar(target, "json", false, "saída em JSON, para scripts")
}

// profileRow é a forma serializada de um perfil na lista.
type profileRow struct {
	Name         string `json:"name"`
	Current      bool   `json:"current"`
	Strict       bool   `json:"strict"`
	DataIsolated bool   `json:"data_isolated"`
}

// profileJSON é a forma serializada de um perfil em "ocp show".
type profileJSON struct {
	Name      string         `json:"name"`
	Current   bool           `json:"current"`
	Dir       string         `json:"dir"`
	ShadowDir string         `json:"shadow_home"`
	Strict    bool           `json:"strict"`
	Bin       string         `json:"bin,omitempty"`
	Data      dataJSON       `json:"data"`
	Agent     string         `json:"default_agent"`
	Counts    map[string]int `json:"counts"`
}

// dataJSON descreve o modo de dados de um perfil.
type dataJSON struct {
	Isolated    bool     `json:"isolated"`
	Dir         string   `json:"dir"`
	Credentials []string `json:"credentials"`
}

// entryJSON é a forma serializada de um agente, skill, comando ou plugin.
type entryJSON struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
}
