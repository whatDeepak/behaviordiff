package facts

import (
	"slices"
	"strings"
	"testing"
)

func unresolved(t *testing.T, trace string) (got []string, fs []Fact) {
	t.Helper()
	ev, err := ParseTrace(strings.NewReader(trace))
	if err != nil {
		t.Fatal(err)
	}
	fs = Extract(ev, Options{Home: "/home/sandbox", Work: "/work",
		Unresolved: func(call, path string) { got = append(got, call+" "+path) }})
	return got, fs
}

func TestExtractReportsRelativePathsItCannotResolve(t *testing.T) {
	got, _ := unresolved(t, `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0
1 unlink("a") = 0
1 openat(7, "b", O_RDONLY) = -1 ENOENT (No such file or directory)
1 rename("c", "/work/d") = 0
1 symlink("e", "f") = 0
1 unlinkat(9, "bad", 0) = -1 EBADF (Bad file descriptor)
1 openat(3, "notdir", O_RDONLY) = -1 ENOTDIR (Not a directory)
1 unlink("") = -1 ENOENT (No such file or directory)
`)
	want := []string{"unlink a", "openat b", "rename c", "symlink f"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestExtractIgnoresSandboxSetupPaths(t *testing.T) {
	got, _ := unresolved(t, `1 execve("/usr/bin/bwrap", ["bwrap"], 0x1 /* 1 var */) = 0
1 unlink("oldroot") = 0
2 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0
`)
	if len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

// After a thread's execve its number is free, and a later process can get it.
func TestThreadNumberIsReleasedByExec(t *testing.T) {
	_, fs := unresolved(t, `100 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0
100 chdir("/work") = 0
100 clone(child_stack=NULL, flags=CLONE_VM|CLONE_SIGHAND|CLONE_THREAD) = 7 /* 101 in strace's PID NS */
101 execve("/usr/bin/true", ["true"], 0x1 /* 0 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>) = 0
100 chdir("/home/sandbox") = 0
100 vfork( <unfinished ...>
101 unlink(".bashrc") = 0
101 +++ exited with 0 +++
100 <... vfork resumed>) = 6
`)
	if !slices.Contains(fs, Fact{Type: PersistenceWrite, Value: "$HOME/.bashrc"}) {
		t.Errorf("facts %v", fs)
	}
}
