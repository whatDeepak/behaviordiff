package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Runs real sandboxed, traced runs. Needs bwrap, strace and a toolchain directory:
// BDIFF_TOOL_ROOT=$HOME/.local/bdiff-node go test ./internal/runner
func TestTracedRunsOfFxExec(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	root, _ := filepath.Abs("../../fixtures/fx-exec")
	trace := func(side string) string {
		out := t.TempDir()
		m, err := Run(context.Background(), Options{ProjectRoot: root, Subdir: side, OutDir: out, ToolRoot: tool})
		if err != nil {
			t.Fatalf("%s: %v", side, err)
		}
		if m.ExitCode != 0 || !m.PrefetchOK || m.TraceBytes == 0 {
			t.Fatalf("%s: %+v", side, m)
		}
		b, err := os.ReadFile(filepath.Join(out, "trace.txt"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const idExec = `execve("/usr/bin/id"`
	if strings.Contains(trace("old"), idExec) {
		t.Error("v1 must not exec id")
	}
	if !strings.Contains(trace("new"), idExec) {
		t.Error("v2 should exec id")
	}
}
