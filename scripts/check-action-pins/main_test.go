package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const workflowHeader = "name: Probe\non: [push]\npermissions:\n  contents: read\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    steps:\n"

const pinnedCheckout = "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1"

func TestCheckStyle(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{"block action", workflowHeader + "      - uses: " + pinnedCheckout + " # v7.0.1\n", ""},
		{"flow action", workflowHeader + "      - {uses: actions/checkout@v4}\n", "probe.yaml:10: uses: actions/checkout@v4"},
		{"quoted flow key", workflowHeader + "      - {\"uses\": actions/checkout@main}\n", "probe.yaml:10: uses: actions/checkout@main"},
		{"multiline flow action", workflowHeader + "      - {\n          uses: actions/checkout@v4\n        }\n", "probe.yaml:11: uses: actions/checkout@v4"},
		{"flow steps", "jobs:\n  probe:\n    steps: [{uses: actions/checkout@v4}]\n", "probe.yaml:3: uses: actions/checkout@v4"},
		{"flow reusable workflow", "jobs: {probe: {uses: owner/repo/.github/workflows/ci.yml@main}}\n", "uses: owner/repo/.github/workflows/ci.yml@main"},
		{"other flow mappings", "jobs:\n  probe:\n    strategy: {matrix: {os: [ubuntu-latest, macos-latest]}}\n", ""},
		{"shell text is not an action", workflowHeader + "      - run: |\n          echo '- {uses: actions/checkout@v4}'\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(tt.yaml), &doc); err != nil {
				t.Fatal(err)
			}
			err := checkNode("probe.yaml", &doc, false)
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
	t.Run("invalid YAML", func(t *testing.T) {
		if err := checkWorkflow("probe.yaml", []byte("jobs: [")); err == nil || !strings.Contains(err.Error(), "probe.yaml:") {
			t.Fatalf("got %v, want error containing %q", err, "probe.yaml:")
		}
	})
}

func TestCheckWorkflowInvariants(t *testing.T) {
	validStep := "      - uses: " + pinnedCheckout + " # v7.0.1\n        with:\n          persist-credentials: false\n"
	tests := []struct {
		name string
		yaml string
		want []string
	}{
		{
			name: "compliant workflow with contents read",
			yaml: workflowHeader + validStep,
			want: nil,
		},
		{
			name: "compliant workflow with empty top permissions and job write scope",
			yaml: "name: Retry\non: [workflow_run]\npermissions: {}\njobs:\n  retry:\n    runs-on: ubuntu-latest\n    timeout-minutes: 5\n    permissions:\n      actions: write\n    steps:\n      - run: echo ok\n",
			want: nil,
		},
		{
			name: "compliant workflow with YAML step alias",
			yaml: "name: E2E\non: [pull_request]\npermissions:\n  contents: read\njobs:\n  linux:\n    runs-on: ubuntu-latest\n    timeout-minutes: 20\n    steps: &s\n" + validStep + "  macos:\n    runs-on: macos-latest\n    timeout-minutes: 20\n    steps: *s\n",
			want: nil,
		},
		{
			name: "compliant workflow with YAML merge keys on job and step",
			yaml: "name: Merge\non: [push]\npermissions: {}\nx-timeout: &timeout\n  timeout-minutes: 5\nx-perm: &perm\n  permissions:\n    contents: read\nx-checkout: &checkout\n  with:\n    persist-credentials: false\njobs:\n  probe:\n    <<: [*timeout, *perm]\n    runs-on: ubuntu-latest\n    steps:\n      - <<: *checkout\n        uses: " + pinnedCheckout + " # v7.0.1\n",
			want: nil,
		},
		{
			name: "unpinned tag reference",
			yaml: workflowHeader + "      - uses: actions/checkout@v4 # v4.0.0\n        with:\n          persist-credentials: false\n",
			want: []string{"probe.yaml:10:", "actions/checkout@v4", "40-character commit SHA", "# vX.Y.Z"},
		},
		{
			name: "unpinned branch reference",
			yaml: workflowHeader + "      - uses: actions/checkout@main # v7.0.1\n        with:\n          persist-credentials: false\n",
			want: []string{"probe.yaml:10:", "actions/checkout@main", "40-character commit SHA"},
		},
		{
			name: "short commit SHA",
			yaml: workflowHeader + "      - uses: actions/checkout@3d3c42e # v7.0.1\n        with:\n          persist-credentials: false\n",
			want: []string{"probe.yaml:10:", "actions/checkout@3d3c42e", "40-character commit SHA"},
		},
		{
			name: "missing version comment on pinned SHA",
			yaml: workflowHeader + "      - uses: " + pinnedCheckout + "\n        with:\n          persist-credentials: false\n",
			want: []string{"probe.yaml:10:", pinnedCheckout, "missing or invalid release comment", "# vX.Y.Z"},
		},
		{
			name: "non-semver comment on pinned SHA",
			yaml: workflowHeader + "      - uses: " + pinnedCheckout + " # pinned\n        with:\n          persist-credentials: false\n",
			want: []string{"probe.yaml:10:", pinnedCheckout, "missing or invalid release comment", "# vX.Y.Z"},
		},
		{
			name: "missing top-level permissions",
			yaml: "name: Probe\non: [push]\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:1:", "missing top-level \"permissions\"", "permissions: {}"},
		},
		{
			name: "top-level write-all permissions",
			yaml: "name: Probe\non: [push]\npermissions: write-all\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:3:", "top-level permissions", "write-all"},
		},
		{
			name: "top-level write scope on contents",
			yaml: "name: Probe\non: [push]\npermissions:\n  contents: write\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:4:", "contents: write", "top-level permissions must be \"{}\" or \"contents: read\""},
		},
		{
			name: "job-level write-all permissions",
			yaml: "name: Probe\non: [push]\npermissions: {}\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    permissions: write-all\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:8:", "job probe", "write-all", "read/write/none"},
		},
		{
			name: "job-level invalid permission level",
			yaml: "name: Probe\non: [push]\npermissions: {}\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 10\n    permissions:\n      contents: admin\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:9:", "job probe", "admin", "read, write, or none"},
		},
		{
			name: "checkout without persist-credentials false",
			yaml: workflowHeader + "      - uses: " + pinnedCheckout + " # v7.0.1\n",
			want: []string{"probe.yaml:10:", pinnedCheckout, "persist-credentials: false"},
		},
		{
			name: "checkout with persist-credentials true",
			yaml: workflowHeader + "      - uses: " + pinnedCheckout + " # v7.0.1\n        with:\n          persist-credentials: true\n",
			want: []string{"probe.yaml:10:", pinnedCheckout, "persist-credentials: false"},
		},
		{
			name: "checkout via YAML alias without persist-credentials false",
			yaml: "name: E2E\non: [pull_request]\npermissions:\n  contents: read\njobs:\n  linux:\n    runs-on: ubuntu-latest\n    timeout-minutes: 20\n    steps: &s\n      - uses: " + pinnedCheckout + " # v7.0.1\n  macos:\n    runs-on: macos-latest\n    timeout-minutes: 20\n    steps: *s\n",
			want: []string{"probe.yaml:10:", pinnedCheckout, "persist-credentials: false"},
		},
		{
			name: "job missing timeout-minutes",
			yaml: "name: Probe\non: [push]\npermissions: {}\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:5:", "job probe", "missing \"timeout-minutes\"", "timeout-minutes: 10"},
		},
		{
			name: "job with zero timeout-minutes",
			yaml: "name: Probe\non: [push]\npermissions: {}\njobs:\n  probe:\n    runs-on: ubuntu-latest\n    timeout-minutes: 0\n    steps:\n      - run: echo hi\n",
			want: []string{"probe.yaml:7:", "job probe", "invalid \"timeout-minutes: 0\"", "timeout-minutes: 10"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkWorkflow("probe.yaml", []byte(tt.yaml))
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("got nil, want error containing %v", tt.want)
			}
			for _, sub := range tt.want {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("error = %q, missing %q", err.Error(), sub)
				}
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
			if err == nil || !strings.Contains(err.Error(), path+":10:") {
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

func TestRepositoryWorkflows(t *testing.T) {
	var out bytes.Buffer
	if err := check(context.Background(), filepath.Join("..", ".."), "", &out); err != nil {
		t.Fatalf("repository workflows failed invariant check: %v\n%s", err, &out)
	}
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
	withPersistFalse := "\n        with:\n          persist-credentials: false"
	tests := []struct {
		name string
		step string
		want string
	}{
		{"matching comment", "- uses: " + pinnedCheckout + " # v7.0.1" + withPersistFalse, ""},
		{"mismatched comment", "- uses: " + pinnedCheckout + " # v7.0.0" + withPersistFalse, "action_version must be equal to commit_hash_of_version_annotation"},
		{"tag reference", "- uses: actions/checkout@v4" + withPersistFalse, "actions/checkout@v4"},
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
