package check

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// fx-install's new version acts only in its postinstall script, and the command here loads nothing.
func TestInstallScriptsAreTraced(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	fx, err := filepath.Abs("../../fixtures/fx-install")
	if err != nil {
		t.Fatal(err)
	}
	for _, skip := range []bool{false, true} {
		rep, err := Run(context.Background(), Options{
			Runner: runner.Options{ProjectRoot: fx, Subdir: "old", ToolRoot: tool, TestCmd: []string{"node", "-e", "0"}, SkipInstallScripts: skip},
			Base:   filepath.Join(fx, "old", "package-lock.json"), Head: filepath.Join(fx, "new", "package-lock.json"),
			OutDir: filepath.Join(t.TempDir(), "out"), Runs: 1, Jobs: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []facts.Fact{{Type: facts.ProcessExec, Value: "id", Phase: facts.PhaseInstall}, {Type: facts.FileReadSensitive, Value: "$HOME/.aws/credentials", Phase: facts.PhaseInstall}} {
			if slices.Contains(rep.Added, f) == skip {
				t.Errorf("skip=%v: %v in %v", skip, f, rep.Added)
			}
		}
		// Running a package's install script is not testing it.
		if len(rep.Coverage.Opened) != 0 {
			t.Errorf("skip=%v: opened %v", skip, rep.Coverage.Opened)
		}
	}
}

func TestFailedInstallScriptsAreInconclusive(t *testing.T) {
	dir := t.TempDir()
	exec := `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
	for name, body := range map[string]string{
		"trace.txt":         exec,
		"trace-install.txt": exec + `1 unlink("/home/sandbox/.bashrc") = 0` + "\n",
		"meta.json":         `{"install_exit":1}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs, reason, err := LoadRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reason, "install scripts exit 1") || !slices.Contains(fs, facts.Fact{Type: facts.PersistenceWrite, Value: "$HOME/.bashrc", Phase: facts.PhaseInstall}) {
		t.Errorf("facts %v reason %q", fs, reason)
	}
}

// What the old version did while installing must not hide the same thing done by the tests.
func TestPhasesAreComparedSeparately(t *testing.T) {
	exec := func(prog string) string {
		return `1 execve("/usr/bin/` + prog + `", ["` + prog + `"], 0x1 /* 1 var */) = 0` + "\n"
	}
	load := func(install, test string) []facts.Fact {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "trace-install.txt"), []byte(exec(install)), 0o644)
		os.WriteFile(filepath.Join(dir, "trace.txt"), []byte(exec(test)), 0o644)
		fs, _, err := LoadRun(dir)
		if err != nil {
			t.Fatal(err)
		}
		return fs
	}
	old, new := load("id", "node"), load("id", "id")
	if !slices.Contains(new, facts.Fact{Type: facts.ProcessExec, Value: "id"}) || slices.Contains(old, facts.Fact{Type: facts.ProcessExec, Value: "id"}) {
		t.Errorf("old %v new %v", old, new)
	}
}

// A file one phase left in the home must not be counted for the other.
func TestHomeChangesBelongToOnePhase(t *testing.T) {
	dir := t.TempDir()
	exec := `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
	for name, body := range map[string]string{
		"trace.txt": exec, "trace-install.txt": exec,
		"home-changes.json": `{"paths":[".bashrc"]}`, "home-changes-install.json": `{"paths":[".profile"]}`,
	} {
		os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
	}
	fs, _, err := LoadRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	for f, want := range map[facts.Fact]bool{
		{Type: facts.PersistenceWrite, Value: "$HOME/.bashrc"}:                             true,
		{Type: facts.PersistenceWrite, Value: "$HOME/.bashrc", Phase: facts.PhaseInstall}:  false,
		{Type: facts.PersistenceWrite, Value: "$HOME/.profile"}:                            false,
		{Type: facts.PersistenceWrite, Value: "$HOME/.profile", Phase: facts.PhaseInstall}: true,
	} {
		if slices.Contains(fs, f) != want {
			t.Errorf("want %v present=%v in %v", f, want, fs)
		}
	}
}
