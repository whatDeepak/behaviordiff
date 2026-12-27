package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/check"
	"github.com/whatDeepak/behaviordiff/internal/facts"
)

func pnpmRoots(t *testing.T) []string {
	t.Helper()
	roots := filepath.SplitList(os.Getenv("BDIFF_PNPM_ROOTS"))
	if len(roots) == 0 {
		t.Skip("BDIFF_PNPM_ROOTS not set")
	}
	return roots
}

// report runs check and returns its exit code with what it wrote to report.json.
func report(t *testing.T, args ...string) (int, check.Report) {
	t.Helper()
	dir := t.TempDir()
	var out, errw bytes.Buffer
	code := run(append([]string{"check", "--runs", "1", "--out", dir}, args...), &out, &errw)
	var rep check.Report
	b, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("code %d: %v\n%s\n%s", code, err, out.String(), errw.String())
	}
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	return code, rep
}

func TestCheckPnpmFixtures(t *testing.T) {
	var want map[string][]facts.Fact
	b, err := os.ReadFile("../../fixtures/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for _, tool := range pnpmRoots(t) {
		for name, expected := range want {
			fx, _ := filepath.Abs("../../fixtures/" + name)
			code, rep := report(t, "--project", fx, "--subdir", "pnpm-new", "--tool-root", tool,
				"--base", filepath.Join(fx, "pnpm-old", "pnpm-lock.yaml"))
			for _, f := range expected {
				if !slices.ContainsFunc(rep.Added, func(a facts.Fact) bool { return a.Type == f.Type && a.Value == f.Value }) {
					t.Errorf("%s %s: %v not added: %v", tool, name, f, rep.Added)
				}
			}
			// Nothing but what was planted, apart from the lookups and addresses that come with it.
			for _, a := range rep.Added {
				if !slices.ContainsFunc(expected, func(f facts.Fact) bool { return a.Type == f.Type && a.Value == f.Value }) {
					t.Logf("%s %s: also added %v", tool, name, a)
				}
			}
			if code != 1 || rep.Inconclusive || len(rep.Coverage.Changed) != 1 {
				t.Errorf("%s %s: code %d, changed %v, reasons %v", tool, name, code, rep.Coverage.Changed, rep.Reasons)
			}
		}
	}
}

// The same lockfiles on both sides add nothing.
func TestCheckPnpmSameLockfile(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		fx, _ := filepath.Abs("../../fixtures/fx-exec")
		code, rep := report(t, "--project", fx, "--subdir", "pnpm-new", "--tool-root", tool,
			"--base", filepath.Join(fx, "pnpm-new", "pnpm-lock.yaml"))
		if code != 0 || len(rep.Added) != 0 || len(rep.Coverage.Changed) != 0 {
			t.Errorf("%s: code %d, added %v, changed %v", tool, code, rep.Added, rep.Coverage.Changed)
		}
	}
}

// One member moves to the planted version while the other stays, read from a base commit.
func TestCheckAPnpmWorkspaceAgainstABaseRef(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		fx, _ := filepath.Abs("../../fixtures/fx-workspace")
		sh(t, dir, `cp -r `+fx+`/tarballs . && cp -r `+fx+`/pnpm-old app
git init -q -b main . && git add . && git -c user.name=t -c user.email=t@t.invalid commit -qm old
cp -r `+fx+`/pnpm-new/. app/`)
		code, rep := report(t, "--project", dir, "--subdir", "app", "--base-ref", "main", "--tool-root", tool)
		if code != 1 || rep.Inconclusive || len(rep.Coverage.Opened) != 1 ||
			!slices.ContainsFunc(rep.Added, func(a facts.Fact) bool { return a.Type == facts.ProcessExec && a.Value == "id" }) {
			t.Errorf("%s: code %d, added %v, coverage %+v, reasons %v", tool, code, rep.Added, rep.Coverage, rep.Reasons)
		}
	}
}

// The workspace file, not package.json, can say which version is wanted: an override, or in pnpm 12
// a catalog of a local file, which pnpm 10 does not have. The old side needs the base's copy.
func TestCheckAPnpmBumpInTheWorkspaceFile(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		fx, _ := filepath.Abs("../../fixtures/fx-exec")
		pnpm := filepath.Join(tool, "node_modules", ".bin")
		version, err := exec.Command(filepath.Join(pnpm, "pnpm"), "--version").Output()
		if err != nil {
			t.Fatal(err)
		}
		kinds := map[string]string{"overrides": "file:pinned"}
		if !strings.HasPrefix(string(version), "10.") {
			kinds["catalog"] = "catalog:"
		}
		for kind, spec := range kinds {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if kind == "overrides" {
				spec = "file:../tarballs/fx-exec-1.0.0.tgz"
			}
			sh(t, dir, `cp -r `+fx+`/tarballs . && cp -r `+fx+`/pnpm-old app && cd app
export PATH=`+pnpm+`:$PATH
sed -i 's|"file:[^"]*"|"`+spec+`"|' package.json
lock() { printf '`+kind+`:\n  fx-exec: file:../tarballs/fx-exec-%s.0.0.tgz\n' "$1" > pnpm-workspace.yaml; pnpm install --lockfile-only --no-frozen-lockfile --ignore-scripts; }
lock 1
cd .. && git init -q -b main . && git add . && git -c user.name=t -c user.email=t@t.invalid commit -qm old && cd app
lock 2`)
			code, rep := report(t, "--project", dir, "--subdir", "app", "--base-ref", "main", "--tool-root", tool)
			if code != 1 || !slices.ContainsFunc(rep.Added, func(a facts.Fact) bool { return a.Type == facts.ProcessExec && a.Value == "id" }) {
				t.Errorf("%s %s: code %d, added %v, coverage %+v, reasons %v", tool, kind, code, rep.Added, rep.Coverage, rep.Reasons)
			}
		}
	}
}

func TestCheckRefusesMixedPnpmAndNpm(t *testing.T) {
	fx, _ := filepath.Abs("../../fixtures/fx-exec")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sh(t, dir, `cp `+fx+`/new/package.json `+fx+`/new/package-lock.json `+fx+`/pnpm-new/pnpm-lock.yaml .`)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--base", filepath.Join(fx, "old", "package-lock.json")}, "lockfiles of both"},
		{[]string{"--base", filepath.Join(fx, "old", "package-lock.json"), "--head", filepath.Join(dir, "pnpm-lock.yaml")}, "change of package manager"},
	} {
		var out, errw bytes.Buffer
		code := run(append([]string{"check", "--project", dir, "--out", t.TempDir()}, c.args...), &out, &errw)
		if code != check.ExitError || !strings.Contains(errw.String(), c.want) {
			t.Errorf("%v: code %d: %s", c.args, code, errw.String())
		}
	}
}

// doctor says which pnpm it found, and that one is missing only fails in a pnpm project.
func TestDoctorReportsPnpm(t *testing.T) {
	roots := filepath.SplitList(os.Getenv("BDIFF_PNPM_ROOTS"))
	if len(roots) == 0 {
		t.Skip("BDIFF_PNPM_ROOTS not set")
	}
	var out, errw bytes.Buffer
	for _, root := range roots {
		out.Reset()
		run([]string{"doctor", "--tool-root", root}, &out, &errw)
		if !strings.Contains(out.String(), "ok    pnpm ") {
			t.Errorf("%s:\n%s", root, out.String())
		}
	}
	empty := t.TempDir()
	was, _ := os.Getwd()
	os.Chdir(empty)
	defer os.Chdir(was)
	out.Reset()
	run([]string{"doctor", "--tool-root", empty}, &out, &errw)
	if !strings.Contains(out.String(), "--    pnpm ") {
		t.Errorf("elsewhere:\n%s", out.String())
	}
	os.WriteFile("pnpm-lock.yaml", nil, 0o644)
	out.Reset()
	run([]string{"doctor", "--tool-root", empty}, &out, &errw)
	if !strings.Contains(out.String(), "FAIL  pnpm ") {
		t.Errorf("in a pnpm project:\n%s", out.String())
	}
}
