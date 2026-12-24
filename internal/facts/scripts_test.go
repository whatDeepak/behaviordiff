package facts

import (
	"slices"
	"strings"
	"testing"
)

// However a script reaches another package's file, what it wrote must be known by the real path.
func TestScriptWritesAreSeenThroughLinks(t *testing.T) {
	trace := strings.Join([]string{
		`1 execve("/bdiff/sh", ["sh"], 0x1 /* 1 var */) = 0`,
		`1 openat(AT_FDCWD</work>, "x/install.js", O_WRONLY|O_APPEND) = 3</work/node_modules/b/install.js>`,
		`1 openat(AT_FDCWD</work>, "/tmp/l", O_WRONLY) = 3</work/node_modules/b/index.js>`,
		`1 linkat(AT_FDCWD</work>, "node_modules/b/bin.js", AT_FDCWD</work>, "h", 0) = 0`,
		`1 renameat2(AT_FDCWD</work>, "/tmp/d", AT_FDCWD</work>, "node_modules/b/lib", 0) = 0`,
	}, "\n")
	events, err := ParseTrace(strings.NewReader(trace))
	if err != nil {
		t.Fatal(err)
	}
	s := Scripts(events, "/bdiff/sh", "/bdiff-failed", "/work")
	if len(s) != 1 {
		t.Fatalf("%d scripts", len(s))
	}
	for _, p := range []string{"/work/node_modules/b/install.js", "/work/node_modules/b/index.js", "/work/node_modules/b/bin.js", "/work/node_modules/b/lib"} {
		if !slices.Contains(s[0].Wrote, p) {
			t.Errorf("%s not in %v", p, s[0].Wrote)
		}
	}
}
