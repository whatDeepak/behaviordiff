package action

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func sh(t *testing.T, dir string, env []string, name string, args ...string) string {
	t.Helper()
	c := exec.Command(name, args...)
	c.Dir, c.Env = dir, append(os.Environ(), env...)
	b, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, b)
	}
	return string(b)
}

// Needs a real npm: BDIFF_TOOL_ROOT=$HOME/.local/bdiff-node. Builds a two-commit repository from the
// fx-exec fixture, where the second commit is the "bump", and runs the action's script on it.
func TestRunScript(t *testing.T) {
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
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-exec/tarballs", repo+"/")
		sh(t, ".", nil, "cp", "-r", "../fixtures/fx-exec/"+side+"/.", repo+"/app/")
	}
	git("init", "-q")
	copyIn("old")
	git("add", ".")
	git("commit", "-qm", "old")
	base := git("rev-parse", "HEAD")
	run := func(ref string) (outputs, report string) {
		out, sum := filepath.Join(d, "output"), filepath.Join(d, "summary")
		os.Remove(out)
		os.Remove(sum)
		script, _ := filepath.Abs("run.sh")
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + sum,
			"BD_BINARY=" + bin, "BD_TOOL_ROOT=" + tool, "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + ref, "BD_RUNS=2"}, "bash", script)
		o, _ := os.ReadFile(out)
		r, _ := os.ReadFile(sum)
		return string(o), string(r)
	}

	if o, r := run(base); !strings.Contains(o, "exit-code=0") || !strings.Contains(r, "did not change") {
		t.Errorf("unchanged lockfile: %q %q", o, r)
	}
	copyIn("new")
	git("add", ".")
	git("commit", "-qm", "bump")
	if o, r := run(base); !strings.Contains(o, "exit-code=1") || !strings.Contains(r, "process_exec") {
		t.Errorf("bump: %q %q", o, r)
	}
	// npm prefers a shrinkwrap, so comparing package-lock.json would be a false clean.
	os.WriteFile(filepath.Join(repo, "app", "npm-shrinkwrap.json"), []byte("{}"), 0o644)
	if o, r := run(base); !strings.Contains(o, "exit-code=2") || !strings.Contains(r, "shrinkwrap") {
		t.Errorf("shrinkwrap: %q %q", o, r)
	}
	os.Remove(filepath.Join(repo, "app", "npm-shrinkwrap.json"))
	if o, r := run("main"); !strings.Contains(o, "exit-code=2") || !strings.Contains(r, "Did not run") {
		t.Errorf("bad ref: %q %q", o, r)
	}
	if o, _ := run(strings.Repeat("0", 40)); !strings.Contains(o, "exit-code=2") {
		t.Errorf("missing commit: %q", o)
	}
}

// The comment script must update the bot's earlier comment and not fail on a read-only token.
func TestCommentScript(t *testing.T) {
	d := t.TempDir()
	log := filepath.Join(d, "calls")
	report := filepath.Join(d, "report.md")
	os.WriteFile(report, []byte("## behaviordiff\n"), 0o644)
	script, _ := filepath.Abs("comment.sh")
	run := func(fake string) (string, string) {
		os.Remove(log)
		os.WriteFile(filepath.Join(d, "gh"), []byte("#!/bin/bash\necho \"$*\" >>"+log+"\n"+fake), 0o755)
		out := sh(t, d, []string{"PATH=" + d + ":" + os.Getenv("PATH"), "BD_PR=7", "BD_KEY=app/", "BD_REPORT=" + report, "GITHUB_REPOSITORY=o/r", "GH_TOKEN=x"}, "bash", script)
		calls, _ := os.ReadFile(log)
		return out, string(calls)
	}
	if _, calls := run("case \"$*\" in *--paginate*) echo 42;; esac"); !strings.Contains(calls, "behaviordiff:app/") || !strings.Contains(calls, "PATCH repos/o/r/issues/comments/42") {
		t.Errorf("update: %s", calls)
	}
	if _, calls := run("true"); !strings.Contains(calls, "POST repos/o/r/issues/7/comments") {
		t.Errorf("create: %s", calls)
	}
	if _, calls := run("case \"$*\" in *--paginate*) exit 1;; esac"); strings.Contains(calls, "POST") {
		t.Errorf("a failed listing must not create a second comment: %s", calls)
	}
	if out, _ := run("case \"$*\" in *POST*) exit 1;; esac"); !strings.Contains(out, "::warning::") {
		t.Errorf("read-only token: %s", out)
	}
}

// Both of these would let a pull request make the action report "did not change".
func TestRunScriptRefusesAHostileCheckout(t *testing.T) {
	for name, hostile := range map[string]string{
		"planted repository": `fake=$(mktemp -d); git init -q --bare -b main "$fake"
git --git-dir="$fake" --work-tree=app add -A
git --git-dir="$fake" --work-tree=app -c user.name=t -c user.email=t@t.invalid commit -qm planted
git --git-dir="$fake" config core.bare false; git --git-dir="$fake" config core.worktree .
cp -r "$fake"/. app/`,
		"symlinked directory": `git checkout -q -- app && mv app decoy && ln -s decoy app`,
	} {
		t.Run(name, func(t *testing.T) {
			d := t.TempDir()
			repo := filepath.Join(d, "repo")
			os.MkdirAll(filepath.Join(repo, "app"), 0o755)
			os.WriteFile(filepath.Join(repo, "app", "package-lock.json"), []byte("old\n"), 0o644)
			os.WriteFile(filepath.Join(repo, "app", "package.json"), []byte("{}\n"), 0o644)
			sh(t, repo, nil, "cp", "-r", "app", "decoy")
			sh(t, repo, nil, "bash", "-ec", "git init -q -b main . && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm old")
			base := strings.TrimSpace(sh(t, repo, nil, "git", "rev-parse", "HEAD"))
			os.WriteFile(filepath.Join(repo, "app", "package-lock.json"), []byte("new\n"), 0o644)
			if name == "planted repository" {
				sh(t, repo, nil, "bash", "-ec", hostile)
				// the planted repository answers for the base commit's id
				base = strings.TrimSpace(sh(t, repo, nil, "git", "-C", "app", "rev-parse", "HEAD"))
				sh(t, repo, nil, "bash", "-ec", "git fetch -q app main")
			} else {
				os.WriteFile(filepath.Join(repo, "app", "package-lock.json"), []byte("old\n"), 0o644)
				sh(t, repo, nil, "bash", "-ec", "rm -r app && ln -s decoy app && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm link")
			}
			script, _ := filepath.Abs("run.sh")
			out := filepath.Join(d, "output")
			sum := filepath.Join(d, "summary")
			sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + sum,
				"BD_BINARY=/bin/false", "BD_TOOL_ROOT=/nonexistent", "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + base}, "bash", script)
			o, _ := os.ReadFile(out)
			r, _ := os.ReadFile(sum)
			if !strings.Contains(string(o), "exit-code=2") {
				t.Errorf("%q %q", o, r)
			}
		})
	}
}

func TestRunScriptChecksTheDirectoryAndThePath(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "repo")
	for _, dir := range []string{"app", "decoy"} {
		os.MkdirAll(filepath.Join(repo, dir), 0o755)
		os.WriteFile(filepath.Join(repo, dir, "package-lock.json"), []byte("old\n"), 0o644)
		os.WriteFile(filepath.Join(repo, dir, "package.json"), []byte("{}\n"), 0o644)
	}
	sh(t, repo, nil, "bash", "-ec", "git init -q -b main . && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm old")
	base := strings.TrimSpace(sh(t, repo, nil, "git", "rev-parse", "HEAD"))
	bin, marker := filepath.Join(d, "node_modules", ".bin"), filepath.Join(d, "ran")
	os.MkdirAll(bin, 0o755)
	for _, name := range []string{"git", "node", "realpath", "cmp"} {
		os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho "+name+" >>"+marker+"\n"), 0o755)
	}
	run := func(env ...string) string {
		script, _ := filepath.Abs("run.sh")
		out := filepath.Join(d, "output")
		os.Remove(out)
		sh(t, ".", append([]string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
			"BD_BINARY=/bin/false", "BD_TOOL_ROOT=/nonexistent", "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + base}, env...), "bash", script)
		o, _ := os.ReadFile(out)
		return string(o)
	}
	if o := run("PATH=" + bin + ":/usr/bin:/bin"); !strings.Contains(o, "exit-code=0") {
		t.Errorf("unchanged: %q", o)
	}
	if ran, err := os.ReadFile(marker); err == nil {
		t.Errorf("ran from node_modules: %s", ran)
	}
	// With its own head lockfile, only the base comes through the symlinked directory.
	real := filepath.Join(d, "head.json")
	os.WriteFile(real, []byte("old\n"), 0o644)
	sh(t, repo, nil, "bash", "-ec", "rm -r app && ln -s decoy app")
	if o := run("BD_HEAD_LOCKFILE=" + real); !strings.Contains(o, "exit-code=2") {
		t.Errorf("symlinked directory: %q", o)
	}
}

// The all-runs input must reach the check as --all-runs, and only when it is "true".
func TestRunScriptPassesAllRuns(t *testing.T) {
	d := t.TempDir()
	repo, bin, args := filepath.Join(d, "repo"), filepath.Join(d, "behaviordiff"), filepath.Join(d, "args")
	os.MkdirAll(repo, 0o755)
	os.WriteFile(filepath.Join(repo, "package-lock.json"), []byte("new\n"), 0o644)
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$*\" >"+args+"\n"), 0o755)
	script, _ := filepath.Abs("run.sh")
	for value, want := range map[string]bool{"true": true, "false": false} {
		os.Remove(args)
		sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + filepath.Join(d, "output"), "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
			"BD_BINARY=" + bin, "BD_TOOL_ROOT=/nonexistent", "BD_BASE_LOCKFILE=old/package-lock.json", "BD_ALL_RUNS=" + value}, "bash", script)
		got, err := os.ReadFile(args)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), " --all-runs ") != want {
			t.Errorf("all-runs %s: %s", value, got)
		}
	}
	b, err := os.ReadFile("../action.yml")
	if err != nil || !strings.Contains(string(b), "BD_ALL_RUNS: ${{ inputs.all-runs }}") {
		t.Errorf("action.yml does not pass the all-runs input on: %v", err)
	}
}

// PATH is used to find the shell before any script can clean it.
func TestActionStepsNameTheShellByPath(t *testing.T) {
	b, err := os.ReadFile("../action.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "shell:") && l != "shell: /bin/bash --noprofile --norc -eo pipefail {0}" || strings.HasPrefix(l, "run: bash ") {
			t.Errorf("found on PATH: %s", l)
		}
	}
}

func TestRunScriptKeepsASubmoduleFromAnsweringForTheBase(t *testing.T) {
	d := t.TempDir()
	repo := filepath.Join(d, "repo")
	os.MkdirAll(filepath.Join(repo, "app"), 0o755)
	// The root and app lockfiles differ; a submodule put at app shares this history, so it has the base commit.
	os.WriteFile(filepath.Join(repo, "package-lock.json"), []byte("new\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "package.json"), []byte("{}\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "app", "package-lock.json"), []byte("old\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "app", "package.json"), []byte("{}\n"), 0o644)
	git := "git -c user.name=t -c user.email=t@t.invalid -c protocol.file.allow=always"
	sh(t, repo, nil, "bash", "-ec", "git init -q -b main . && git add -A && "+git+" commit -qm old")
	base := strings.TrimSpace(sh(t, repo, nil, "git", "rev-parse", "HEAD"))
	sh(t, repo, nil, "bash", "-ec", "git clone -q . ../fork && git rm -rqf app && "+git+" submodule add -q "+filepath.Join(d, "fork")+" app")
	// The submodule's own checkout holds the "new" lockfile at its root.
	script, _ := filepath.Abs("run.sh")
	out := filepath.Join(d, "output")
	sh(t, ".", []string{"RUNNER_TEMP=" + d, "GITHUB_WORKSPACE=" + repo, "GITHUB_OUTPUT=" + out, "GITHUB_STEP_SUMMARY=" + filepath.Join(d, "summary"),
		"BD_BINARY=/bin/false", "BD_TOOL_ROOT=/nonexistent", "BD_PROJECT=.", "BD_SUBDIR=app", "BD_BASE_REF=" + base}, "bash", script)
	if o, _ := os.ReadFile(out); !strings.Contains(string(o), "exit-code=2") {
		t.Errorf("%q", o)
	}
}
