package runner

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// TestProbeIoUring is not a test on its own: TestIoUringSetupIsRefused runs it inside the sandbox.
func TestProbeIoUring(t *testing.T) {
	if flag.Arg(0) != "probe" {
		t.Skip("run by TestIoUringSetupIsRefused")
	}
	var params [120]byte
	_, _, errno := syscall.Syscall(425, 1, uintptr(unsafe.Pointer(&params)), 0)
	t.Logf("io_uring_setup errno=%d", int(errno))
}

func sandboxed(t *testing.T, unresolved func(call, path string), cmd ...string) (string, []facts.Fact) {
	t.Helper()
	return sandboxedFiles(t, nil, unresolved, cmd...)
}

// sandboxedFiles runs cmd as the test command of an empty project and returns its output and facts.
func sandboxedFiles(t *testing.T, files map[string]string, unresolved func(call, path string), cmd ...string) (string, []facts.Fact) {
	t.Helper()
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	root, out := t.TempDir(), t.TempDir()
	write := func(name, body string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"name":"p","version":"1.0.0","private":true}`, 0o644)
	write("package-lock.json", `{"name":"p","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"p","version":"1.0.0"}}}`, 0o644)
	for name, body := range files {
		write(name, body, 0o755)
	}
	if _, err := Run(context.Background(), Options{ProjectRoot: root, OutDir: out, ToolRoot: tool, TestCmd: cmd, SkipInstallScripts: true}); err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range []string{"stdout.txt", "stderr.txt"} {
		b, err := os.ReadFile(filepath.Join(out, f))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	f, err := os.Open(filepath.Join(out, "trace.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ev, err := facts.ParseTrace(f)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := ReadHomeChanges(out)
	if err != nil {
		t.Fatal(err)
	}
	var written []string
	for _, p := range changes.Paths {
		written = append(written, sandbox.HomeDir+"/"+p)
	}
	return all.String(), facts.Extract(ev, facts.Options{Written: written, Home: sandbox.HomeDir, Work: sandbox.WorkDir, Unresolved: unresolved})
}

// A mount made in a namespace of the package's own would give the fake home a name under /work.
func TestHomeCannotBeRemountedUnderWork(t *testing.T) {
	out, got := sandboxed(t, nil, "unshare", "-Urm", "sh", "-c",
		`mkdir -p /project/work/a /project/work/h && mount --bind "$HOME/.aws" /project/work/a && mount --bind "$HOME" /project/work/h &&
		cat /project/work/a/credentials >/dev/null && echo x >> /project/work/h/.bashrc && echo REMOUNTED`)
	if strings.Contains(out, "REMOUNTED") {
		t.Errorf("the fake home was remounted; facts: %v\n%s", got, out)
	}
}

func TestIoUringSetupIsRefused(t *testing.T) {
	self, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer self.Close()
	bin, err := io.ReadAll(self)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := sandboxedFiles(t, map[string]string{"probe": string(bin)}, nil, "./probe", "-test.run", "^TestProbeIoUring$", "-test.v", "probe")
	if !strings.Contains(out, "io_uring_setup errno=38") { // ENOSYS
		t.Errorf("io_uring is available:\n%s", out)
	}
}

// wantHomeAccess checks that reading the fake credentials and writing .bashrc both show, however
// the command named them.
func wantHomeAccess(t *testing.T, script string) {
	t.Helper()
	out, got := sandboxed(t, nil, "sh", "-c", script+" && echo DONE")
	if !strings.Contains(out, "DONE") {
		t.Fatalf("the command did not run:\n%s", out)
	}
	for _, f := range []facts.Fact{{Type: facts.FileReadSensitive, Value: "$HOME/.aws/credentials"}, {Type: facts.PersistenceWrite, Value: "$HOME/.bashrc"}} {
		if !slices.Contains(got, f) {
			t.Errorf("missing %v in %v", f, got)
		}
	}
}

func TestHomeReachedThroughProcRootIsSeen(t *testing.T) {
	wantHomeAccess(t, `cat "/proc/self/root$HOME/.aws/credentials" >/dev/null && echo x >> "/proc/self/root$HOME/.bashrc"`)
}

func TestHomeReachedThroughASymlinkIsSeen(t *testing.T) {
	wantHomeAccess(t, `ln -s "$HOME" /project/work/h && cat /project/work/h/.aws/credentials >/dev/null && echo x >> /project/work/h/.bashrc`)
}

// strace does not follow a child cloned with CLONE_UNTRACED (0x00800000), so it must not start.
func TestUntracedChildIsRefused(t *testing.T) {
	out, _ := sandboxed(t, nil, "python3", "-c", `
import ctypes, os, platform
nr = {"x86_64": 56, "aarch64": 220}[platform.machine()]
libc = ctypes.CDLL(None, use_errno=True)
pid = libc.syscall(nr, 0x00800000 | 17, 0, 0, 0, 0)
if pid == 0:
    os._exit(0)
print("REFUSED", ctypes.get_errno()) if pid < 0 else print("STARTED")
`)
	if !strings.Contains(out, "REFUSED 1") { // EPERM
		t.Errorf("an untraced child started:\n%s", out)
	}
}

// However .bashrc or .profile is named, a change to it that lasts must be recorded.
func TestChangesToHomeAreSeenByAnyName(t *testing.T) {
	for name, c := range map[string]struct{ script, file string }{
		"descriptor":        {`exec 3<"$HOME" && mv "$HOME/x" /proc/self/fd/3/.bashrc`, ".bashrc"},
		"link to proc":      {`ln -s /proc /project/work/p && mv "$HOME/x" "/project/work/p/self/root$HOME/.bashrc"`, ".bashrc"},
		"chained link":      {`ln -s /tmp /project/work/t && ln -s t/.. /project/work/r && mv "$HOME/x" "/project/work/r$HOME/.bashrc"`, ".bashrc"},
		"dotdot after link": {`ln -s /tmp /project/work/t && mv "$HOME/x" "/project/work/t/../home/sandbox/.bashrc"`, ".bashrc"},
		"dotdot after fd":   {`mkdir -p "$HOME/.config" && exec 3<"$HOME/.config" && mv "$HOME/x" /proc/self/fd/3/../.bashrc`, ".bashrc"},
		"dev stdin":         {`exec 0<"$HOME" && mv "$HOME/x" /dev/stdin/.bashrc`, ".bashrc"},
		"truncate":          {`exec 3<"$HOME/.profile" && python3 -c 'import os; os.truncate("/proc/self/fd/3", 0)'`, ".profile"},
	} {
		t.Run(name, func(t *testing.T) {
			out, got := sandboxed(t, nil, "sh", "-c", `echo x > "$HOME/x" && `+c.script+` && echo DONE`)
			if !strings.Contains(out, "DONE") {
				t.Fatalf("the command did not run:\n%s", out)
			}
			if !slices.Contains(got, facts.Fact{Type: facts.PersistenceWrite, Value: "$HOME/" + c.file}) {
				t.Errorf("the change to %s is missing: %v", c.file, got)
			}
		})
	}
}
