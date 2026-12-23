package facts

import (
	"slices"
	"strings"
	"testing"
)

func extracted(t *testing.T, trace string) []Fact {
	t.Helper()
	ev, err := ParseTrace(strings.NewReader(trace))
	if err != nil {
		t.Fatal(err)
	}
	return Extract(ev, Options{Home: "/home/sandbox", Work: "/work"})
}

func TestOpensAreClassifiedByTheFileReached(t *testing.T) {
	got := extracted(t, `1 openat(AT_FDCWD</work>, "h/.aws/credentials", O_RDONLY) = 3</home/sandbox/.aws/credentials>
1 openat(AT_FDCWD</work>, "h/.bash\76rc", O_WRONLY|O_CREAT, 0666) = 3</home/sandbox/.bash\76rc>
1 openat(AT_FDCWD</work>, "/home/sandbox/.profile", O_WRONLY) = 3</work/kept>
`)
	want := []Fact{
		{Type: FileReadSensitive, Value: "$HOME/.aws/credentials"},
		{Type: FileWriteOutside, Value: "$HOME/.bash>rc"}, // decoded from the trace
		{Type: PersistenceWrite, Value: "$HOME/.profile"},
	}
	for _, f := range want {
		if !slices.Contains(got, f) {
			t.Errorf("missing %v in %v", f, got)
		}
	}
}

func TestProcAliasesAreRewritten(t *testing.T) {
	got := extracted(t, `1 openat(AT_FDCWD</work>, "/proc/self/root/home/sandbox/.ssh/id_rsa", O_RDONLY) = -1 ENOENT (No such file or directory)
1 unlink("/proc/thread-self/root/home/sandbox/.bashrc") = 0
1 unlink("/proc/1/root/proc/self/root/home/sandbox/.profile") = 0
1 chdir("/proc/self/root/home/sandbox") = 0
1 unlink("/proc/self/cwd/.zshrc") = 0
`)
	for _, f := range []Fact{
		{Type: FileReadSensitive, Value: "$HOME/.ssh/id_rsa"},
		{Type: PersistenceWrite, Value: "$HOME/.bashrc"},
		{Type: PersistenceWrite, Value: "$HOME/.profile"},
		{Type: PersistenceWrite, Value: "$HOME/.zshrc"},
	} {
		if !slices.Contains(got, f) {
			t.Errorf("missing %v in %v", f, got)
		}
	}
}

// Writing to a standard stream writes the run's own output file, whose host path differs per run.
func TestWritesToStandardStreamsAreNotFacts(t *testing.T) {
	got := extracted(t, `1 openat(AT_FDCWD</work>, "/dev/stdout", O_WRONLY) = 3</srv/run1/stdout.txt>
1 openat(AT_FDCWD</work>, "/dev/stderr", O_WRONLY) = 3</srv/run1/stderr.txt>
1 openat(AT_FDCWD</work>, "/dev/fd/1", O_WRONLY) = 3</srv/run1/stdout.txt>
1 openat(AT_FDCWD</work>, "/proc/self/fd/2", O_WRONLY) = 3</srv/run1/stderr.txt>
`)
	if len(got) != 0 {
		t.Errorf("facts %v", got)
	}
}

// Reopening a descriptor is not a way to write a file unseen.
func TestReopeningADescriptorIsStillSeen(t *testing.T) {
	got := extracted(t, `1 openat(AT_FDCWD</work>, "/proc/self/fd/3", O_WRONLY) = 4</home/sandbox/.bashrc>
`)
	if !slices.Contains(got, Fact{Type: PersistenceWrite, Value: "$HOME/.bashrc"}) {
		t.Errorf("facts %v", got)
	}
}

func TestWritesToTheInstallPhaseStreamsAreNotFacts(t *testing.T) {
	got := extracted(t, `1 openat(AT_FDCWD</work>, "/dev/stdout", O_WRONLY) = 3</srv/run1/stdout-install.txt>
1 openat(AT_FDCWD</work>, "/proc/self/fd/2", O_WRONLY) = 3</srv/run1/stderr-install.txt>
`)
	if len(got) != 0 {
		t.Errorf("facts %v", got)
	}
}
