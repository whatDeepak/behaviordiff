package action

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run.sh must say "not exercised" only when nothing else made the result inconclusive.
func TestRunScriptMarksNotExercised(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run") // for its node
	}
	d := t.TempDir()
	repo := filepath.Join(d, "repo")
	os.MkdirAll(repo, 0o755)
	lock := filepath.Join(repo, "package-lock.json")
	os.WriteFile(lock, []byte("{}"), 0o644)
	// Stands in for behaviordiff: writes $REPORT to --out and exits with $CODE.
	bin := filepath.Join(d, "bd")
	os.WriteFile(bin, []byte(`#!/bin/bash
while [ "$1" != --out ]; do shift; done
mkdir -p "$2"
[ -z "$REPORT" ] || printf '%s' "$REPORT" >"$2/report.json"
exit "$CODE"
`), 0o755)
	script, _ := filepath.Abs("run.sh")
	for name, c := range map[string]struct {
		code, report string
		want         bool
	}{
		"nothing opened":    {"3", `{"Reasons":null,"Coverage":{"Unknown":false}}`, true},
		"empty reasons":     {"3", `{"Reasons":[],"Coverage":{"Unknown":false}}`, true},
		"a run failed":      {"3", `{"Reasons":["old/r1: test exit 1"],"Coverage":{"Unknown":false}}`, false},
		"unsupported lock":  {"3", `{"Reasons":null,"Coverage":{"Unknown":true}}`, false},
		"no report":         {"3", ``, false},
		"unreadable report": {"3", `{`, false},
		"added":             {"1", `{"Reasons":null,"Coverage":{"Unknown":false}}`, false},
		"nothing added":     {"0", `{"Reasons":null,"Coverage":{"Unknown":false}}`, false},
	} {
		out := filepath.Join(d, "output")
		os.Remove(out)
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
			"BD_BINARY=" + bin, "BD_BASE_LOCKFILE=" + lock, "CODE=" + c.code, "REPORT=" + c.report,
			"PATH=" + filepath.Join(tool, "node_modules", ".bin") + ":" + os.Getenv("PATH")}, "bash", script)
		o, _ := os.ReadFile(out)
		if !strings.Contains(string(o), "exit-code="+c.code) || strings.Contains(string(o), "not-exercised=true") != c.want {
			t.Errorf("%s: %q", name, o)
		}
	}
}
