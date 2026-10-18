package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const workflowHeader = "name: Probe\non: [push]\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    steps:\n"

func TestCheckStyle(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"block action", workflowHeader + "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n", ""},
		{"flow action", workflowHeader + "      - {uses: actions/checkout@v4}\n", "probe.yaml:7: uses: actions/checkout@v4"},
		{"quoted flow key", workflowHeader + "      - {\"uses\": actions/checkout@main}\n", "probe.yaml:7: uses: actions/checkout@main"},
		{"multiline flow action", workflowHeader + "      - {\n          uses: actions/checkout@v4\n        }\n", "probe.yaml:8: uses: actions/checkout@v4"},
		{"flow steps", "jobs:\n  probe:\n    steps: [{uses: actions/checkout@v4}]\n", "probe.yaml:3: uses: actions/checkout@v4"},
		{"flow reusable workflow", "jobs: {probe: {uses: owner/repo/.github/workflows/ci.yml@main}}\n", "uses: owner/repo/.github/workflows/ci.yml@main"},
		{"other flow mappings", "jobs:\n  probe:\n    strategy: {matrix: {os: [ubuntu-latest, macos-latest]}}\n", ""},
		{"shell text is not an action", workflowHeader + "      - run: |\n          echo '- {uses: actions/checkout@v4}'\n", ""},
		{"invalid YAML", "jobs: [", "probe.yaml:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkStyle("probe.yaml", []byte(tt.yaml))
			if tt.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want error containing %q", err, tt.want)
			}
		})
	}
}

func TestCheckWorkflows(t *testing.T) {
	for _, ext := range []string{".yml", ".yaml"} {
		t.Run(ext, func(t *testing.T) {
			root := t.TempDir()
			path := writeWorkflow(t, root, "new"+ext, workflowHeader+"      - {uses: actions/checkout@v4}\n")
			err := checkWorkflows(filepath.Dir(path))
			if err == nil || !strings.Contains(err.Error(), path+":7:") {
				t.Fatalf("got %v, want offending file and line", err)
			}
		})
	}
	t.Run("ignore non-workflow files", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("{uses: ignored}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := checkWorkflows(dir); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPinactIntegration(t *testing.T) {
	// Normal Go tests stay offline. The pins job supplies its pinned binary so
	// these fixtures exercise the same command and flags as the actual guard.
	pinact := os.Getenv("PINACT")
	if pinact == "" {
		t.Skip("set PINACT to the pinned binary to run the online guard regressions")
	}
	pinact, err := filepath.Abs(pinact)
	if err != nil {
		t.Fatal(err)
	}
	const pinned = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"
	tests := []struct {
		name string
		step string
		want string
	}{
		{"matching comment", "- uses: " + pinned + " # v7.0.1", ""},
		{"mismatched comment", "- uses: " + pinned + " # v7.0.0", "action_version must be equal to commit_hash_of_version_annotation"},
		{"tag reference", "- uses: actions/checkout@v4", "actions/checkout@v4"},
		{"flow reference", "- {uses: actions/checkout@v4}", "flow-style action declarations bypass pinact"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			input := workflowHeader + "      " + tt.step + "\n"
			path := writeWorkflow(t, root, "probe.yaml", input)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			var output bytes.Buffer
			err := check(ctx, root, pinact, &output)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("guard failed: %v\n%s", err, &output)
				}
			} else if err == nil || !strings.Contains(output.String()+err.Error(), tt.want) {
				t.Fatalf("got %v\n%s\nwant failure containing %q", err, &output, tt.want)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != input {
				t.Fatal("check mode modified the workflow")
			}
		})
	}
}

func writeWorkflow(t *testing.T, root, name, data string) string {
	t.Helper()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
