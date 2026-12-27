package action

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A later npm skips install scripts that no allowScripts entry covers: node then has no binary, and
// pnpm 12 is left a placeholder that cannot be executed. npm 11 turns the same gap into an error with
// strict-allow-scripts, which is what this uses. Runs setup.sh and run.sh with the real npm of
// BDIFF_TOOL_ROOT and the registry; what needs root is faked.
func TestActionInstallsWithStrictAllowScripts(t *testing.T) {
	root := os.Getenv("BDIFF_TOOL_ROOT")
	if root == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run") // for its node and npm
	}
	d := t.TempDir()
	repo, fake := filepath.Join(d, "repo"), filepath.Join(d, "fake")
	os.MkdirAll(repo, 0o755)
	os.MkdirAll(fake, 0o755)
	// npm 11's strict mode fails with ENOENT on a --prefix that does not exist yet.
	os.MkdirAll(filepath.Join(d, "bd-tool"), 0o755)
	for _, name := range []string{"sudo", "bwrap", "go", "bd"} {
		os.WriteFile(filepath.Join(fake, name), []byte("#!/bin/bash\n"), 0o755)
	}
	// Linked in, because the scripts drop node_modules folders from PATH.
	for _, name := range []string{"node", "npm"} {
		real, err := filepath.EvalSymlinks(filepath.Join(root, "node_modules", ".bin", name))
		if err != nil {
			t.Fatal(err)
		}
		os.Symlink(real, filepath.Join(fake, name))
	}
	lock := filepath.Join(repo, "pnpm-lock.yaml")
	os.WriteFile(lock, []byte("lockfileVersion: '9.0'\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "package.json"), []byte("{}"), 0o644)
	// An npm without the setting would ignore it, and this would pass without the fix.
	if c := sh(t, "/", []string{"PATH=" + fake + ":" + os.Getenv("PATH")}, filepath.Join(fake, "npm"), "config", "ls", "-l"); !strings.Contains(c, "strict-allow-scripts") {
		t.Skip("the npm of BDIFF_TOOL_ROOT has no strict-allow-scripts")
	}
	env := []string{"RUNNER_TEMP=" + d, "GITHUB_ACTION_PATH=" + d, "GITHUB_WORKSPACE=" + repo,
		"GITHUB_OUTPUT=" + filepath.Join(d, "output"), "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
		"BD_BINARY=" + filepath.Join(fake, "bd"), "BD_TOOL_ROOT=", "BD_BASE_LOCKFILE=" + lock,
		"npm_config_strict_allow_scripts=true",
		"PATH=" + fake + ":" + os.Getenv("PATH")}
	for _, name := range []string{"setup.sh", "run.sh"} {
		script, _ := filepath.Abs(name)
		sh(t, ".", env, "bash", script)
	}
	// Executed directly, as behaviordiff does: a shell would hide a placeholder.
	for _, name := range []string{"node", "pnpm"} {
		c := exec.Command(filepath.Join(d, "bd-tool", "node_modules", ".bin", name), "--version")
		c.Dir = "/"
		if out, err := c.CombinedOutput(); err != nil {
			t.Errorf("%s: %v %s", name, err, out)
		}
	}
}
