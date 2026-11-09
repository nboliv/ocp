// Package xdg centralizes the XDG Base Directory variables ocp reads, and the
// environment manipulation it hands over to opencode.
//
// Both concerns live together because in practice they are the same one: every
// place in ocp that touches an environment variable is moving an XDG root — or
// HOME itself — into or out of a profile. Before this package, profile and
// sandbox discovered the default root with the same function body, and sandbox
// and cmdutil each had their own copy of the routine that replaces a key in a
// []string.
package xdg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The XDG Base Directory roots ocp moves when isolating a profile.
const (
	ConfigHome = "XDG_CONFIG_HOME"
	DataHome   = "XDG_DATA_HOME"
	CacheHome  = "XDG_CACHE_HOME"
	StateHome  = "XDG_STATE_HOME"

	// Home is not XDG, but it is the variable that moves all the others at
	// once — it is what the shadow HOME rests on.
	Home = "HOME"
)

// Base returns the root pointed at by key in the process environment, or
// <home>/<fallback...> when the variable is not set.
//
// It also serves variables that are not XDG (OCP_PROFILES_DIR), because the
// shape is the same: a variable that overrides a home-relative path.
func Base(key string, fallback ...string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return ExpandHome(v)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine the home directory: %w", err)
	}
	return filepath.Join(append([]string{home}, fallback...)...), nil
}

// ExpandHome replaces a leading "~" with the user's home directory. Paths
// without a tilde come back merely cleaned.
func ExpandHome(p string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		return filepath.Clean(p), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not expand %q: %w", p, err)
	}
	if p == "~" {
		return home, nil
	}
	return filepath.Join(home, p[2:]), nil
}

// Set returns a copy of env with key=value set, replacing any previous
// occurrence of the same key.
func Set(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, prefix+value)
}

// Unset returns a copy of env without any occurrence of the given keys. It is
// what removes an inherited variable from the child environment, which Set
// cannot do: setting a key to the empty string still leaves it defined.
func Unset(env []string, keys ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		drop := false
		for _, key := range keys {
			if strings.HasPrefix(kv, key+"=") {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

// Lookup returns the value of key in env, or "" when the key is not there.
// Unlike os.Getenv, it inspects the environment that will be handed to the
// child process, not the current one.
func Lookup(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if after, ok := strings.CutPrefix(kv, prefix); ok {
			return after
		}
	}
	return ""
}
