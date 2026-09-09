package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCleanupDryRunAndJSON(t *testing.T) {
	h := newHarness(t)
	h.mustRun("new", "work", "--isolate-data")
	data := h.store.DataPath("work")
	if err := os.RemoveAll(h.store.Path("work")); err != nil {
		t.Fatal(err)
	}
	out := h.mustRun("cleanup", "--dry-run", "--json")
	var rows []orphanJSON
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("json: %v (%q)", err, out)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %#v", rows)
	}
	if !strings.Contains(out, data) || !strings.Contains(out, `"kind": "data"`) {
		t.Errorf("out = %q", out)
	}
}

func TestCleanupEmpty(t *testing.T) {
	h := newHarness(t)
	if out := h.mustRun("cleanup"); out != "nothing to clean\n" {
		t.Errorf("out = %q", out)
	}
}
