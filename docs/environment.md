[← README](../README.md)

# Environment variables

| Variable | Default | What it is for |
| --- | --- | --- |
| `OCP_PROFILES_DIR` | `~/.config/opencode-profiles` | Where the profiles live (accepts `~`) |
| `OCP_PROFILE` | — | Profile to open when the command carries no name and there is no [binding](project-binding.md#project-binding) |
| `OCP_OPENCODE_BIN` | `opencode` | Binary to run (loses to the profile's `.ocp-bin`) |
| `OCP_SHARED_HOME` | — | When set, turns isolation off (same as `--shared`) |
| `OCP_STRICT` | — | When set, turns [strict mode](isolation.md#strict-mode-closing-the-gap) on for every profile |
| `OCP_NO_CWD_WARNING` | — | When set, silences the [working directory](isolation.md#the-gap-the-working-directory) warning |
| `OCP_NO_RENAME` | — | When set, does not rename the window (same as `--no-rename`) |
| `HOME`, `XDG_CONFIG_HOME` | — | Redefined **by** `ocp` in isolated mode |
| `XDG_DATA_HOME` | — | Redefined **by** `ocp` only in profiles with [isolated data](isolation.md#isolated-data-one-account-per-profile) |
| `XDG_STATE_HOME` | — | Redefined **by** `ocp` for V2 profiles to isolate the background service |
| `OPENCODE_CONFIG_DIR` | — | Removed **by** `ocp` in isolated mode, including the installed launcher; set **by** `ocp` only in `--shared` mode |
| `OPENCODE_CLI_CONFIG_CONTENT` | — | Set **by** `ocp` for V2 window-title control unless already set |
| `OPENCODE_PROFILE` | — | Set **by** `ocp` to the name of the running profile |
| `OPENCODE_DISABLE_EXTERNAL_SKILLS`, `OPENCODE_DISABLE_PROJECT_CONFIG` | — | Set **by** `ocp` in V1 [strict mode](isolation.md#strict-mode-closing-the-gap) |

OpenCode does not read `OPENCODE_PROFILE`: it exists so that plugins,
statuslines and the shell prompt know which profile they are in. It is set in
both modes.

Do not confuse the two: `OCP_PROFILE` is **read** by `ocp` to pick the profile;
`OPENCODE_PROFILE` is **written** by it with the profile already picked.
