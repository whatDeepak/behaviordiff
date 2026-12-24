package check

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// sideRun is how one side's tests behave in the fake runner.
type sideRun struct {
	meta, out string
	files     []string // project files the tests open
}

// Tests that already failed before the update can still be compared, but only if they fail the same
// way after it: a new version that breaks the tests early must not look clean.
func TestTestsThatFailTheSameWayAreCompared(t *testing.T) {
	fails := sideRun{`{"exit_code":1}`, "  \x1b[32m12 passing\x1b[0m\n  2 failing\n", []string{"test/a.js", "test/b.js"}}
	with := func(f func(*sideRun)) sideRun {
		r := fails
		f(&r)
		return r
	}
	for _, c := range []struct {
		name     string
		old, new sideRun
		strict   bool
		compared bool
	}{
		{"same way", fails, fails, false, true},
		{"strict", fails, fails, true, false},
		{"only the new side fails", with(func(r *sideRun) { r.meta = `{}` }), fails, false, false},
		{"another exit code", fails, with(func(r *sideRun) { r.meta = `{"exit_code":2}` }), false, false},
		{"more failures", fails, with(func(r *sideRun) { r.out = "  2 passing\n  12 failing\n" }), false, false},
		{"stopped before a test file", fails, with(func(r *sideRun) { r.files = []string{"test/a.js"} }), false, false},
		{"timed out", with(func(r *sideRun) { r.meta = `{"exit_code":1,"timed_out":true}` }),
			with(func(r *sideRun) { r.meta = `{"exit_code":1,"timed_out":true}` }), false, false},
	} {
		o, _ := setup(t, 0)
		o.Strict = c.strict
		o.run = func(_ context.Context, ro runner.Options) (runner.Meta, error) {
			side := c.old
			if filepath.Base(filepath.Dir(ro.OutDir)) == "new" {
				side = c.new
			}
			trace := `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
			for _, f := range append([]string{"node_modules/dep/index.js"}, side.files...) {
				trace += `1 openat(AT_FDCWD, "/work/` + f + `", O_RDONLY) = 3` + "\n"
			}
			write(t, filepath.Join(ro.OutDir, "trace.txt"), trace)
			write(t, filepath.Join(ro.OutDir, "stdout.txt"), side.out)
			write(t, filepath.Join(ro.OutDir, "meta.json"), side.meta)
			return runner.Meta{}, nil
		}
		rep, err := Run(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Inconclusive == c.compared || (rep.TestsFailed != "") != c.compared {
			t.Errorf("%s: inconclusive %v, note %q, reasons %v", c.name, rep.Inconclusive, rep.TestsFailed, rep.Reasons)
		}
		if c.compared && !strings.Contains(Markdown(rep), "failed before and after") {
			t.Errorf("%s: the report does not say the tests fail:\n%s", c.name, Markdown(rep))
		}
	}
}
