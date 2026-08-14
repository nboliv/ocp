package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

const doctorLong = `Diagnostica a instalação e os perfis.

Verifica o que costuma quebrar sem avisar: o opencode fora do PATH, um perfil
com opencode.json inválido, dados isolados sem credencial, um binário fixado
que sumiu, um vínculo de projeto apontando para um perfil que não existe mais,
diretórios que sobraram de perfis apagados na mão e o diretório de trabalho
furando o isolamento.

Termina com código 1 se encontrar algum erro; avisos não reprovam.`

func newDoctorCmd(env *cmdutil.Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:               "doctor",
		Short:             "Diagnostica a instalação e os perfis",
		Long:              doctorLong,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r := &report{}
			ctx := newCheckCtx(env.Store)
			for _, d := range diagnostics {
				r.section(d.section)
				d.run(ctx, r)
			}

			if asJSON {
				if err := writeJSON(cmd.OutOrStdout(), map[string]any{
					"checks":   r.checks,
					"warnings": r.warns,
					"errors":   r.fails,
				}); err != nil {
					return err
				}
				return r.err()
			}
			r.render(cmd.OutOrStdout())
			return r.err()
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// checkCtx é o ambiente descoberto uma vez só e passado a todas as checagens.
//
// Antes cada uma redescobria o que precisava — três chamadas a os.Getwd em um
// diagnóstico só, e a lista de perfis lida duas vezes. Passar o ambiente pronto
// também é o que torna cada checagem testável sozinha, sem trocar o diretório
// de trabalho do processo de teste.
type checkCtx struct {
	Store *profile.Store
	// Cwd e RealHome ficam vazios quando o sistema não os informa. Checagem que
	// depende deles simplesmente não roda: diagnóstico não é lugar de falhar.
	Cwd      string
	RealHome string
	// Names são os perfis encontrados, preenchidos por checkRoot.
	Names []string
}

func newCheckCtx(store *profile.Store) *checkCtx {
	c := &checkCtx{Store: store}
	if cwd, err := os.Getwd(); err == nil {
		c.Cwd = cwd
	}
	if home, err := os.UserHomeDir(); err == nil {
		c.RealHome = home
	}
	return c
}

// diagnostic é uma checagem, na seção em que ela aparece.
type diagnostic struct {
	section string
	run     func(*checkCtx, *report)
}

// diagnostics é o que o doctor verifica, na ordem em que verifica. Uma
// checagem nova é uma linha aqui.
//
// A ordem importa em um ponto: checkRoot preenche ctx.Names, que checkProfiles
// percorre. O resto é independente.
var diagnostics = []diagnostic{
	{"ambiente", checkBin},
	{"ambiente", checkRoot},
	{"ambiente", checkCurrent},
	{"ambiente", checkBinding},
	{"ambiente", checkCwd},
	{"ambiente", checkOrphans},
	{"perfis", checkProfiles},
}

// check é uma linha do diagnóstico.
type check struct {
	Section string   `json:"section"`
	Level   string   `json:"level"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}

// report junta as checagens e conta o que deu errado.
//
// Ele acumula em vez de escrever direto para que o mesmo diagnóstico sirva aos
// olhos e ao --json — um script que decide algo a partir do doctor não deveria
// ter que parsear texto alinhado.
type report struct {
	checks  []check
	current string
	warns   int
	fails   int
}

// section marca a seção das próximas checagens.
func (r *report) section(name string) { r.current = name }

func (r *report) ok(format string, a ...any)   { r.add("ok", format, a...) }
func (r *report) warn(format string, a ...any) { r.warns++; r.add("aviso", format, a...) }
func (r *report) fail(format string, a ...any) { r.fails++; r.add("erro", format, a...) }

func (r *report) add(level, format string, a ...any) {
	r.checks = append(r.checks, check{
		Section: r.current,
		Level:   level,
		Message: fmt.Sprintf(format, a...),
	})
}

// detail acrescenta uma linha de continuação à última checagem.
func (r *report) detail(format string, a ...any) {
	if len(r.checks) == 0 {
		return
	}
	last := &r.checks[len(r.checks)-1]
	last.Details = append(last.Details, fmt.Sprintf(format, a...))
}

// render escreve o diagnóstico legível.
func (r *report) render(w io.Writer) {
	section := ""
	for _, c := range r.checks {
		if c.Section != section {
			if section != "" {
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "%s:\n", c.Section)
			section = c.Section
		}
		// A largura fixa alinha as mensagens sob os rótulos de tamanhos
		// diferentes; os detalhes usam o mesmo recuo.
		fmt.Fprintf(w, "  %-7s %s\n", "["+c.Level+"]", c.Message)
		for _, d := range c.Details {
			fmt.Fprintf(w, "          %s\n", d)
		}
	}

	fmt.Fprintln(w)
	switch {
	case r.fails > 0:
		// O resumo de falha vai no erro, não aqui — ver err().
	case r.warns > 0:
		fmt.Fprintf(w, "diagnóstico: nenhum erro, %s\n", count(r.warns, "aviso", "avisos"))
	default:
		fmt.Fprintln(w, "diagnóstico: tudo certo")
	}
}

// err fecha o relatório. Só erro reprova: avisos descrevem situações que podem
// ser intencionais.
func (r *report) err() error {
	if r.fails == 0 {
		return nil
	}
	return fmt.Errorf("diagnóstico: %s e %s",
		count(r.fails, "erro", "erros"), count(r.warns, "aviso", "avisos"))
}

func checkBin(_ *checkCtx, r *report) {
	bin, err := cmdutil.LookBin()
	if err != nil {
		r.fail("%v", err)
		r.detail("instale o opencode ou aponte %s para o binário", cmdutil.EnvBin)
		return
	}
	r.ok("opencode em %s", bin)
}

// checkRoot valida a raiz dos perfis e guarda os perfis encontrados no
// contexto, para as checagens seguintes não os lerem de novo.
func checkRoot(c *checkCtx, r *report) {
	names, err := c.Store.List()
	if err != nil {
		r.fail("%v", err)
		return
	}
	if len(names) == 0 {
		r.warn("nenhum perfil em %s", c.Store.Root)
		r.detail("crie um com: ocp new <perfil>")
		return
	}
	r.ok("%s em %s", count(len(names), "perfil", "perfis"), c.Store.Root)
	c.Names = names
}

func checkCurrent(c *checkCtx, r *report) {
	store := c.Store
	name, err := store.Current()
	if err != nil {
		r.warn("não foi possível ler o perfil atual: %v", err)
		return
	}
	switch {
	case name == "":
		// Instalação nova: nada de errado nisso.
	case !store.Exists(name):
		r.warn("o perfil atual registrado (%q) não existe mais", name)
	default:
		r.ok("perfil atual: %s", name)
	}
}

// checkBinding valida o vínculo de projeto que valeria aqui. Um .ocp apontando
// para um perfil apagado só se manifestaria na próxima vez que alguém abrisse
// o projeto — normalmente longe daqui.
func checkBinding(c *checkCtx, r *report) {
	store := c.Store
	if c.Cwd == "" {
		return
	}
	binding, err := profile.FindBinding(c.Cwd)
	if err != nil {
		r.fail("%v", err)
		return
	}
	if binding == nil {
		return
	}
	if !store.Exists(binding.Name) {
		r.fail("%s aponta para o perfil %q, que não existe", binding.Path, binding.Name)
		r.detail("corrija com: ocp bind <perfil>  (ou ocp bind --rm)")
		return
	}
	r.ok("vínculo do projeto: %s (%s)", binding.Name, binding.Path)
}

// checkCwd repete no diagnóstico o aviso que o launch dá: é a brecha que o HOME
// sombra não fecha, e ela depende de onde o ocp é chamado.
//
// O modo estrito fecha exatamente essa brecha, então um diretório que abriria
// um perfil estrito não tem o que avisar — insistir no aviso ensinaria a
// ignorá-lo.
func checkCwd(c *checkCtx, r *report) {
	store := c.Store
	if c.Cwd == "" || c.RealHome == "" {
		return
	}
	leak := sandbox.CheckCwd(c.Cwd, c.RealHome)
	if leak == nil {
		r.ok("diretório de trabalho não alcança o home real")
		return
	}

	if name := effectiveProfile(c); name != "" && store.Strict(name) {
		r.ok("o diretório atual alcançaria o home real, mas %q é estrito", name)
		return
	}

	dirs := make([]string, 0, len(leak.Dirs))
	for _, d := range leak.Dirs {
		dirs = append(dirs, "~/"+d)
	}
	r.warn("o diretório atual faz o opencode tratar %s como raiz do projeto", leak.Home)
	r.detail("ele carregaria %s de lá, furando o isolamento", strings.Join(dirs, ", "))
	r.detail("abra em modo estrito (ocp --strict <perfil>) ou de dentro do projeto")
	r.detail("para silenciar o aviso, defina %s", cmdutil.EnvNoCwdWarning)
}

// effectiveProfile devolve o perfil que um "ocp" sem argumentos abriria aqui.
//
// É a mesma precedência do launch (profile.Select), com uma diferença: aqui o
// último perfil usado conta como resposta, porque é o que o menu ofereceria e
// o diagnóstico não tem quem responder. Devolve "" quando nem isso existe.
func effectiveProfile(c *checkCtx) string {
	sel, err := c.Store.Select(c.Cwd)
	if err != nil {
		return ""
	}
	return sel.Name
}

func checkOrphans(c *checkCtx, r *report) {
	store := c.Store
	orphans, err := store.Orphans()
	if err != nil {
		r.warn("%v", err)
		return
	}
	if len(orphans) == 0 {
		return
	}
	r.warn("%s de perfis que não existem mais", count(len(orphans), "diretório", "diretórios"))
	for _, dir := range orphans {
		r.detail("%s", dir)
	}
	r.detail("apague à mão se não forem mais úteis (podem conter credenciais)")
}

// checkProfiles roda o diagnóstico de cada perfil encontrado por checkRoot.
// Sem perfis não há o que dizer, e a seção inteira desaparece da saída.
func checkProfiles(c *checkCtx, r *report) {
	for _, name := range c.Names {
		checkProfile(r, c.Store, name)
	}
}

func checkProfile(r *report, store *profile.Store, name string) {
	dir := store.Path(name)

	cfg, err := profile.LoadConfig(dir)
	switch {
	case err != nil:
		r.fail("%s: %v", name, err)
		return
	case cfg == nil:
		r.warn("%s: sem %s", name, profile.ConfigFile)
	}

	counts, err := countKinds(dir)
	if err != nil {
		r.fail("%s: %v", name, err)
		return
	}
	summary := fmt.Sprintf("%s — %s", name, strings.Join(counts, ", "))
	if store.Strict(name) {
		summary += "; estrito"
	}

	// O modo de dados é o que muda o significado de abrir o perfil, então entra
	// na linha principal.
	switch {
	case !store.DataIsolated(name):
		r.ok("%s; dados compartilhados", summary)
	case len(profile.CredentialsPresent(store.DataPath(name))) == 0:
		r.warn("%s; dados isolados, ainda sem credenciais", summary)
		r.detail("autentique ao abrir: ocp %s", name)
	default:
		r.ok("%s; dados isolados em %s", summary, store.DataPath(name))
	}

	checkProfileBin(r, store, name)
	checkStrictCost(r, store, name)

	if link := sandbox.LinkTarget(store.HomePath(name)); link != "" && link != dir {
		r.warn("%s: o HOME sombra aponta para %s", name, link)
		r.detail("será corrigido no próximo launch")
	}
}

// checkProfileBin valida o binário fixado pelo perfil. Ele some quando alguém
// apaga um build de teste, e aí o perfil deixa de abrir sem explicação óbvia.
func checkProfileBin(r *report, store *profile.Store, name string) {
	bin := store.Bin(name)
	if bin == "" {
		return
	}
	if _, err := exec.LookPath(bin); err != nil {
		r.fail("%s: o binário fixado (%s) não existe mais", name, bin)
		r.detail("corrija ou apague %s/%s", store.Path(name), profile.BinMarker)
		return
	}
	r.ok("%s: binário próprio em %s", name, bin)
}

// checkStrictCost avisa quando o modo estrito está desligando skills que o
// próprio perfil instalou — o único custo do modo que não é evidente.
func checkStrictCost(r *report, store *profile.Store, name string) {
	if !store.Strict(name) {
		return
	}
	skills, err := profile.ListAgentSkills(store.Path(name))
	if err != nil || len(skills) == 0 {
		return
	}
	r.warn("%s: modo estrito ignora %s de .agents/skills", name,
		count(len(skills), "skill", "skills"))
	r.detail("%s", strings.Join(skills, ", "))
	r.detail("mova-as para skills/ do perfil, ou desligue o modo estrito")
}

// countKinds devolve a contagem de cada tipo já formatada ("4 agentes").
func countKinds(profileDir string) ([]string, error) {
	out := make([]string, 0, len(profile.AllKinds))
	for _, k := range profile.AllKinds {
		entries, err := profile.List(profileDir, k)
		if err != nil {
			return nil, err
		}
		out = append(out, textFor(k).n(len(entries)))
	}
	return out, nil
}
