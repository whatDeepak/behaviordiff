package facts

import (
	"strings"
	"testing"
)

// A silent child (101) and a second pending call (200's) must not steer a guess over what strace said.
func silentChildTrace(call200, later string) string {
	return `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
100 vfork( <unfinished ...>
200 ` + call200 + ` <unfinished ...>
101 getpid() = 3
201 exit_group(0) = ?
201 +++ exited with 0 +++
200 <... ` + strings.SplitN(call200, "(", 2)[0] + ` resumed>) = 5
100 <... vfork resumed>) = 4 /* 101 in strace's PID NS */
` + later
}

func TestAGuessNeverOverridesANamedChild(t *testing.T) {
	got := extract(t, silentChildTrace(`vfork(`, `101 unlink(".bashrc") = 0
`))
	if !has(got, PersistenceWrite, "$HOME/.bashrc") {
		t.Errorf("missing the write to $HOME/.bashrc: %v", got)
	}
}

func TestAGuessedChildNeverSharesADirectory(t *testing.T) {
	got := extract(t, silentChildTrace(`clone(flags=CLONE_VFORK|CLONE_THREAD|CLONE_FS`, `200 chdir("/home/sandbox") = 0
101 chdir("/work") = 0
200 unlink(".profile") = 0
`))
	if !has(got, PersistenceWrite, "$HOME/.profile") {
		t.Errorf("missing the write to $HOME/.profile: %v", got)
	}
}

func TestAmbiguousPairingIsReported(t *testing.T) {
	cases := []struct {
		name, trace string
		want        bool
	}{
		{"two untranslated calls pending", `100 vfork( <unfinished ...>
200 vfork( <unfinished ...>
300 unlink("a") = 0
100 <... vfork resumed>) = 4
200 <... vfork resumed>) = 5
`, true},
		{"one untranslated call pending", `100 vfork( <unfinished ...>
300 unlink("a") = 0
100 <... vfork resumed>) = 4
`, false},
		{"the other pending call was translated", `100 vfork( <unfinished ...>
200 vfork( <unfinished ...>
300 unlink("a") = 0
101 unlink("a") = 0
100 <... vfork resumed>) = 4 /* 101 in strace's PID NS */
200 <... vfork resumed>) = 5
`, false},
		{"a guessed child that would share the directory", `100 clone(flags=CLONE_VFORK|CLONE_THREAD|CLONE_FS <unfinished ...>
300 unlink("a") = 0
100 <... clone resumed>) = 4
`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := ParseTrace(strings.NewReader(c.trace))
			if err != nil {
				t.Fatal(err)
			}
			if got := Ambiguous(ev); got != c.want {
				t.Errorf("Ambiguous = %v", got)
			}
		})
	}
}

// That strace named a pid says nothing about a later process that reuses the number.
func TestNamingEndsWhenThePidExits(t *testing.T) {
	got := extract(t, `100 chdir("/home/sandbox") = 0
200 chdir("/work") = 0
200 vfork( <unfinished ...>
300 getpid() = 3
200 <... vfork resumed>) = 3 /* 300 in strace's PID NS */
300 +++ exited with 0 +++
100 vfork( <unfinished ...>
300 unlink(".bashrc") = 0
300 +++ exited with 0 +++
100 <... vfork resumed>) = 4
`)
	if !has(got, PersistenceWrite, "$HOME/.bashrc") {
		t.Errorf("missing the write to $HOME/.bashrc: %v", got)
	}
}

// A child can be gone before its parent's call returns and still be named by it.
func TestANamedChildThatAlreadyExitedIsNotGuessed(t *testing.T) {
	ev, err := ParseTrace(strings.NewReader(`100 vfork( <unfinished ...>
200 vfork( <unfinished ...>
300 +++ exited with 0 +++
200 <... vfork resumed>) = 5 /* 300 in strace's PID NS */
100 <... vfork resumed>) = 4
`))
	if err != nil {
		t.Fatal(err)
	}
	if Ambiguous(ev) {
		t.Error("the child was named, nothing is ambiguous")
	}
}
