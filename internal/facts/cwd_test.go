package facts

import (
	"reflect"
	"strings"
	"testing"
)

// The trace lines have the shape strace 6.8 prints with --decode-pids=pidns inside a pid namespace.

const (
	forkFlags   = "flags=CLONE_CHILD_CLEARTID|CLONE_CHILD_SETTID|SIGCHLD"
	threadFlags = "{flags=CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD}, 88"
)

func TestCwdIsFollowedAcrossProcesses(t *testing.T) {
	cases := []struct{ name, trace string }{
		{"child is known by its host pid", `100 chdir("/home/sandbox") = 0
100 clone(child_stack=NULL, ` + forkFlags + `) = 4 /* 200 in strace's PID NS */
200 unlink(".bashrc") = 0
`},
		{"grandchild", `100 chdir("/home/sandbox") = 0
100 clone(child_stack=NULL, ` + forkFlags + `) = 4 /* 200 in strace's PID NS */
200 clone(child_stack=NULL, ` + forkFlags + `) = 5 /* 300 in strace's PID NS */
300 unlink(".bashrc") = 0
`},
		{"thread shares the directory", `100 clone3(` + threadFlags + `) = 3 /* 101 in strace's PID NS */
100 chdir("/home/sandbox") = 0
101 unlink(".bashrc") = 0
`},
		{"chdir in a thread moves the process", `100 clone3(` + threadFlags + `) = 3 /* 101 in strace's PID NS */
101 chdir("/home/sandbox") = 0
100 unlink(".bashrc") = 0
`},
		{"vfork child runs before the call returns", `100 chdir("/home/sandbox") = 0
100 vfork( <unfinished ...>
200 unlink(".bashrc") = 0
100 <... vfork resumed>) = 6 /* 200 in strace's PID NS */
`},
		{"vfork child keeps its own chdir", `100 chdir("/work") = 0
100 vfork( <unfinished ...>
200 chdir("/home/sandbox") = 0
100 <... vfork resumed>) = 6 /* 200 in strace's PID NS */
200 unlink(".bashrc") = 0
`},
		{"child chdir does not move the parent", `100 chdir("/home/sandbox") = 0
100 clone(child_stack=NULL, ` + forkFlags + `) = 4 /* 200 in strace's PID NS */
200 chdir("/work") = 0
100 unlink(".bashrc") = 0
`},
		{"exec stops the sharing", `100 chdir("/home/sandbox") = 0
100 clone(child_stack=0x1, flags=CLONE_FS|SIGCHLD) = 4 /* 200 in strace's PID NS */
200 execve("/usr/bin/true", ["true"], 0x1 /* 0 vars */) = 0
200 chdir("/work") = 0
100 unlink(".bashrc") = 0
`},
		{"fchdir", `100 chdir("/work") = 0
100 fchdir(3</home/sandbox>) = 0
100 unlink(".bashrc") = 0
`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := extract(t, c.trace)
			if !has(got, PersistenceWrite, "$HOME/.bashrc") {
				t.Errorf("missing the write to $HOME/.bashrc: %v", got)
			}
		})
	}
}

func TestOpenedFollowsChildren(t *testing.T) {
	ev, err := ParseTrace(strings.NewReader(`100 chdir("/work") = 0
100 clone(child_stack=NULL, ` + forkFlags + `) = 4 /* 200 in strace's PID NS */
200 open("a.js", O_RDONLY) = 3</work/a.js>
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Opened(ev, "/work"); !reflect.DeepEqual(got, []string{"/work/a.js"}) {
		t.Errorf("got %q", got)
	}
}

// A thread that unshares its directory moves alone.
func TestUnshareSplitsTheDirectory(t *testing.T) {
	got := extract(t, `100 chdir("/home/sandbox") = 0
100 clone3(`+threadFlags+`) = 3 /* 101 in strace's PID NS */
101 unshare(CLONE_FS) = 0
101 chdir("/work") = 0
100 unlink(".bashrc") = 0
`)
	if !has(got, PersistenceWrite, "$HOME/.bashrc") {
		t.Errorf("missing the write to $HOME/.bashrc: %v", got)
	}
}

// strace cannot translate the pid of a child that is already gone, which happens when the parent
// ignores SIGCHLD. The child is then the process that appeared during the call.
func TestChildGoneBeforeTheForkReturns(t *testing.T) {
	got := extract(t, `100 chdir("/home/sandbox") = 0
100 vfork( <unfinished ...>
200 unlink(".bashrc") = 0
200 +++ exited with 0 +++
100 <... vfork resumed>)              = 4
100 vfork( <unfinished ...>
200 unlink(".profile") = 0
200 +++ exited with 0 +++
100 <... vfork resumed>)              = 5
`)
	if !has(got, PersistenceWrite, "$HOME/.bashrc") || !has(got, PersistenceWrite, "$HOME/.profile") {
		t.Errorf("missing writes under $HOME: %v", got)
	}
}

// Only a process that is really new can be taken for the child of a pending call.
func TestPairingTakesOnlyNewProcesses(t *testing.T) {
	cases := []struct{ name, trace string }{
		{"child already named by another fork", `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
200 vfork( <unfinished ...>
100 fork() = 3 /* 101 in strace's PID NS */
101 getpid() = 3
300 +++ exited with 0 +++
200 <... vfork resumed>) = 4
101 unlink(".bashrc") = 0
`},
		{"child named before the pending call started", `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
100 fork() = 3 /* 101 in strace's PID NS */
200 vfork( <unfinished ...>
101 getpid() = 3
300 +++ exited with 0 +++
200 <... vfork resumed>) = 4
101 unlink(".bashrc") = 0
`},
		{"child seen before its own fork returns", `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
200 vfork( <unfinished ...>
100 fork( <unfinished ...>
101 getpid() = 3
100 <... fork resumed>) = 3 /* 101 in strace's PID NS */
200 <... vfork resumed>) = 4
101 unlink(".bashrc") = 0
`},
		{"main thread after a superseding exec", `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
200 vfork( <unfinished ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>) = 0
300 +++ exited with 0 +++
200 <... vfork resumed>) = 4
100 unlink(".bashrc") = 0
`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := extract(t, c.trace)
			if !has(got, PersistenceWrite, "$HOME/.bashrc") {
				t.Errorf("missing the write to $HOME/.bashrc: %v", got)
			}
		})
	}
}
