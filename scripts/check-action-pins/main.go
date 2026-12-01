// check-action-pins enforces the repository's GitHub Actions workflow
// invariants: block-style SHA-pinned actions with release comments,
// least-privilege permissions, disabled checkout credential persistence, and
// explicit job timeouts, then optionally verifies action SHAs with pinact.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	shaPattern            = regexp.MustCompile(`^[0-9a-f]{40}$`)
	versionCommentPattern = regexp.MustCompile(`^#\s*v\d+\.\d+\.\d+([.-][0-9A-Za-z.-]+)?$`)
)

func main() {
	pinact := flag.String("pinact", "pinact", "path to the pinned pinact binary (empty for offline checks only)")
	flag.Parse()
	if err := check(context.Background(), ".", *pinact, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check(ctx context.Context, root, pinact string, output io.Writer) error {
	if err := checkWorkflows(filepath.Join(root, ".github", "workflows")); err != nil {
		return err
	}
	if pinact == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, pinact, "run", "--check", "--verify-comment")
	cmd.Dir = root
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("pinact: %w", err)
	}
	return nil
}

func checkWorkflows(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := checkWorkflow(path, data); err != nil {
			return err
		}
	}
	return nil
}

func checkWorkflow(path string, data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := checkNode(path, &doc, false); err != nil {
		return err
	}
	if len(doc.Content) == 0 {
		return fmt.Errorf("%s:1: empty workflow file; define top-level permissions and jobs", path)
	}
	root := resolveAlias(doc.Content[0])
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("%s:%d: workflow root must be a YAML mapping", path, root.Line)
	}
	if err := checkPins(path, root); err != nil {
		return err
	}
	if err := checkTopPermissions(path, root); err != nil {
		return err
	}
	return checkJobs(path, root)
}

func checkStyle(path string, data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return checkNode(path, &doc, false)
}

func checkNode(path string, node *yaml.Node, flow bool) error {
	flow = flow || node.Style&yaml.FlowStyle != 0
	if node.Kind == yaml.MappingNode && flow {
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Value == "uses" {
				// pinact v5 scans lines, not YAML, so a flow-style action can
				// otherwise bypass both SHA and version-comment verification.
				return fmt.Errorf("%s:%d: uses: %s: flow-style action declarations bypass pinact; use a block-style uses: entry", path, key.Line, value.Value)
			}
		}
	}
	for _, child := range node.Content {
		if err := checkNode(path, child, flow); err != nil {
			return err
		}
	}
	return nil
}

func checkPins(path string, node *yaml.Node) error {
	node = resolveAlias(node)
	if node == nil {
		return nil
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], resolveAlias(node.Content[i+1])
			if key.Value == "uses" && value != nil {
				if err := validateActionPin(path, key, value); err != nil {
					return err
				}
			}
		}
	}
	for _, child := range node.Content {
		if err := checkPins(path, child); err != nil {
			return err
		}
	}
	return nil
}

func validateActionPin(path string, key, value *yaml.Node) error {
	action, ref, ok := strings.Cut(value.Value, "@")
	if !ok || action == "" || !shaPattern.MatchString(ref) {
		return fmt.Errorf("%s:%d: uses: %s: action must be pinned to a full 40-character commit SHA with a trailing \"# vX.Y.Z\" comment (e.g. uses: owner/repo@<sha> # v1.2.3)", path, key.Line, value.Value)
	}
	comment := strings.TrimSpace(value.LineComment)
	if comment == "" {
		comment = strings.TrimSpace(key.LineComment)
	}
	if !versionCommentPattern.MatchString(comment) {
		return fmt.Errorf("%s:%d: uses: %s: missing or invalid release comment; add a trailing \"# vX.Y.Z\" comment matching the pinned tag", path, key.Line, value.Value)
	}
	return nil
}

func checkTopPermissions(path string, root *yaml.Node) error {
	permKey, permVal := mappingLookup(root, "permissions")
	if permKey == nil || permVal == nil {
		return fmt.Errorf("%s:%d: missing top-level \"permissions\"; declare \"permissions: {}\" or \"permissions: { contents: read }\"", path, root.Line)
	}
	permVal = resolveAlias(permVal)
	if permVal.Kind != yaml.MappingNode {
		return fmt.Errorf("%s:%d: top-level permissions must be \"{}\" or \"contents: read\", not %q; scope write permissions to the job that needs them", path, permKey.Line, permVal.Value)
	}
	for i := 0; i < len(permVal.Content); i += 2 {
		k, v := permVal.Content[i], resolveAlias(permVal.Content[i+1])
		if k.Value != "contents" || v.Value != "read" {
			return fmt.Errorf("%s:%d: top-level permissions allows %s: %s; top-level permissions must be \"{}\" or \"contents: read\" and extra/write scopes belong on the specific job", path, k.Line, k.Value, v.Value)
		}
	}
	return nil
}

func checkJobs(path string, root *yaml.Node) error {
	_, jobsVal := mappingLookup(root, "jobs")
	jobsVal = resolveAlias(jobsVal)
	if jobsVal == nil || jobsVal.Kind != yaml.MappingNode || len(jobsVal.Content) == 0 {
		return fmt.Errorf("%s:%d: workflow must define at least one job under \"jobs:\"", path, root.Line)
	}
	for i := 0; i < len(jobsVal.Content); i += 2 {
		jobKey := jobsVal.Content[i]
		jobName := jobKey.Value
		jobMap := resolveAlias(jobsVal.Content[i+1])
		if jobMap == nil || jobMap.Kind != yaml.MappingNode {
			return fmt.Errorf("%s:%d: job %s: job definition must be a mapping", path, jobKey.Line, jobName)
		}
		if err := checkJobPermissions(path, jobName, jobMap); err != nil {
			return err
		}
		if err := checkJobTimeout(path, jobKey, jobMap); err != nil {
			return err
		}
		if err := checkJobSteps(path, jobName, jobMap); err != nil {
			return err
		}
	}
	return nil
}

func checkJobPermissions(path, jobName string, jobMap *yaml.Node) error {
	permKey, permVal := mappingLookup(jobMap, "permissions")
	if permKey == nil || permVal == nil {
		return nil
	}
	permVal = resolveAlias(permVal)
	if permVal.Kind != yaml.MappingNode {
		return fmt.Errorf("%s:%d: job %s: permissions must be a mapping of explicit scopes, not %q; list only the required scopes (read/write/none)", path, permKey.Line, jobName, permVal.Value)
	}
	for i := 0; i < len(permVal.Content); i += 2 {
		scopeKey, scopeVal := permVal.Content[i], resolveAlias(permVal.Content[i+1])
		switch scopeVal.Value {
		case "read", "write", "none":
		default:
			return fmt.Errorf("%s:%d: job %s: invalid permission %q for %q; use read, write, or none", path, scopeVal.Line, jobName, scopeVal.Value, scopeKey.Value)
		}
	}
	return nil
}

func checkJobTimeout(path string, jobKey, jobMap *yaml.Node) error {
	_, timeoutVal := mappingLookup(jobMap, "timeout-minutes")
	timeoutVal = resolveAlias(timeoutVal)
	if timeoutVal == nil {
		return fmt.Errorf("%s:%d: job %s: missing \"timeout-minutes\"; set a positive integer timeout such as \"timeout-minutes: 10\"", path, jobKey.Line, jobKey.Value)
	}
	minutes, err := strconv.Atoi(timeoutVal.Value)
	if err != nil || minutes <= 0 {
		return fmt.Errorf("%s:%d: job %s: invalid \"timeout-minutes: %s\"; set a positive integer timeout such as \"timeout-minutes: 10\"", path, timeoutVal.Line, jobKey.Value, timeoutVal.Value)
	}
	return nil
}

func checkJobSteps(path, jobName string, jobMap *yaml.Node) error {
	_, stepsVal := mappingLookup(jobMap, "steps")
	stepsVal = resolveAlias(stepsVal)
	if stepsVal == nil {
		return nil
	}
	if stepsVal.Kind != yaml.SequenceNode {
		return fmt.Errorf("%s:%d: job %s: steps must be a sequence", path, stepsVal.Line, jobName)
	}
	for _, stepNode := range stepsVal.Content {
		stepMap := resolveAlias(stepNode)
		if stepMap == nil || stepMap.Kind != yaml.MappingNode {
			continue
		}
		usesKey, usesVal := mappingLookup(stepMap, "uses")
		usesVal = resolveAlias(usesVal)
		if usesKey == nil || usesVal == nil {
			continue
		}
		if usesVal.Value == "actions/checkout" || strings.HasPrefix(usesVal.Value, "actions/checkout@") {
			if !hasPersistCredentialsFalse(stepMap) {
				return fmt.Errorf("%s:%d: uses: %s: actions/checkout must disable credential persistence; set \"with: { persist-credentials: false }\"", path, usesKey.Line, usesVal.Value)
			}
		}
	}
	return nil
}

func hasPersistCredentialsFalse(stepMap *yaml.Node) bool {
	_, withVal := mappingLookup(stepMap, "with")
	withVal = resolveAlias(withVal)
	if withVal == nil || withVal.Kind != yaml.MappingNode {
		return false
	}
	_, persistVal := mappingLookup(withVal, "persist-credentials")
	persistVal = resolveAlias(persistVal)
	return persistVal != nil && persistVal.Value == "false"
}

func mappingLookup(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	m = resolveAlias(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i].Value != "<<" {
			continue
		}
		merged := resolveAlias(m.Content[i+1])
		if merged == nil {
			continue
		}
		switch merged.Kind {
		case yaml.MappingNode:
			if k, v := mappingLookup(merged, key); k != nil {
				return k, v
			}
		case yaml.SequenceNode:
			for _, elem := range merged.Content {
				if k, v := mappingLookup(elem, key); k != nil {
					return k, v
				}
			}
		}
	}
	return nil, nil
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}
