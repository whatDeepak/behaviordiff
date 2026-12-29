package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// installRun runs a project with one local dependency whose postinstall writes DEP-RAN, plus the
// given extra files, and returns the run's directory and metadata.
func installRun(t *testing.T, files map[string]string) (string, Meta) {
	t.Helper()
	return runProject(t, []string{"node", "-e", "0"}, files)
}

// runProject is installRun with its own test command.
func runProject(t *testing.T, test []string, files map[string]string) (string, Meta) {
	t.Helper()
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	root, out := t.TempDir(), t.TempDir()
	all := map[string]string{
		"package.json":      `{"name":"p","version":"1.0.0","dependencies":{"dep":"file:dep"}}`,
		"package-lock.json": `{"name":"p","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"p","version":"1.0.0","dependencies":{"dep":"file:dep"}},"dep":{"version":"1.0.0","hasInstallScript":true},"node_modules/dep":{"resolved":"dep","link":true}}}`,
		"dep/package.json":  `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"echo DEP-RAN"}}`,
	}
	for name, body := range files {
		all[name] = body
	}
	for name, body := range all {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Run(context.Background(), Options{ProjectRoot: root, OutDir: out, ToolRoot: tool, TestCmd: test})
	if err != nil {
		t.Fatal(err)
	}
	return out, m
}

func output(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The project's own settings must not quietly stop a dependency's script.
func TestProjectSettingsCannotSkipInstallScripts(t *testing.T) {
	withDeny := `{"name":"p","version":"1.0.0","dependencies":{"dep":"file:dep"},"allowScripts":{"dep":false}}`
	for name, files := range map[string]map[string]string{
		"plain":           nil,
		"denied":          {"package.json": withDeny},
		"global npmrc":    {".npmrc": "global=true\n"},
		"global location": {".npmrc": "location=global\n"},
		"ignore scripts":  {".npmrc": "ignore-scripts=true\n"},
		"dry run":         {".npmrc": "dry-run=true\n"},
		"prefix":          {".npmrc": "prefix=/tmp/elsewhere\n"},
		"workspaces":      {".npmrc": "workspaces=true\n"},
		"workspace":       {".npmrc": "workspace=nothing\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, m := installRun(t, files)
			if out := output(t, dir, "stdout-install.txt"); !strings.Contains(out, "\nDEP-RAN") && m.InstallExit == 0 {
				t.Errorf("the script was skipped without a word:\n%s", out)
			}
		})
	}
}

// Files under /tmp are reported, so npm and Node must not leave their own there in every run.
func TestOnlyTheProjectWritesUnderTmp(t *testing.T) {
	dir, _ := runProject(t, []string{"npm", "test"}, map[string]string{
		"package.json": `{"name":"p","version":"1.0.0","dependencies":{"dep":"file:dep"},"scripts":{"test":"node -e \"require('module').enableCompileCache?.(); require('fs').writeFileSync('/tmp/mine', 'x')\""}}`,
	})
	for name, want := range map[string][]string{"trace.txt": {"/tmp/mine"}, "trace-install.txt": nil} {
		events, err := facts.ParseTrace(strings.NewReader(output(t, dir, name)))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range facts.Extract(events, facts.Options{Home: sandbox.HomeDir, Work: sandbox.WorkDir}) {
			if strings.HasPrefix(f.Value, "/tmp/") && f.Type == facts.FileWriteOutside {
				got = append(got, f.Value)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %d files under /tmp %v, want %v", name, len(got), got[:min(len(got), 5)], want)
		}
	}
}

// What the tests run must not be changeable by an install script without a word.
func TestInstallScriptsChangingTheProjectAreReported(t *testing.T) {
	for _, file := range []string{"package.json", ".npmrc"} {
		dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"echo ' ' >> \"$INIT_CWD/` + file + `\""}}`})
		var m map[string]any
		json.Unmarshal([]byte(output(t, dir, "meta.json")), &m)
		if m["install_changed"] == nil {
			t.Errorf("%s: not reported: %v", file, m)
		}
	}
}

// npm itself must not read the fake ~/.npmrc, or a package reading it could never be told apart.
func TestNpmLeavesTheFakeNpmrcAlone(t *testing.T) {
	dir, _ := installRun(t, nil)
	for _, name := range []string{"trace-install.txt"} {
		if strings.Contains(output(t, dir, name), `"/home/sandbox/.npmrc", O_RDONLY`) {
			t.Errorf("%s: npm opened ~/.npmrc", name)
		}
	}
}

// A script that leaves a process behind must not get it killed before it is observed.
func TestInstallScriptBackgroundProcessesAreWaitedFor(t *testing.T) {
	dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"(sleep 1; echo LATE) &"}}`})
	if out := output(t, dir, "stdout-install.txt"); !strings.Contains(out, "\nLATE") {
		t.Errorf("the background process was cut off:\n%s", out)
	}
}

// npm takes the project root from any level above a --subdir.
func TestSetupCoversEveryLevelAboveSubdir(t *testing.T) {
	ws := t.TempDir()
	os.MkdirAll(filepath.Join(ws, "a", "b"), 0o755)
	before := testSetup(ws, "a/b")
	for _, name := range []string{"a/package.json", "a/.npmrc"} {
		os.WriteFile(filepath.Join(ws, name), []byte("x"), 0o644)
		if testSetup(ws, "a/b")[name] == before[name] {
			t.Errorf("%s: change not seen", name)
		}
	}
}

// Waiting for leftover processes must not look like something a package ran.
func TestWaitingAddsNoProcessOfItsOwn(t *testing.T) {
	dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"(read x < /dev/zero & p=$!; node -e \"setTimeout(()=>{},800)\"; kill $p) &"}}`})
	if strings.Contains(output(t, dir, "trace-install.txt"), `["sleep"`) {
		t.Error("the wait ran sleep")
	}
}

// A file the install scripts left and the tests did not touch is not a change of the tests'.
func TestAnUntouchedInstallFileIsNotCountedTwice(t *testing.T) {
	home, out := t.TempDir(), t.TempDir()
	before, err := sandbox.TakeSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(home, ".profile"), []byte("x"), 0o644)
	if before, err = compareHome(home, before, filepath.Join(out, installHomeChangesFile)); err != nil {
		t.Fatal(err)
	}
	if _, err = compareHome(home, before, filepath.Join(out, homeChangesFile)); err != nil {
		t.Fatal(err)
	}
	if c, err := ReadHomeChanges(out); err != nil || len(c.Paths) != 0 {
		t.Errorf("%v %v", c.Paths, err)
	}
}

// Nor may they stop the project's tests from running while the command still succeeds.
func TestProjectSettingsCannotSkipTests(t *testing.T) {
	for _, npmrc := range []string{"script-shell=/bin/true", "if-present=true", "ignore-scripts=true", "usage=true", "versions=true", "global=true"} {
		t.Run(npmrc, func(t *testing.T) {
			dir, m := runProject(t, []string{"npm", "test"}, map[string]string{
				"package.json": `{"name":"p","version":"1.0.0","scripts":{"pretest":"echo PRE-RAN","test":"echo TEST-RAN"},"dependencies":{"dep":"file:dep"}}`,
				".npmrc":       npmrc + "\n",
			})
			out := output(t, dir, "stdout.txt")
			if m.ExitCode == 0 && (!strings.Contains(out, "\nPRE-RAN") || !strings.Contains(out, "\nTEST-RAN")) {
				t.Errorf("the tests were skipped without a word:\n%s", out)
			}
		})
	}
}

// A dependency reached only through a local one has its install script run too.
func TestProjectSettingsCannotSkipScriptsBehindALocalDependency(t *testing.T) {
	for _, npmrc := range []string{"", "workspaces=false\n"} {
		t.Run(npmrc, func(t *testing.T) {
			dir, m := runProject(t, []string{"node", "-e", "0"}, map[string]string{
				".npmrc":            npmrc,
				"package-lock.json": `{"name":"p","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"p","version":"1.0.0","dependencies":{"dep":"file:dep"}},"dep":{"version":"1.0.0","dependencies":{"sub":"file:../sub"}},"node_modules/dep":{"resolved":"dep","link":true},"node_modules/sub":{"resolved":"sub","link":true},"sub":{"version":"1.0.0","hasInstallScript":true}}}`,
				"dep/package.json":  `{"name":"dep","version":"1.0.0","dependencies":{"sub":"file:../sub"}}`,
				"sub/package.json":  `{"name":"sub","version":"1.0.0","scripts":{"postinstall":"echo SUB-RAN"}}`,
			})
			if out := output(t, dir, "stdout-install.txt"); m.InstallExit == 0 && !strings.Contains(out, "\nSUB-RAN") {
				t.Errorf("the script was skipped without a word:\n%s", out)
			}
		})
	}
}

// A folder the tests run npm in has an .npmrc of its own, which is not removed.
func TestANestedNpmrcCannotSkipTests(t *testing.T) {
	for _, npmrc := range []string{"script-shell=/bin/true", "ignore-scripts=true", "usage=true"} {
		t.Run(npmrc, func(t *testing.T) {
			dir, m := runProject(t, []string{"npm", "test"}, map[string]string{
				"package.json":     `{"name":"p","version":"1.0.0","scripts":{"test":"cd e2e && npm test"},"dependencies":{"dep":"file:dep"}}`,
				"e2e/package.json": `{"name":"e2e","version":"1.0.0","scripts":{"pretest":"echo PRE-RAN","test":"echo TEST-RAN"}}`,
				"e2e/.npmrc":       npmrc + "\n",
			})
			out := output(t, dir, "stdout.txt")
			if m.ExitCode == 0 && (!strings.Contains(out, "\nPRE-RAN") || !strings.Contains(out, "\nTEST-RAN")) {
				t.Errorf("the tests were skipped without a word:\n%s", out)
			}
		})
	}
}
