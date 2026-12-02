------------------------------ MODULE Isolation --------------------------------
\* An abstract model of ocp's profile-isolation contract.
\*
\* What it models: the environment ocp hands to opencode for one launch - the
\* effective HOME and the XDG roots, plus the variables that add or remove
\* configuration visibility. What it does not model: what opencode does with
\* that environment, the filesystem layout behind the shadow HOME, or the
\* operating system. A clean TLC run says the *contract* holds for every
\* combination of the inputs below; it is not a proof of the Go program.
\*
\* The pipeline mirrors launch.Environ: base environment, strict mode, data
\* isolation, the isolated/shared branch, then the V2 private service state.
\* The invariants at the bottom state the contract independently of the
\* pipeline, so a pipeline bug shows up as a violated invariant.
\*
\* Cross-checked against the real binary by internal/cli/isolation_model_test.go
\* and model/isolation/cases.json.
\* "none" is the model this repository ships. "config" keeps an inherited
\* OPENCODE_CONFIG_DIR in isolated mode; "state" leaves the V2 service state
\* outside the profile. Both are the leaks the invariants below must catch.
CONSTANT Leak

Paths == {"open", "exec", "activate", "launcher"}
Modes == {"isolated", "shared"}
Engines == {"v1", "v2"}
Bools == {FALSE, TRUE}

\* What the parent shell left in OPENCODE_CONFIG_DIR: nothing, or a global
\* configuration directory. The value is abstract because the contract only
\* cares that it does not survive an isolated launch.
Inherited == {"unset", "global"}

\* What the parent shell left in the strict-mode variables: nothing, or both.
\* ocp clears them before deciding, so an inherited value never reaches a
\* profile that did not ask for strict mode.
InheritedStrict == {"none", "both"}

ASSUME Leak \in {"none", "config", "state"}

\* exec has no --shared flag and passes launch.Options{}: it is always
\* isolated, even when OCP_SHARED_HOME is set. open and activate read
\* OCP_SHARED_HOME / --shared, and the installed launcher runs activate.
EffectiveMode(p, m) == IF p = "exec" THEN "isolated" ELSE m

\* strict is the effective request: the .ocp-strict marker or --strict /
\* OCP_STRICT. V2 documents only project-config suppression; V1 also drops
\* external skill roots.
StrictVars(e, s) ==
    IF ~s THEN {}
    ELSE IF e = "v2" THEN {"project"}
    ELSE {"project", "external"}

\* The environment before any ocp-specific step: the parent's values, with the
\* configuration directory set (or not) as the shell left it.
NilEnv ==
    [ home       |-> "unset",
      configHome |-> "unset",
      configDir  |-> "absent",
      dataHome   |-> "unset",
      stateHome  |-> "unset",
      strictVars |-> {} ]

VARIABLES pc, path, mode, engine, dataIso, strict, inherited, inheritedStrict, env, out

vars == <<pc, path, mode, engine, dataIso, strict, inherited, inheritedStrict, env, out>>

em == EffectiveMode(path, mode)

Init ==
    /\ pc = "base"
    /\ path \in Paths
    /\ mode \in Modes
    /\ engine \in Engines
    /\ dataIso \in Bools
    /\ strict \in Bools
    /\ inherited \in Inherited
    /\ inheritedStrict \in InheritedStrict
    /\ env = NilEnv
    /\ out = NilEnv

\* Step 1: the parent's environment arrives, OPENCODE_CONFIG_DIR and the
\* strict-mode variables included.
Base ==
    /\ pc = "base"
    /\ env' = [env EXCEPT
                !.configDir = IF inherited = "global" THEN "external" ELSE "absent",
                !.strictVars = IF inheritedStrict = "both"
                               THEN {"project", "external"} ELSE {}]
    /\ pc' = "strict"
    /\ UNCHANGED <<path, mode, engine, dataIso, strict, inherited, inheritedStrict, out>>

\* Step 2: strict mode replaces whatever the parent left in those variables.
StrictStep ==
    /\ pc = "strict"
    /\ env' = [env EXCEPT !.strictVars = StrictVars(engine, strict)]
    /\ pc' = "isolation"
    /\ UNCHANGED <<path, mode, engine, dataIso, strict, inherited, inheritedStrict, out>>

\* Step 3: the isolated/shared branch. Isolated builds the shadow HOME and
\* drops OPENCODE_CONFIG_DIR, because inside the sandbox the profile already is
\* ~/.config/opencode; shared adds the profile on top of the real home.
IsolationStep ==
    /\ pc = "isolation"
    /\ env' = [env EXCEPT
                !.home = IF em = "isolated" THEN "shadow" ELSE "real",
                !.configHome = IF em = "isolated" THEN "shadow" ELSE "real",
                !.configDir =
                    IF em = "isolated"
                    THEN (IF Leak = "config" /\ inherited = "global"
                          THEN "external" ELSE "absent")
                    ELSE "profile",
                !.dataHome = IF dataIso THEN "profile" ELSE "real",
                !.stateHome = "real"]
    /\ pc' = "service"
    /\ UNCHANGED <<path, mode, engine, dataIso, strict, inherited, inheritedStrict, out>>

\* Step 4: V2 gets a private service-state root, so it cannot attach to the
\* machine-wide server. V1 keeps the inherited state root.
ServiceStep ==
    /\ pc = "service"
    /\ env' = IF engine = "v2"
              THEN [env EXCEPT
                     !.stateHome = IF Leak = "state" THEN "real" ELSE "profile"]
              ELSE env
    /\ out' = env'
    /\ pc' = "done"
    /\ UNCHANGED <<path, mode, engine, dataIso, strict, inherited, inheritedStrict>>

\* The launch is over; the process hands this environment to opencode. The
\* explicit stutter keeps TLC's deadlock detection meaningful for the pipeline
\* above instead of reporting the terminal state as a deadlock.
Terminal ==
    /\ pc = "done"
    /\ UNCHANGED vars

Next ==
    \/ Base
    \/ StrictStep
    \/ IsolationStep
    \/ ServiceStep
    \/ Terminal

Spec == Init /\ [][Next]_vars

(***************************************************************************)
(* The contract, stated independently of the pipeline above.                *)
(***************************************************************************)

Finished == pc = "done"

\* An isolated launch hands opencode a shadow HOME whose configuration root is
\* the profile, and every root ocp sets stays inside that scope.
IsolatedInScope ==
    Finished /\ em = "isolated" =>
        /\ out.home = "shadow"
        /\ out.configHome = "shadow"
        /\ (engine = "v2" => out.stateHome = "profile")
        /\ (dataIso => out.dataHome = "profile")

\* The regression fixed in 1f2e2d8: an inherited OPENCODE_CONFIG_DIR must not
\* survive an isolated launch, or OpenCode adds the global configuration to the
\* profile.
IsolatedDropsInheritedConfigDir ==
    Finished /\ em = "isolated" => out.configDir = "absent"

\* Shared mode is the documented exception: the real home stays visible, so the
\* global configuration is still discovered. Nothing else moves: data and state
\* are private only when the profile asked for it.
SharedOnlyDocumentedException ==
    Finished /\ em = "shared" =>
        /\ out.home = "real"
        /\ out.configHome = "real"
        /\ out.configDir = "profile"
        /\ (out.dataHome = "profile") = dataIso
        /\ (out.stateHome = "profile") = (engine = "v2")

\* Strict mode adds exactly the variables its engine documents and nothing
\* inherited from the parent shell survives it.
StrictMatchesEngine ==
    Finished => out.strictVars = StrictVars(engine, strict)

====
