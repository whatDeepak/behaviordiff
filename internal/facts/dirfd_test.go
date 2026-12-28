package facts

import (
	"reflect"
	"strings"
	"testing"
)

// The trace lines below have the shape strace 6.8 prints with -y, including how it escapes paths
// inside <...>: < and > become \74 and \76, while quotes, spaces and ") = 0" are not hidden.

func wantFacts(t *testing.T, got []Fact, want ...Fact) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for _, w := range want {
		if !has(got, w.Type, w.Value) {
			t.Errorf("missing %v in %v", w, got)
		}
	}
}

func TestDirfdPathsResolveAgainstTheDescriptor(t *testing.T) {
	cases := []struct {
		name, line string
		want       []Fact
	}{
		{"openat write", `openat(3</home/sandbox>, ".bashrc", O_WRONLY|O_CREAT|O_CLOEXEC, 0600) = 4</home/sandbox/.bashrc>`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.bashrc"}}},
		{"openat read", `openat(3</home/sandbox>, ".ssh/id_rsa", O_RDONLY|O_CLOEXEC) = 4</home/sandbox/.ssh/id_rsa>`,
			[]Fact{{Type: FileReadSensitive, Value: "$HOME/.ssh/id_rsa"}}},
		{"openat2", `openat2(3</home/sandbox>, ".profile", {flags=O_WRONLY|O_CREAT, mode=0600, resolve=0}, 24) = 4</home/sandbox/.profile>`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.profile"}}},
		{"unlinkat", `unlinkat(3</home/sandbox>, ".zshrc", 0) = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.zshrc"}}},
		{"renameat", `renameat(5</tmp/x>, "a", 3</home/sandbox>, ".bashrc") = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.bashrc"}, {Type: FileWriteOutside, Value: "/tmp/x/a"}}},
		{"renameat2", `renameat2(AT_FDCWD</work>, "a", 3</home/sandbox>, ".profile", RENAME_NOREPLACE) = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.profile"}}},
		{"linkat", `linkat(5</tmp/x>, "a", 3</home/sandbox>, ".bashrc", 0) = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.bashrc"}, {Type: FileWriteOutside, Value: "/tmp/x/a"}}},
		{"linkat by descriptor", `linkat(5</home/sandbox/.bashrc>, "", AT_FDCWD</work>, "copy", AT_EMPTY_PATH) = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.bashrc"}}},
		// A relative symlink target is relative to the directory that holds the link.
		{"symlinkat", `symlinkat(".profile", 3</home/sandbox>, "soft") = 0`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.profile"}, {Type: FileWriteOutside, Value: "$HOME/soft"}}},
		{"symlink inside work", `symlink("../pkg/cli.js", "/work/node_modules/.bin/cli") = 0`, nil},
		{"failed call still counts", `openat(3</home/sandbox>, ".aws/credentials", O_RDONLY) = -1 ENOENT (No such file or directory)`,
			[]Fact{{Type: FileReadSensitive, Value: "$HOME/.aws/credentials"}}},
		{"deleted directory", `openat(5</home/sandbox/gone>(deleted), "f", O_WRONLY|O_CREAT, 0666) = -1 ENOENT (No such file or directory)`,
			[]Fact{{Type: FileWriteOutside, Value: "$HOME/gone/f"}}},
		{"AT_FDCWD annotation", `openat(AT_FDCWD</home/sandbox>, ".bashrc", O_WRONLY|O_APPEND) = 4</home/sandbox/.bashrc>`,
			[]Fact{{Type: PersistenceWrite, Value: "$HOME/.bashrc"}}},
		{"bad descriptor is not the working directory", `openat(999, ".bashrc", O_WRONLY) = -1 EBADF (Bad file descriptor)`, nil},
		{"absolute path ignores the descriptor", `openat(3</home/sandbox>, "/work/out", O_WRONLY|O_CREAT, 0666) = 4</work/out>`, nil},
		// Directory names that try to confuse the parser.
		{"quote in directory", `openat(5</home/sandbox/q\"uote>, "f", O_WRONLY|O_CREAT, 0600) = 7</home/sandbox/q\"uote/f>`,
			[]Fact{{Type: FileWriteOutside, Value: `$HOME/q"uote/f`}}},
		{"quotes and commas in directory", `openat(5</home/sandbox/x\", \"y>, "f", O_WRONLY|O_CREAT, 0600) = 7</home/sandbox/x\", \"y/f>`,
			[]Fact{{Type: FileWriteOutside, Value: `$HOME/x", "y/f`}}},
		{"angle bracket in directory", `openat(5</home/sandbox/gt\76x>, "f", O_WRONLY|O_CREAT, 0600) = 7</home/sandbox/gt\76x/f>`,
			[]Fact{{Type: FileWriteOutside, Value: `$HOME/gt>x/f`}}},
		{"result look-alike in directory", `openat(5</home/sandbox/a) = 0>, "f", O_WRONLY|O_CREAT, 0600) = 7</home/sandbox/a) = 0/f>`,
			[]Fact{{Type: FileWriteOutside, Value: `$HOME/a) = 0/f`}}},
		{"flag name in directory", `openat(5</home/sandbox/.ssh/O_CREAT>, "k", O_RDONLY) = 7</home/sandbox/.ssh/O_CREAT/k>`,
			[]Fact{{Type: FileReadSensitive, Value: "$HOME/.ssh/O_CREAT/k"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantFacts(t, extract(t, "7 "+c.line+"\n"), c.want...)
		})
	}
}

// execveat names the program by its path, not by argv[0], which the caller chooses.
func TestExecveatNamesTheProgram(t *testing.T) {
	wantFacts(t, extract(t, `1 execveat(8</usr/bin>, "id", ["fake0", "-u"], 0x1 /* 0 vars */, 0) = 0
2 execveat(10</usr/bin/curl>, "", ["fake0", "-s"], 0x1 /* 0 vars */, AT_EMPTY_PATH) = 0
`), Fact{Type: ProcessExec, Value: "id -u"}, Fact{Type: ProcessExec, Value: "curl -s"})
}

func TestOpenedResolvesDescriptorPaths(t *testing.T) {
	ev, err := ParseTrace(strings.NewReader(`2 openat(5</work/node_modules/x>, "a.js", O_RDONLY) = 8</work/node_modules/x/a.js>
2 openat(AT_FDCWD</work>, "b.js", O_RDONLY) = 9</work/b.js>
2 openat(5</work/O_DIRECTORY>, "c.js", O_RDONLY) = 9</work/O_DIRECTORY/c.js>
2 execveat(10</work/tool>, "", ["t"], 0x1 /* 0 vars */, AT_EMPTY_PATH) = 0
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/work/O_DIRECTORY/c.js", "/work/b.js", "/work/node_modules/x/a.js", "/work/tool"}
	if got := Opened(ev, "/work"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}
