package action

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Action reads the base from a commit, so a member's manifest has to come from there too.
func TestRunScriptComparesAWorkspaceMember(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run")
	}
	d := t.TempDir()
	bin := filepath.Join(d, "behaviordiff")
	sh(t, "..", nil, "go", "build", "-o", bin, "./cmd/behaviordiff")
	repo := filepath.Join(d, "repo")
	os.MkdirAll(filepath.Join(repo, "app"), 0o755)
	git := func(args ...string) string {
		return strings.TrimSpace(sh(t, repo, nil, "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...))
	}
	copyIn := func(side string) {
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-workspace/tarballs", repo+"/")
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-workspace/"+side+"/.", repo+"/app/")
	}
	git("init", "-q")
	copyIn("old")
	git("add", ".")
	git("commit", "-qm", "old")
	base := git("rev-parse", "HEAD")
	copyIn("new")
	git("add", ".")
	git("commit", "-qm", "bump")

	out, sum := filepath.Join(d, "output"), filepath.Join(d, "summary")
	script, _ := filepath.Abs("run.sh")
	sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + sum,
		"BD_BINARY=" + bin, "BD_TOOL_ROOT=" + tool, "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + base, "BD_RUNS=1"}, "bash", script)
	o, _ := os.ReadFile(out)
	r, _ := os.ReadFile(sum)
	if !strings.Contains(string(o), "exit-code=1") || !strings.Contains(string(r), "process_exec") {
		t.Errorf("%s\n%s", o, r)
	}
}
