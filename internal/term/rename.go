// Package term talks to the terminal ocp is running in.
package term

// Window identification.
//
// Knowing which profile you are in is the problem OPENCODE_PROFILE solves for
// plugins and shell prompts — but not for the eyes of someone with four tabs
// open. Renaming the window solves it for the eyes.
//
// Where to rename matters: opencode writes its own terminal title while it runs
// (that is what OPENCODE_DISABLE_TERMINAL_TITLE turns off), so a title written
// by ocp before the exec would be replaced right afterwards. The tmux window
// name, on the other hand, is a different channel: set by command, it disables
// automatic-rename for that window and survives whatever opencode writes. Hence
// tmux is the primary path, and the ANSI title only a best effort for people
// who do not use tmux.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

// EnvNoRename turns window renaming off.
const EnvNoRename = "OCP_NO_RENAME"

// RenameWindow labels the window with the profile name.
//
// It is all best effort: any failure is silent, because renaming the window
// must never keep the profile from opening.
func RenameWindow(w io.Writer, name string, enabled bool) {
	if !enabled || os.Getenv(EnvNoRename) != "" {
		return
	}
	if os.Getenv("TMUX") != "" {
		// The error is ignored on purpose: without tmux on PATH there is
		// nothing to be done.
		_ = exec.Command("tmux", "rename-window", name).Run()
		return
	}
	if !IsTerminal(w) {
		// Outside a terminal the escape sequence would become garbage in the
		// output of whoever consumes ocp's stdout.
		return
	}
	// OSC 2: set the window title.
	fmt.Fprintf(w, "\033]2;%s\007", name)
}

// IsTerminal reports whether w is a real terminal.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && isCharDevice(f)
}

// IsTerminalReader reports whether r is a real terminal. It is the input
// counterpart of IsTerminal: an interactive prompt needs both ends to be one.
func IsTerminalReader(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && isCharDevice(f)
}

func isCharDevice(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
