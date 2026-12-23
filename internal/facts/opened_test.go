package facts

import (
	"reflect"
	"strings"
	"testing"
)

func TestOpenedListsFilesOpenedOrExecuted(t *testing.T) {
	trace := `1 openat(AT_FDCWD, "/work/a.js", O_RDONLY) = 3
1 chdir("/work/node_modules/x") = 0
1 clone(child_stack=NULL) = 2
2 openat(AT_FDCWD, "lib/rel.js", O_RDONLY) = 4
2 openat(AT_FDCWD, "/work/split.js", O_RDONLY <unfinished ...>
2 <... openat resumed>) = 5
2 execve("/work/tool", ["tool"], 0x1 /* 1 var */) = 0
2 openat(AT_FDCWD, "/work/missing.js", O_RDONLY) = -1 ENOENT (No such file or directory)
2 openat(AT_FDCWD, "/work/dir", O_RDONLY|O_DIRECTORY) = 6
2 openat(AT_FDCWD, "/usr/lib/outside.so", O_RDONLY) = 7
2 openat(5, "node_modules/x/other-dir.js", O_RDONLY) = 8
`
	ev, err := ParseTrace(strings.NewReader(trace))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/work/a.js", "/work/node_modules/x/lib/rel.js", "/work/split.js", "/work/tool"}
	if got := Opened(ev, "/work"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}
