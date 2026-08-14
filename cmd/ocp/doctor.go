package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/cmdutil"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

const doctorLong = `Diagnostica a instalação e os perfis.

Verifica o que costuma quebrar sem avisar: o opencode fora do PATH, um perfil
com opencode.json inválido, dados isolados sem credencial, diretórios que
sobraram de perfis apagados na mão e o diretório de trabalho furando o
isolamento.

Termina com código 1 se encontrar algum erro; avisos não reprovam.`

func newDoctorCmd(env *cmdutil.Env) *cobra.Command {
	return &cobra.Command{
		Use:               "doctor",
		Short:             "Diagnostica a instalação e os perfis",
		Long:              doctorLong,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r := &report{w: cmd.OutOrStdout()}

			fmt.Fprintln(r.w, "ambiente:")
			checkBin(r)
			names := checkRoot(r, env.Store)
			checkCurrent(r, env.Store)
			checkCwd(r)
			checkOrphans(r, env.Store)

			if len(names) > 0 {
				fmt.Fprintln(r.w, "\nperfis:")
				for _, name := range names {
					checkProfile(r, env.Store, name)
				}
			}
			return r.summary()
		},
	}
}

// report escreve as linhas do diagnóstico e conta o que deu errado.
type report struct {
	w     io.Writer
	warns int
	fails int
}

func (r *report) ok(format string, a ...any)   { r.line("ok", format, a...) }
func (r *report) warn(format string, a ...any) { r.warns++; r.line("aviso", format, a...) }
func (r *report) fail(format string, a ...any) { r.fails++; r.line("erro", format, a...) }

func (r *report) line(level, format string, a ...any) {
	// A largura fixa alinha as mensagens sob os rótulos de tamanhos diferentes;
	// detail usa o mesmo recuo.
	fmt.Fprintf(r.w, "  %-7s %s\n", "["+level+"]", fmt.Sprintf(format, a...))
}

// detail é uma linha de continuação, alinhada sob a mensagem anterior.
func (r *report) detail(format string, a ...any) {
	fmt.Fprintf(r.w, "          %s\n", fmt.Sprintf(format, a...))
}

// summary fecha o relatório. Só erro reprova: avisos descrevem situações que
// podem ser intencionais.
func (r *report) summary() error {
	fmt.Fprintln(r.w)
	switch {
	case r.fails > 0:
		return fmt.Errorf("diagnóstico: %s e %s",
			count(r.fails, "erro", "erros"), count(r.warns, "aviso", "avisos"))
	case r.warns > 0:
		fmt.Fprintf(r.w, "diagnóstico: nenhum erro, %s\n", count(r.warns, "aviso", "avisos"))
	default:
		fmt.Fprintln(r.w, "diagnóstico: tudo certo")
	}
	return nil
}

func checkBin(r *report) {
	bin, err := cmdutil.LookBin()
	if err != nil {
		r.fail("%v", err)
		r.detail("instale o opencode ou aponte %s para o binário", cmdutil.EnvBin)
		return
	}
	r.ok("opencode em %s", bin)
}

// checkRoot valida a raiz dos perfis e devolve os perfis encontrados.
func checkRoot(r *report, store *profile.Store) []string {
	names, err := store.List()
	if err != nil {
		r.fail("%v", err)
		return nil
	}
	if len(names) == 0 {
		r.warn("nenhum perfil em %s", store.Root)
		r.detail("crie um com: ocp new <perfil>")
		return nil
	}
	r.ok("%s em %s", count(len(names), "perfil", "perfis"), store.Root)
	return names
}

func checkCurrent(r *report, store *profile.Store) {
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

// checkCwd repete no diagnóstico o aviso que o launch dá: é a única brecha que
// o HOME sombra não fecha, e ela depende de onde o ocp é chamado.
func checkCwd(r *report) {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	realHome, err := os.UserHomeDir()
	if err != nil {
		return
	}
	leak := sandbox.CheckCwd(cwd, realHome)
	if leak == nil {
		r.ok("diretório de trabalho não alcança o home real")
		return
	}
	dirs := make([]string, 0, len(leak.Dirs))
	for _, d := range leak.Dirs {
		dirs = append(dirs, "~/"+d)
	}
	r.warn("o diretório atual faz o opencode tratar %s como raiz do projeto", leak.Home)
	r.detail("ele carregaria %s de lá, furando o isolamento", strings.Join(dirs, ", "))
	r.detail("abra o ocp de dentro do projeto (ou defina %s)", cmdutil.EnvNoCwdWarning)
}

func checkOrphans(r *report, store *profile.Store) {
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

	// O modo de dados é o que muda o significado de abrir o perfil, então entra
	// na linha principal.
	if !store.DataIsolated(name) {
		r.ok("%s; dados compartilhados", summary)
		return
	}
	dataHome := store.DataPath(name)
	if len(profile.CredentialsPresent(dataHome)) == 0 {
		r.warn("%s; dados isolados, ainda sem credenciais", summary)
		r.detail("autentique ao abrir: ocp %s", name)
		return
	}
	r.ok("%s; dados isolados em %s", summary, dataHome)

	if link := shadowLink(store.HomePath(name)); link != "" && link != dir {
		r.warn("%s: o HOME sombra aponta para %s", name, link)
		r.detail("será corrigido no próximo launch")
	}
}

// shadowLink devolve o destino de <sombra>/.config/opencode, ou "" se o sombra
// ainda não foi montado.
func shadowLink(shadowHome string) string {
	target, err := os.Readlink(filepath.Join(shadowHome, ".config", "opencode"))
	if err != nil {
		return ""
	}
	return target
}

// countKinds devolve a contagem de cada tipo já formatada ("4 agentes").
func countKinds(profileDir string) ([]string, error) {
	out := make([]string, 0, len(profile.AllKinds))
	for _, k := range profile.AllKinds {
		entries, err := profile.List(profileDir, k)
		if err != nil {
			return nil, err
		}
		singular, plural := k.Label()
		out = append(out, count(len(entries), singular, plural))
	}
	return out, nil
}

// count formata "1 perfil" / "3 perfis".
func count(n int, singular, plural string) string {
	return fmt.Sprintf("%d %s", n, pluralize(n, singular, plural))
}
