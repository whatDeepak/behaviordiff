package runner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

const twoDeps = `{"name":"p","version":"1.0.0","dependencies":{"bad":"file:bad","dep":"file:dep"}}`

const twoLock = `{"name":"p","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"p","version":"1.0.0","dependencies":{"bad":"file:bad","dep":"file:dep"}},"bad":{"version":"1.0.0","hasInstallScript":true},"dep":{"version":"1.0.0","hasInstallScript":true},"node_modules/bad":{"resolved":"bad","link":true},"node_modules/dep":{"resolved":"dep","link":true}}}`

// A script that fails, as one needing the network does, must not stop the scripts after it.
func TestOneFailedInstallScriptDoesNotHideTheOthers(t *testing.T) {
	dir, m := installRun(t, map[string]string{
		"package.json": twoDeps, "package-lock.json": twoLock,
		"bad/package.json": `{"name":"bad","version":"1.0.0","scripts":{"postinstall":"exit 3"}}`,
	})
	if out := output(t, dir, "stdout-install.txt"); !strings.Contains(out, "\nDEP-RAN") {
		t.Errorf("the script after the failing one did not run:\n%s", out)
	}
	if m.InstallExit != 0 || len(m.InstallFailed) != 1 {
		t.Fatalf("exit %d, failed %v", m.InstallExit, m.InstallFailed)
	}
	if f := m.InstallFailed[0]; !slices.Contains([]string{"bad", "node_modules/bad"}, f.Package) || f.Event != "postinstall" || f.Exit != 3 {
		t.Errorf("failure %+v", f)
	}
}

// A script's own fallback, `npm run x || y`, must still see the failure.
func TestNestedScriptsStillFail(t *testing.T) {
	dir, m := installRun(t, map[string]string{
		"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"npm run broken && echo WRONG || echo FELL-BACK","broken":"exit 1"}}`,
	})
	out := output(t, dir, "stdout-install.txt")
	if !strings.Contains(out, "\nFELL-BACK") || strings.Contains(out, "\nWRONG") {
		t.Errorf("output:\n%s", out)
	}
	if len(m.InstallFailed) != 0 {
		t.Errorf("failed %v", m.InstallFailed)
	}
}

// Recording a failure must not show up as something the package did.
func TestRecordingAFailureAddsNoFact(t *testing.T) {
	dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"exit 1"}}`})
	f, err := os.Open(filepath.Join(dir, "trace-install.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	events, err := facts.ParseTrace(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range facts.Extract(events, facts.Options{Home: sandbox.HomeDir, Work: sandbox.WorkDir}) {
		if strings.HasPrefix(got.Value, "/bdiff-log") {
			t.Errorf("fact from the recording: %v", got)
		}
		if got.Type == facts.ProcessExec && got.Value == "sh -c exit 1" {
			return
		}
	}
	t.Error("the script's own command is not among the facts")
}

// The scripts can write the record, so a link or junk in its place must not be followed or believed.
func TestAnUntrustedFailureRecord(t *testing.T) {
	d := t.TempDir()
	link, junk := filepath.Join(d, "link"), filepath.Join(d, "junk")
	if err := os.Symlink("/dev/zero", link); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(junk, []byte("nonsense\n"), 0o644)
	for _, name := range []string{link, junk} {
		if _, ok := readFailures(name, ""); ok {
			t.Errorf("%s was trusted", name)
		}
	}
}
