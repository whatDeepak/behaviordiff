package facts

import (
	"reflect"
	"strings"
	"testing"
)

// When a thread other than the main one calls execve, strace 6.8 finishes the call under the main
// thread's pid.

func TestExecFromAThread(t *testing.T) {
	cases := []struct{ name, trace, want string }{
		{"pid changed", `101 execve("/usr/bin/id", ["id"], 0x1 /* 3 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>)             = 0
`, "id"},
		{"interrupted by other output", `101 execve("/usr/bin/whoami", ["whoami"], 0x1 /* 3 vars */ <unfinished ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>)             = 0
`, "whoami"},
		{"main thread was in a call", `100 wait4(7 /* 200 in strace's PID NS */,  <unfinished ...>
101 execve("/usr/bin/id", ["id"], 0x1 /* 3 vars */ <unfinished ...>
100 <... wait4 resumed> <unfinished ...>) = ?
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>)             = 0
`, "id"},
		{"execveat", `101 execveat(3</usr/bin>, "uname", ["x", "--version"], 0x1 /* 0 vars */, 0 <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execveat resumed>)           = 0
`, "uname --version"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantFacts(t, extract(t, c.trace), Fact{Type: ProcessExec, Value: c.want})
		})
	}
}

// The new program runs under the main thread's pid, in the directory the threads shared.
func TestExecFromAThreadKeepsTheDirectory(t *testing.T) {
	ev, err := ParseTrace(strings.NewReader(`100 chdir("/work") = 0
100 clone3({flags=CLONE_VM|CLONE_FS|CLONE_THREAD}, 88) = 3 /* 101 in strace's PID NS */
101 chdir("/home/sandbox") = 0
101 execve("/work/tool", ["tool"], 0x1 /* 3 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>)             = 0
100 unlink(".zshrc") = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Extract(ev, opt); !has(got, PersistenceWrite, "$HOME/.zshrc") || !has(got, ProcessExec, "tool") {
		t.Errorf("got %v", got)
	}
	if got := Opened(ev, "/work"); !reflect.DeepEqual(got, []string{"/work/tool"}) {
		t.Errorf("opened %q", got)
	}
}

// A thread that left the shared directory takes its own one to the program it executes.
func TestExecFromAnUnsharedThreadKeepsItsDirectory(t *testing.T) {
	got := extract(t, `100 chdir("/work") = 0
100 clone3({flags=CLONE_VM|CLONE_FS|CLONE_THREAD}, 88) = 3 /* 101 in strace's PID NS */
101 unshare(CLONE_FS) = 0
101 chdir("/home/sandbox") = 0
101 execve("/usr/bin/tool", ["tool"], 0x1 /* 3 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>)             = 0
100 unlink(".zshrc") = 0
`)
	if !has(got, PersistenceWrite, "$HOME/.zshrc") {
		t.Errorf("missing the write to $HOME/.zshrc: %v", got)
	}
}

// The main thread's own call started the thread that execs, and never returns.
func TestExecFromAThreadStillBeingCreated(t *testing.T) {
	ev, err := ParseTrace(strings.NewReader(`100 chdir("/home/sandbox") = 0
100 clone(child_stack=NULL, flags=CLONE_VM|CLONE_FS|CLONE_SIGHAND|CLONE_THREAD|CLONE_VFORK <unfinished ...>
101 execve("/usr/bin/true", ["true"], 0x1 /* 3 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>) = 0
100 unlink(".bashrc") = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Extract(ev, opt); !has(got, PersistenceWrite, "$HOME/.bashrc") {
		t.Errorf("missing the write to $HOME/.bashrc: %v", got)
	}
}

// Another thread execs while the main thread is starting a process: that child lives on.
func TestChildOfACallCutOffByExecKeepsTheDirectory(t *testing.T) {
	got := extract(t, `100 chdir("/home/sandbox") = 0
100 clone3({flags=CLONE_VM|CLONE_FS|CLONE_THREAD}, 88) = 3 /* 101 in strace's PID NS */
100 vfork( <unfinished ...>
200 getpid() = 4
101 execve("/usr/bin/true", ["true"], 0x1 /* 3 vars */ <pid changed to 100 ...>
100 +++ superseded by execve in pid 101 +++
100 <... execve resumed>) = 0
200 unlink(".bashrc") = 0
`)
	if !has(got, PersistenceWrite, "$HOME/.bashrc") {
		t.Errorf("missing the write to $HOME/.bashrc: %v", got)
	}
}
