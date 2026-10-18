// check-action-pins keeps workflow syntax within pinact's supported subset,
// then verifies both immutable references and their version comments.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

func main() {
	pinact := flag.String("pinact", "pinact", "path to the pinned pinact binary")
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
		if err := checkStyle(path, data); err != nil {
			return err
		}
	}
	return nil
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
