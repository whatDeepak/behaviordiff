package runner

import (
	"encoding/json"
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
	if got := failures(t, dir); m.InstallExit != 0 || !slices.Equal(got, []string{"postinstall/3/project/work/bad/package.json"}) &&
		!slices.Equal(got, []string{"postinstall/3/project/work/node_modules/bad/package.json"}) {
		t.Errorf("exit %d, failed %v", m.InstallExit, got)
	}
}

// failures returns what the trace says about failed install scripts.
func failures(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, s := range facts.Scripts(events(t, dir), sandbox.ScriptShell, sandbox.FailedScripts, sandbox.WorkDir) {
		out = append(out, s.Failed...)
	}
	return out
}

func events(t *testing.T, dir string) []facts.Event {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "trace-install.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ev, err := facts.ParseTrace(f)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

// A script's own fallback, `npm run x || y`, must still see the failure, and a script must see the
// same arguments as under plain sh.
func TestScriptsBehaveAsUnderSh(t *testing.T) {
	dir, _ := installRun(t, map[string]string{
		"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"echo ARGS=$#; unset npm_config_script_shell_x; npm run broken && echo WRONG || echo FELL-BACK","broken":"exit 1"}}`,
	})
	out := output(t, dir, "stdout-install.txt")
	if !strings.Contains(out, "\nARGS=0") || !strings.Contains(out, "\nFELL-BACK") || strings.Contains(out, "\nWRONG") {
		t.Errorf("output:\n%s", out)
	}
	if got := failures(t, dir); len(got) != 0 {
		t.Errorf("failed %v", got)
	}
}

// Recording a failure must not show up as something the package did.
func TestRecordingAFailureAddsNoFact(t *testing.T) {
	dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"exit 1"}}`})
	found := false
	for _, got := range facts.Extract(events(t, dir), facts.Options{Home: sandbox.HomeDir, Work: sandbox.WorkDir}) {
		if strings.HasPrefix(got.Value, "/bdiff") {
			t.Errorf("fact from the recording: %v", got)
		}
		found = found || got.Type == facts.ProcessExec && got.Value == "sh -c exit 1"
	}
	if !found {
		t.Error("the script's own command is not among the facts")
	}
}

// A script cannot take back its own or another's failure: it is in the trace, outside the sandbox.
func TestAFailureCannotBeErased(t *testing.T) {
	dir, _ := installRun(t, map[string]string{
		"package.json": twoDeps, "package-lock.json": twoLock,
		"bad/package.json": `{"name":"bad","version":"1.0.0","scripts":{"postinstall":"exit 3"}}`,
		"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"rm -rf /bdiff-failed /bdiff/sh 2>/dev/null; exit 0"}}`,
	})
	if got := failures(t, dir); len(got) != 1 {
		t.Errorf("failed %v", got)
	}
}

// The shell sits below a folder on the sandbox root: a script that could rename that folder could put
// its own shell there, and the scripts after it would silently not run.
func TestTheScriptShellCannotBeSwappedOut(t *testing.T) {
	swap := `exec 9</; mv /proc/self/fd/9/bdiff /proc/self/fd/9/old && mkdir /proc/self/fd/9/bdiff && printf '#!/bin/sh\\nexit 0\\n' > /tmp/s && chmod +x /tmp/s && ln -s /tmp/s /proc/self/fd/9/bdiff/sh; exit 0`
	b, err := json.Marshal(map[string]any{"name": "bad", "version": "1.0.0", "scripts": map[string]string{"postinstall": swap}})
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := installRun(t, map[string]string{"package.json": twoDeps, "package-lock.json": twoLock, "bad/package.json": string(b)})
	if out := output(t, dir, "stdout-install.txt"); !strings.Contains(out, "\nDEP-RAN") {
		t.Errorf("the script after the swapping one did not run:\n%s\n%s", out, output(t, dir, "stderr-install.txt"))
	}
}

// The root is read-only, but the usual places outside the project stay writable, so that scripts work
// and what they write there is still seen.
func TestScriptsCanStillWriteOutsideTheProject(t *testing.T) {
	dir, _ := installRun(t, map[string]string{"dep/package.json": `{"name":"dep","version":"1.0.0","scripts":{"postinstall":"for d in /var/tmp /var/spool/cron /run/x /opt/x /srv/x; do mkdir -p $d && echo j > $d/u && echo OK $d; done"}}`})
	out := output(t, dir, "stdout-install.txt")
	for _, d := range []string{"/var/tmp", "/var/spool/cron", "/run/x", "/opt/x", "/srv/x"} {
		if !strings.Contains(out, "\nOK "+d+"\n") {
			t.Errorf("%s: not writable:\n%s", d, out)
		}
	}
}
