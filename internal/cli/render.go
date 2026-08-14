package cli

// Uma saída, dois formatos.
//
// Todo comando de leitura tem --json, e antes cada um montava as duas saídas
// separadamente: o "ocp show" percorria os tipos duas vezes, uma para o texto e
// outra para o JSON, e a mesma informação sobre os dados do perfil era escrita
// em duas funções irmãs. Duas construções do mesmo dado divergem — e o JSON é
// contrato com quem automatiza o ocp.
//
// Aqui o dado é montado uma vez, em uma view, e a view sabe se mostrar de dois
// jeitos. O "ocp doctor" já fazia isso; este arquivo é o padrão dele
// generalizado para os outros comandos.

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/profile"
)

// view é um dado pronto que sabe se apresentar aos olhos e a um script.
type view interface {
	JSON() any
	Text(w io.Writer) error
}

// render escolhe o formato. É o fim de todo comando de leitura.
func render(cmd *cobra.Command, asJSON bool, v view) error {
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), v.JSON())
	}
	return v.Text(cmd.OutOrStdout())
}

// tabRows escreve pares rótulo/valor alinhados.
func tabRows(w io.Writer, rows [][2]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\n", r[0], r[1])
	}
	return tw.Flush()
}

// listView é a saída de "ocp list".
type listView struct {
	root     string
	current  string
	profiles []profileRow
}

func newListView(store *profile.Store) (listView, error) {
	names, err := store.List()
	if err != nil {
		return listView{}, err
	}
	current, _ := store.Current()

	rows := make([]profileRow, 0, len(names))
	for _, n := range names {
		rows = append(rows, profileRow{
			Name:         n,
			Current:      n == current,
			Strict:       store.Strict(n),
			DataIsolated: store.DataIsolated(n),
		})
	}
	return listView{root: store.Root, current: current, profiles: rows}, nil
}

func (v listView) JSON() any {
	return map[string]any{
		"root":     v.root,
		"current":  v.current,
		"profiles": v.profiles,
	}
}

func (v listView) Text(w io.Writer) error {
	if len(v.profiles) == 0 {
		fmt.Fprintf(w, "nenhum perfil em %s\ncrie um com: ocp new <perfil>\n", v.root)
		return nil
	}
	for _, p := range v.profiles {
		marker := " "
		if p.Current {
			marker = "*"
		}
		fmt.Fprintf(w, "%s %s\n", marker, p.Name)
	}
	return nil
}

// dataView descreve o modo de dados de um perfil.
type dataView struct {
	isolated bool
	// dir é o XDG_DATA_HOME em uso: o do perfil quando isolado, o real quando
	// compartilhado. Vazio quando nem o real pôde ser descoberto.
	dir         string
	credentials []string
}

func newDataView(store *profile.Store, name string) dataView {
	if !store.DataIsolated(name) {
		dir, _ := profile.DefaultDataHome()
		return dataView{dir: dir}
	}
	dir := store.DataPath(name)
	return dataView{isolated: true, dir: dir, credentials: profile.CredentialsPresent(dir)}
}

// rows são as linhas do show que descrevem os dados.
func (d dataView) rows() [][2]string {
	if !d.isolated {
		if d.dir == "" {
			return [][2]string{{"dados", "compartilhados com o home real"}}
		}
		return [][2]string{{"dados", "compartilhados com o home real (" + d.dir + ")"}}
	}
	rows := [][2]string{{"dados", "isolados em " + d.dir}}
	if len(d.credentials) > 0 {
		return append(rows, [2]string{"credenciais", strings.Join(d.credentials, ", ")})
	}
	return append(rows, [2]string{"credenciais", "nenhuma — autentique ao abrir o perfil"})
}

// kindCount é quantos itens de um tipo o perfil tem.
type kindCount struct {
	kind profile.Kind
	n    int
}

// showView é a saída de "ocp show".
type showView struct {
	name          string
	current       bool
	dir           string
	shadow        string
	shadowMounted bool
	strict        bool
	// strictSkills são as skills de .agents que o modo estrito desliga junto
	// com as de fora — o único custo do modo que não é evidente.
	strictSkills []string
	bin          string
	data         dataView
	agent        string
	counts       []kindCount
}

func newShowView(store *profile.Store, name string) (showView, error) {
	dir, err := store.Resolve(name)
	if err != nil {
		return showView{}, err
	}
	agent, err := defaultAgent(dir)
	if err != nil {
		return showView{}, err
	}
	current, _ := store.Current()

	v := showView{
		name:    name,
		current: current == name,
		dir:     dir,
		shadow:  store.HomePath(name),
		strict:  store.Strict(name),
		bin:     store.Bin(name),
		data:    newDataView(store, name),
		agent:   agent,
	}
	if info, err := os.Stat(v.shadow); err == nil && info.IsDir() {
		v.shadowMounted = true
	}
	if v.strict {
		// Falhar em contar as skills não pode derrubar o show.
		if skills, err := profile.ListAgentSkills(dir); err == nil {
			v.strictSkills = skills
		}
	}
	for _, k := range profile.AllKinds {
		entries, err := profile.List(dir, k)
		if err != nil {
			return showView{}, err
		}
		v.counts = append(v.counts, kindCount{kind: k, n: len(entries)})
	}
	return v, nil
}

func (v showView) JSON() any {
	counts := make(map[string]int, len(v.counts))
	for _, c := range v.counts {
		counts[string(c.kind)] = c.n
	}
	return profileJSON{
		Name:      v.name,
		Current:   v.current,
		Dir:       v.dir,
		ShadowDir: v.shadow,
		Strict:    v.strict,
		Bin:       v.bin,
		Data: dataJSON{
			Isolated:    v.data.isolated,
			Dir:         v.data.dir,
			Credentials: v.data.credentials,
		},
		Agent:  v.agent,
		Counts: counts,
	}
}

func (v showView) Text(w io.Writer) error {
	title := v.name
	if v.current {
		title += "  (perfil atual)"
	}
	rows := [][2]string{
		{"perfil", title},
		{"diretório", v.dir},
		{"HOME sombra", v.shadowRow()},
	}
	rows = append(rows, v.data.rows()...)
	rows = append(rows, [2]string{"modo estrito", v.strictRow()})
	if v.bin != "" {
		rows = append(rows, [2]string{"binário", v.bin})
	}
	rows = append(rows, [2]string{"agente padrão", v.agent})
	for _, c := range v.counts {
		rows = append(rows, [2]string{textFor(c.kind).plural, fmt.Sprintf("%d", c.n)})
	}
	return tabRows(w, rows)
}

// shadowRow descreve o HOME sombra. Ele não existir é normal: o sandbox é
// montado no primeiro launch e remontado a cada um.
func (v showView) shadowRow() string {
	if v.shadowMounted {
		return v.shadow
	}
	return v.shadow + "  (montado no primeiro uso)"
}

// strictRow descreve o modo estrito, dizendo o que ele custa quando o perfil
// tem skills em .agents — que é justamente o que ele desliga sem distinguir.
func (v showView) strictRow() string {
	if !v.strict {
		return "desligado (o opencode ainda lê .claude, .agents e .opencode do cwd)"
	}
	state := "ligado (ignora .claude, .agents e .opencode do cwd)"
	if n := len(v.strictSkills); n > 0 {
		state += fmt.Sprintf(" — %s em .agents/skills não carregam", count(n, "skill", "skills"))
	}
	return state
}

// entriesView é a saída de "ocp <tipo> <perfil>".
type entriesView struct {
	kind       profile.Kind
	profileDir string
	entries    []profile.Entry
}

func (v entriesView) JSON() any {
	// Slice não-nil: um perfil vazio serializa como [], não null.
	rows := make([]entryJSON, 0, len(v.entries))
	for _, e := range v.entries {
		rows = append(rows, entryJSON{
			Name:        e.Name,
			Description: e.Description,
			Path:        e.Path,
		})
	}
	return rows
}

func (v entriesView) Text(w io.Writer) error {
	t := textFor(v.kind)
	if len(v.entries) == 0 {
		fmt.Fprintf(w, "%s %s em %s\n", t.none(), t.singular, v.profileDir)
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, e := range v.entries {
		fmt.Fprintf(tw, "%s\t%s\n", e.Name, detail(e, v.profileDir))
	}
	return tw.Flush()
}
