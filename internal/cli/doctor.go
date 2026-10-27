package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nboliv/ocp/internal/launch"
	"github.com/nboliv/ocp/internal/profile"
	"github.com/nboliv/ocp/internal/sandbox"
)

const doctorLong = `Diagnose the installation and the profiles.

It checks what usually breaks without warning: opencode off the PATH, a profile
with an invalid opencode.json, isolated data with no credentials, a pinned
binary that is gone, a project binding pointing at a profile that no longer
exists, directories left over from profiles deleted by hand, and the working
directory poking a hole in the isolation.

It exits with code 1 if it finds any error; warnings do not fail.`

func newDoctorCmd(env *Env) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:               "doctor",
		Short:             "Diagnose the installation and the profiles",
		Long:              doctorLong,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r := &report{}
			ctx := newCheckCtx(env)
			for _, d := range diagnostics {
				r.section(d.section)
				d.run(ctx, r)
			}

			if err := render(cmd, asJSON, r); err != nil {
				return err
			}
			return r.err()
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// checkCtx is the environment discovered once and handed to every check.
//
// Each of them used to rediscover what it needed — three os.Getwd calls in a
// single diagnosis, and the profile list read twice. Passing the environment
// ready-made is also what makes each check testable on its own, without
// changing the test process's working directory.
type checkCtx struct {
	Store *profile.Store
	// Cwd and RealHome are empty when the system does not report them. A check
	// that depends on them simply does not run: a diagnosis is no place to
	// fail.
	Cwd      string
	RealHome string
	// Names are the profiles found, filled in by checkRoot.
	Names []string
}

func newCheckCtx(env *Env) *checkCtx {
	return &checkCtx{Store: env.Store, Cwd: env.Cwd(), RealHome: env.RealHome()}
}

// diagnostic is one check, in the section where it appears.
type diagnostic struct {
	section string
	run     func(*checkCtx, *report)
}

// diagnostics is what the doctor checks, in the order it checks them. A new
// check is one line here.
//
// The order matters in one place: checkRoot fills ctx.Names, which
// checkProfiles walks. The rest are independent.
var diagnostics = []diagnostic{
	{"environment", checkBin},
	{"environment", checkOpenCodeVersion},
	{"environment", checkRoot},
	{"environment", checkCurrent},
	{"environment", checkBinding},
	{"environment", checkCwd},
	{"environment", checkOrphans},
	{"profiles", checkProfiles},
}

// check is one line of the diagnosis.
type check struct {
	Section string   `json:"section"`
	Level   string   `json:"level"`
	Message string   `json:"message"`
	Details []string `json:"details,omitempty"`
}

// report gathers the checks and counts what went wrong.
//
// It accumulates instead of writing straight out so that the same diagnosis
// serves both the eyes and --json — a script deciding something from the doctor
// should not have to parse aligned text.
type report struct {
	checks  []check
	current string
	warns   int
	fails   int
}

// section marks the section of the following checks.
func (r *report) section(name string) { r.current = name }

func (r *report) ok(format string, a ...any)   { r.add("ok", format, a...) }
func (r *report) warn(format string, a ...any) { r.warns++; r.add("warn", format, a...) }
func (r *report) fail(format string, a ...any) { r.fails++; r.add("error", format, a...) }

func (r *report) add(level, format string, a ...any) {
	r.checks = append(r.checks, check{
		Section: r.current,
		Level:   level,
		Message: fmt.Sprintf(format, a...),
	})
}

// detail appends a continuation line to the last check.
func (r *report) detail(format string, a ...any) {
	if len(r.checks) == 0 {
		return
	}
	last := &r.checks[len(r.checks)-1]
	last.Details = append(last.Details, fmt.Sprintf(format, a...))
}

// JSON serializes the diagnosis for whoever decides something from it. A script
// should not have to parse aligned text.
func (r *report) JSON() any {
	return map[string]any{
		"checks":   r.checks,
		"warnings": r.warns,
		"errors":   r.fails,
	}
}

// Text writes the human-readable diagnosis.
func (r *report) Text(w io.Writer) error {
	section := ""
	for _, c := range r.checks {
		if c.Section != section {
			if section != "" {
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "%s:\n", c.Section)
			section = c.Section
		}
		// The fixed width lines the messages up under labels of different
		// lengths; the details use the same indent.
		fmt.Fprintf(w, "  %-7s %s\n", "["+c.Level+"]", c.Message)
		for _, d := range c.Details {
			fmt.Fprintf(w, "          %s\n", d)
		}
	}

	fmt.Fprintln(w)
	switch {
	case r.fails > 0:
		// The failure summary goes into the error, not here — see err().
	case r.warns > 0:
		fmt.Fprintf(w, "diagnosis: no errors, %s\n", count(r.warns, "warning", "warnings"))
	default:
		fmt.Fprintln(w, "diagnosis: all good")
	}
	return nil
}

// err closes the report. Only errors fail: warnings describe situations that
// may well be intentional.
func (r *report) err() error {
	if r.fails == 0 {
		return nil
	}
	return fmt.Errorf("diagnosis: %s and %s",
		count(r.fails, "error", "errors"), count(r.warns, "warning", "warnings"))
}

func checkBin(_ *checkCtx, r *report) {
	bin, err := launch.LookBin()
	if err != nil {
		r.fail("%v", err)
		r.detail("install opencode or point %s at the binary", launch.EnvBin)
		return
	}
	r.ok("opencode at %s", bin)
}

func checkOpenCodeVersion(_ *checkCtx, r *report) {
	bin, err := launch.LookBin()
	if err != nil {
		return
	}
	version, err := launch.OpenCodeVersion(bin)
	if err != nil {
		r.warn("could not determine the opencode version")
		return
	}
	if launch.NewerThanVerified(version) {
		if launch.EngineForVersion(version) == profile.EngineV2 {
			r.warn("opencode %s newer than the last verified V1 (%s) — V2 isolation has not had manual acceptance testing", version, "1.18.5")
		} else {
			r.warn("opencode %s newer than the last verified (%s) — isolation behaviour unverified", version, "1.18.5")
		}
		return
	}
	r.ok("opencode %s at %s", version, bin)
}

// checkRoot validates the profiles root and stores the profiles found in the
// context, so the following checks do not read them again.
func checkRoot(c *checkCtx, r *report) {
	names, err := c.Store.List()
	if err != nil {
		r.fail("%v", err)
		return
	}
	if len(names) == 0 {
		r.warn("no profiles in %s", c.Store.Root)
		r.detail("create one with: ocp new <profile>")
		return
	}
	r.ok("%s in %s", count(len(names), "profile", "profiles"), c.Store.Root)
	c.Names = names
}

func checkCurrent(c *checkCtx, r *report) {
	store := c.Store
	name, err := store.Current()
	if err != nil {
		r.warn("could not read the current profile: %v", err)
		return
	}
	switch {
	case name == "":
		// A fresh install: nothing wrong with that.
	case !store.Exists(name):
		r.warn("the recorded current profile (%q) no longer exists", name)
	default:
		r.ok("current profile: %s", name)
	}
}

// checkBinding validates the project binding that would apply here. An .ocp
// pointing at a deleted profile would only show up the next time somebody
// opened the project — usually far from here.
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
		r.fail("%s points at profile %q, which does not exist", binding.Path, binding.Name)
		r.detail("fix it with: ocp bind <profile>  (or ocp bind --rm)")
		return
	}
	r.ok("project binding: %s (%s)", binding.Name, binding.Path)
}

// checkCwd repeats in the diagnosis the warning the launch gives: it is the gap
// the shadow HOME does not close, and it depends on where ocp is called from.
//
// Strict mode closes exactly that gap, so a directory that would open a strict
// profile has nothing to warn about — insisting on the warning would teach
// people to ignore it.
func checkCwd(c *checkCtx, r *report) {
	store := c.Store
	if c.Cwd == "" || c.RealHome == "" {
		return
	}
	leak := sandbox.CheckCwd(c.Cwd, c.RealHome)
	if leak == nil {
		r.ok("the working directory does not reach the real home")
		return
	}

	if name := effectiveProfile(c); name != "" && store.Strict(name) {
		r.ok("the current directory would reach the real home, but %q is strict", name)
		return
	}

	dirs := make([]string, 0, len(leak.Dirs))
	for _, d := range leak.Dirs {
		dirs = append(dirs, "~/"+d)
	}
	r.warn("the current directory makes opencode treat %s as the project root", leak.Home)
	r.detail("it would load %s from there, breaking the isolation", strings.Join(dirs, ", "))
	r.detail("open it in strict mode (ocp open --strict <profile>) or from inside the project")
	r.detail("to silence the warning, set %s", launch.EnvNoCwdWarning)
}

// effectiveProfile returns the profile a bare "ocp" would open here.
//
// It is the launch's own precedence (profile.Select), with one difference: here
// the last used profile counts as an answer, because it is what the menu would
// offer and a diagnosis has nobody to answer it. It returns "" when not even
// that exists.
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
	r.warn("%s belonging to profiles that no longer exist",
		count(len(orphans), "directory", "directories"))
	for _, dir := range orphans {
		r.detail("%s", dir)
	}
	r.detail("delete them by hand if they are no longer useful (they may hold credentials)")
}

// checkProfiles runs the diagnosis of every profile found by checkRoot. With no
// profiles there is nothing to say, and the whole section disappears from the
// output.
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
		r.warn("%s: no %s", name, profile.ConfigFile)
	}

	counts, err := countKinds(dir)
	if err != nil {
		r.fail("%s: %v", name, err)
		return
	}
	engine := profileEngine(r, store, name)
	summary := fmt.Sprintf("%s — %s", name, strings.Join(counts, ", "))
	if store.Strict(name) {
		summary += "; strict"
	}
	summary += "; engine " + engine

	// The data mode is what changes the meaning of opening the profile, so it
	// goes on the main line.
	switch {
	case !store.DataIsolated(name):
		r.ok("%s; shared data", summary)
	case len(profile.CredentialsPresent(store.DataPath(name))) == 0:
		r.warn("%s; isolated data, still without credentials", summary)
		r.detail("authenticate when opening it: ocp open %s", name)
	default:
		r.ok("%s; data isolated in %s", summary, store.DataPath(name))
	}

	checkProfileBin(r, store, name)
	checkStrictCost(r, store, name, engine)
	if engine == profile.EngineV2 {
		if os.Getenv(launch.EnvSharedHome) != "" {
			r.warn("%s: V2 does not document OPENCODE_CONFIG_DIR; shared config discovery is unverified", name)
		}
		if !store.DataIsolated(name) {
			r.warn("%s: V2 sessions and database remain shared", name)
			r.detail("use --isolate-data to separate them")
		}
		if store.Strict(name) || os.Getenv(launch.EnvStrict) != "" {
			r.warn("%s: V2 does not document OPENCODE_DISABLE_EXTERNAL_SKILLS", name)
			r.detail("strict mode only sets the documented project-config suppression variable")
			if os.Getenv(launch.EnvSharedHome) != "" {
				r.detail("global skill roots remain visible with shared HOME")
			}
		}
	}

	if link := sandbox.LinkTarget(store.HomePath(name)); link != "" && link != dir {
		r.warn("%s: the shadow HOME points at %s", name, link)
		r.detail("it will be fixed on the next launch")
	}
}

// profileEngine resolves the engine the profile will actually run with —
// the pinned one when there is a marker, otherwise the binary's — and warns
// when a pin contradicts the binary. It returns the effective engine so the
// caller can report and act on it without resolving it twice.
func profileEngine(r *report, store *profile.Store, name string) string {
	marker := filepath.Join(store.Path(name), profile.EngineMarker)
	if data, err := os.ReadFile(marker); err == nil {
		value := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
		if !profile.ValidEngine(value) {
			r.warn("%s: invalid %s value %q; defaulting to v1", name, profile.EngineMarker, value)
			r.detail("set it with: ocp new/clone/import --engine v1|v2")
		}
	}

	pinned := store.Engine(name)
	bin, err := launch.LookBinFor(store, name)
	if err != nil {
		return pinned
	}
	version, err := launch.OpenCodeVersion(bin)
	if err != nil {
		r.warn("%s: could not verify the engine for binary %s", name, bin)
		return pinned
	}
	actual := launch.EngineForVersion(version)
	if actual == "" {
		r.warn("%s: could not identify the engine from opencode %s", name, version)
		return pinned
	}
	if store.EnginePinned(name) && pinned != actual {
		r.warn("%s: profile engine %s does not match binary %s (%s)", name, pinned, actual, bin)
		r.detail("pin the matching binary with %s, or drop %s to follow the binary",
			profile.BinMarker, profile.EngineMarker)
	}
	if store.EnginePinned(name) {
		return pinned
	}
	return actual
}

// checkProfileBin validates the binary pinned by the profile. It goes away when
// somebody deletes a test build, and then the profile stops opening with no
// obvious explanation.
func checkProfileBin(r *report, store *profile.Store, name string) {
	bin := store.Bin(name)
	if bin == "" {
		return
	}
	if _, err := exec.LookPath(bin); err != nil {
		r.fail("%s: the pinned binary (%s) no longer exists", name, bin)
		r.detail("fix or delete %s/%s", store.Path(name), profile.BinMarker)
		return
	}
	r.ok("%s: binary of its own at %s", name, bin)
}

// checkStrictCost warns when V1 strict mode turns off skills the profile itself
// installed — the mode's only cost that is not obvious.
func checkStrictCost(r *report, store *profile.Store, name, engine string) {
	if !store.Strict(name) || engine == profile.EngineV2 {
		return
	}
	skills, err := profile.ListAgentSkills(store.Path(name))
	if err != nil || len(skills) == 0 {
		return
	}
	r.warn("%s: strict mode ignores %s from .agents/skills", name,
		count(len(skills), "skill", "skills"))
	r.detail("%s", strings.Join(skills, ", "))
	r.detail("move them into the profile's skills/, or turn strict mode off")
}

// countKinds returns each kind's count already formatted ("4 agents").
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
