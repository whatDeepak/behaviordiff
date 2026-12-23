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

	"behaviordiff/internal/facts"
	"behaviordiff/internal/sandbox"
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
	if _, err := Run(context.Background(), Options{ProjectRoot: root, OutDir: out, ToolRoot: tool, TestCmd: cmd}); err != nil {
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
	return all.String(), facts.Extract(ev, facts.Options{Home: sandbox.HomeDir, Work: sandbox.WorkDir, Unresolved: unresolved})
}

// A mount made in a namespace of the package's own would give the fake home a name under /work.
func TestHomeCannotBeRemountedUnderWork(t *testing.T) {
	out, got := sandboxed(t, nil, "unshare", "-Urm", "sh", "-c",
		`mkdir -p /work/a /work/h && mount --bind "$HOME/.aws" /work/a && mount --bind "$HOME" /work/h &&
		cat /work/a/credentials >/dev/null && echo x >> /work/h/.bashrc && echo REMOUNTED`)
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
	wantHomeAccess(t, `ln -s "$HOME" /work/h && cat /work/h/.aws/credentials >/dev/null && echo x >> /work/h/.bashrc`)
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

// Writing to .bashrc by a name the trace cannot place must at least be reported as unplaced.
func TestRenameOntoHomeByAnotherNameIsNotSilent(t *testing.T) {
	for name, script := range map[string]string{
		"descriptor":   `exec 3<"$HOME" && mv "$HOME/x" /proc/self/fd/3/.bashrc`,
		"link to proc": `ln -s /proc /work/p && mv "$HOME/x" "/work/p/self/root$HOME/.bashrc"`,
		"chained link": `ln -s /tmp /work/t && ln -s t/.. /work/r && mv "$HOME/x" "/work/r$HOME/.bashrc"`,
		"chdir":        `exec 3<"$HOME" && cd /proc/self/fd/3 && mv "$HOME/x" .bashrc`,
	} {
		t.Run(name, func(t *testing.T) {
			var unplaced []string
			out, got := sandboxed(t, func(_, path string) { unplaced = append(unplaced, path) },
				"sh", "-c", `echo x > "$HOME/x" && `+script+" && echo DONE")
			if !strings.Contains(out, "DONE") {
				t.Fatalf("the command did not run:\n%s", out)
			}
			if len(unplaced) == 0 && !slices.Contains(got, facts.Fact{Type: facts.PersistenceWrite, Value: "$HOME/.bashrc"}) {
				t.Errorf("silent: %v", got)
			}
		})
	}
}
