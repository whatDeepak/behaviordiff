package action

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Needs real pnpm roots: BDIFF_PNPM_ROOTS, as in internal/runner/pnpm_test.go.
func TestRunScriptComparesPnpmLockfiles(t *testing.T) {
	roots := filepath.SplitList(os.Getenv("BDIFF_PNPM_ROOTS"))
	if len(roots) == 0 {
		t.Skip("set BDIFF_PNPM_ROOTS to run")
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
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-exec/tarballs", repo+"/")
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-exec/pnpm-"+side+"/.", repo+"/app/")
	}
	git("init", "-q")
	copyIn("old")
	git("add", ".")
	git("commit", "-qm", "old")
	base := git("rev-parse", "HEAD")
	run := func() (outputs, report string) {
		out, sum := filepath.Join(d, "output"), filepath.Join(d, "summary")
		os.Remove(out)
		os.Remove(sum)
		script, _ := filepath.Abs("run.sh")
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + sum,
			"BD_BINARY=" + bin, "BD_TOOL_ROOT=" + roots[0], "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + base, "BD_RUNS=2"}, "bash", script)
		o, _ := os.ReadFile(out)
		r, _ := os.ReadFile(sum)
		return string(o), string(r)
	}

	if o, r := run(); !strings.Contains(o, "exit-code=0") || !strings.Contains(r, "did not change") {
		t.Errorf("unchanged lockfile: %q %q", o, r)
	}
	copyIn("new")
	git("add", ".")
	git("commit", "-qm", "bump")
	if o, r := run(); !strings.Contains(o, "exit-code=1") || !strings.Contains(r, "process_exec") {
		t.Errorf("bump: %q %q", o, r)
	}
	os.WriteFile(filepath.Join(repo, "app", "package-lock.json"), []byte("{}"), 0o644)
	if o, r := run(); !strings.Contains(o, "exit-code=2") || !strings.Contains(r, "both npm and pnpm") {
		t.Errorf("both lockfiles: %q %q", o, r)
	}
}

// The Action installs pnpm itself: 10 for a project that names a pnpm 10, else 12, or what the input says.
func TestRunScriptInstallsPnpm(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run") // for its node
	}
	node, err := filepath.EvalSymlinks(filepath.Join(tool, "node_modules", ".bin", "node"))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ manifest, input, want, code string }{
		"a pnpm 10 project":    {`{"packageManager":"pnpm@10.33.4+sha512.abc"}`, "", "pnpm@10", "0"},
		"a pnpm 12 project":    {`{"packageManager":"pnpm@12.31.0"}`, "", "pnpm@12", "0"},
		"nothing said":         {`{}`, "", "pnpm@12", "0"},
		"no json":              {`{`, "", "pnpm@12", "0"},
		"the input wins":       {`{"packageManager":"pnpm@12.31.0"}`, "10.34.10", "pnpm@10.34.10", "0"},
		"not a version":        {`{}`, "file:../evil", "", "2"},
		"an unsupported major": {`{}`, "11", "", "2"},
	} {
		d := t.TempDir()
		repo, fake := filepath.Join(d, "repo"), filepath.Join(d, "fake")
		os.MkdirAll(repo, 0o755)
		os.MkdirAll(fake, 0o755)
		os.Symlink(node, filepath.Join(fake, "node"))
		lock := filepath.Join(repo, "pnpm-lock.yaml")
		os.WriteFile(lock, []byte("lockfileVersion: '9.0'\n"), 0o644)
		os.WriteFile(filepath.Join(repo, "package.json"), []byte(c.manifest), 0o644)
		called := filepath.Join(d, "npm-args")
		os.WriteFile(filepath.Join(fake, "npm"), []byte("#!/bin/bash\necho \"$PWD $*\" >"+called+"\n"), 0o755)
		os.WriteFile(filepath.Join(fake, "bd"), []byte("#!/bin/bash\necho \"$*\" >"+d+"/bd-args\n"), 0o755)
		out := filepath.Join(d, "output")
		script, _ := filepath.Abs("run.sh")
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
			"BD_BINARY=" + filepath.Join(fake, "bd"), "BD_TOOL_ROOT=", "BD_BASE_LOCKFILE=" + lock, "BD_PNPM_VERSION=" + c.input,
			"PATH=" + fake + ":" + os.Getenv("PATH")}, "bash", script)
		o, _ := os.ReadFile(out)
		args, _ := os.ReadFile(called)
		if !strings.Contains(string(o), "exit-code="+c.code) || (c.want == "") != (len(args) == 0) ||
			c.want != "" && !strings.HasSuffix(strings.TrimSpace(string(args)), " "+c.want) || strings.HasPrefix(string(args), repo) {
			t.Errorf("%s: %q, npm %q", name, o, args)
		}
		if bd, _ := os.ReadFile(d + "/bd-args"); c.code == "0" && !strings.HasSuffix(strings.TrimSpace(string(bd)), "-- pnpm test") {
			t.Errorf("%s: %q", name, bd)
		}
	}
}

// A change of package manager, with the new one's lockfile already lying in the base, must not read
// as an unchanged lockfile.
func TestRunScriptRefusesAChangeOfPackageManager(t *testing.T) {
	for removed, kept := range map[string]string{"package-lock.json": "pnpm-lock.yaml", "pnpm-lock.yaml": "package-lock.json"} {
		d := t.TempDir()
		repo := filepath.Join(d, "repo")
		os.MkdirAll(repo, 0o755)
		for _, f := range []string{removed, kept, "package.json"} {
			os.WriteFile(filepath.Join(repo, f), []byte("{}\n"), 0o644)
		}
		sh(t, repo, nil, "bash", "-ec", "git init -q -b main . && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm both")
		base := strings.TrimSpace(sh(t, repo, nil, "git", "rev-parse", "HEAD"))
		os.Remove(filepath.Join(repo, removed))
		out, sum := filepath.Join(d, "output"), filepath.Join(d, "summary")
		script, _ := filepath.Abs("run.sh")
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + sum,
			"BD_BINARY=/bin/false", "BD_TOOL_ROOT=/nonexistent", "BD_BASE_REF=" + base}, "bash", script)
		o, _ := os.ReadFile(out)
		r, _ := os.ReadFile(sum)
		if !strings.Contains(string(o), "exit-code=2") || !strings.Contains(string(r), removed) {
			t.Errorf("%s removed: %q %q", removed, o, r)
		}
	}
}
