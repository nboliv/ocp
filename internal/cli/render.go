package cli

// One output, two formats.
//
// Every read-only command has --json, and each one used to build the two
// outputs separately: "ocp show" walked the kinds twice, once for the text and
// once for the JSON, and the same information about a profile's data was
// written in two sibling functions. Two constructions of the same data drift
// apart — and the JSON is a contract with whoever automates ocp.
//
// Here the data is built once, into a view, and the view knows how to show
// itself two ways. "ocp doctor" already did this; this file is its pattern
// generalized to the other commands.

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

// view is finished data that knows how to present itself to the eyes and to a
// script.
type view interface {
	JSON() any
	Text(w io.Writer) error
}

// render picks the format. It is the end of every read-only command.
func render(cmd *cobra.Command, asJSON bool, v view) error {
	if asJSON {
		return writeJSON(cmd.OutOrStdout(), v.JSON())
	}
	return v.Text(cmd.OutOrStdout())
}

// tabRows writes aligned label/value pairs.
func tabRows(w io.Writer, rows [][2]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\n", r[0], r[1])
	}
	return tw.Flush()
}

// listView is the output of "ocp list".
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
			Engine:       launch.Engine(store, n),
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
		fmt.Fprintf(w, "no profiles in %s\ncreate one with: ocp new <profile>\n", v.root)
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

// dataView describes a profile's data mode.
type dataView struct {
	isolated bool
	// dir is the XDG_DATA_HOME in use: the profile's when isolated, the real
	// one when shared. Empty when not even the real one could be discovered.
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

// rows are the show lines that describe the data.
func (d dataView) rows() [][2]string {
	if !d.isolated {
		if d.dir == "" {
			return [][2]string{{"data", "shared with the real home"}}
		}
		return [][2]string{{"data", "shared with the real home (" + d.dir + ")"}}
	}
	rows := [][2]string{{"data", "isolated in " + d.dir}}
	if len(d.credentials) > 0 {
		return append(rows, [2]string{"credentials", strings.Join(d.credentials, ", ")})
	}
	return append(rows, [2]string{"credentials", "none — authenticate when opening the profile"})
}

// kindCount is how many items of a kind the profile has.
type kindCount struct {
	kind profile.Kind
	n    int
}

// showView is the output of "ocp show".
type showView struct {
	name          string
	current       bool
	dir           string
	shadow        string
	shadowMounted bool
	strict        bool
	engine        string
	// strictSkills are the .agents skills that V1 strict mode turns off along with
	// external ones — the mode's only cost that is not obvious.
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
		engine:  launch.Engine(store, name),
		bin:     store.Bin(name),
		data:    newDataView(store, name),
		agent:   agent,
	}
	if sandbox.LinkTarget(v.shadow) != "" {
		v.shadowMounted = true
	}
	if v.strict && v.engine == profile.EngineV1 {
		// Failing to count the skills must not bring the show down.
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
		Engine:    v.engine,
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
		title += "  (current profile)"
	}
	rows := [][2]string{
		{"profile", title},
		{"directory", v.dir},
		{"shadow HOME", v.shadowRow()},
	}
	rows = append(rows, v.data.rows()...)
	rows = append(rows, [2]string{"strict mode", v.strictRow()})
	rows = append(rows, [2]string{"engine", v.engine})
	if v.engine == profile.EngineV2 {
		rows = append(rows, [2]string{"V2 service", "private state; sessions and database follow the data setting"})
	}
	if v.bin != "" {
		rows = append(rows, [2]string{"binary", v.bin})
	}
	rows = append(rows, [2]string{"default agent", v.agent})
	for _, c := range v.counts {
		rows = append(rows, [2]string{textFor(c.kind).plural, fmt.Sprintf("%d", c.n)})
	}
	return tabRows(w, rows)
}

// shadowRow describes the shadow HOME. Its absence is normal: the sandbox is
// built on the first launch and rebuilt on every one.
func (v showView) shadowRow() string {
	if v.shadowMounted {
		return v.shadow
	}
	return v.shadow + "  (built on first use)"
}

// strictRow describes strict mode, saying what it costs when the profile has
// skills in .agents — which is exactly what it turns off indiscriminately.
func (v showView) strictRow() string {
	if !v.strict {
		return "off (opencode still reads .claude, .agents and .opencode from the cwd)"
	}
	if v.engine == profile.EngineV2 {
		return "on (ignores project config; external-skill suppression is unverified in V2)"
	}
	state := "on (ignores .claude, .agents and .opencode from the cwd)"
	if n := len(v.strictSkills); n > 0 {
		state += fmt.Sprintf(" — %s in .agents/skills will not load", count(n, "skill", "skills"))
	}
	return state
}

// entriesView is the output of "ocp <kind> <profile>".
type entriesView struct {
	kind       profile.Kind
	profileDir string
	entries    []profile.Entry
}

func (v entriesView) JSON() any {
	// A non-nil slice: an empty profile serializes as [], not null.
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
		fmt.Fprintf(w, "no %s in %s\n", t.plural, v.profileDir)
		return nil
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, e := range v.entries {
		fmt.Fprintf(tw, "%s\t%s\n", e.Name, detail(e, v.profileDir))
	}
	return tw.Flush()
}
