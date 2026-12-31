package check

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/runner"
)

const (
	nodeExec = `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
	openDep  = `1 openat(AT_FDCWD, "/project/work/node_modules/dep/index.js", O_RDONLY) = 3` + "\n"
	idExec   = `2 execve("/usr/bin/id", ["id"], 0x1 /* 1 var */) = 0` + "\n"
	hungLoad = `3 newfstatat(AT_FDCWD, "/bdiff-hung/dep", 0x1, 0) = -1 ENOENT (No such file or directory)` + "\n"
)

// fakeRun is what one run of the fake runner leaves behind.
type fakeRun struct {
	trace, load, meta, stdout string
}

// early runs a check of 5 pairs in which both sides do the same, except as change says, and returns
// the report and how many runs were done.
func early(t *testing.T, set func(*Options), change func(side, run string, r *fakeRun)) (Report, int) {
	t.Helper()
	o, order := setup(t, 0)
	o.Runs = 5
	if set != nil {
		set(&o)
	}
	fake := o.run
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		m, err := fake(ctx, ro)
		r := fakeRun{trace: nodeExec + openDep, meta: `{"exit_code":0}`}
		if change != nil {
			change(filepath.Base(filepath.Dir(ro.OutDir)), filepath.Base(ro.OutDir), &r)
		}
		write(t, filepath.Join(ro.OutDir, "trace.txt"), r.trace)
		write(t, filepath.Join(ro.OutDir, "meta.json"), r.meta)
		write(t, filepath.Join(ro.OutDir, "stdout.txt"), r.stdout)
		if r.load != "" {
			write(t, filepath.Join(ro.OutDir, "trace-load.txt"), r.load)
		}
		return m, err
	}
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return rep, len(*order)
}

func TestCleanCheckStopsAfterTwoPairs(t *testing.T) {
	for name, jobs := range map[string]int{"one at a time": 1, "parallel": 4} {
		rep, runs := early(t, func(o *Options) { o.Jobs = jobs }, nil)
		if runs != 4 || rep.Runs != 2 || rep.RunsAsked != 5 || rep.ExitCode() != ExitClean {
			t.Errorf("%s: runs=%d Runs=%d asked=%d exit=%d reasons=%v", name, runs, rep.Runs, rep.RunsAsked, rep.ExitCode(), rep.Reasons)
		}
		md := Markdown(rep)
		if !strings.Contains(md, "Stopped after 2 of 5 runs per side: nothing new was seen") || strings.Contains(md, "Fewer than 5") {
			t.Errorf("%s: report:\n%s", name, md)
		}
	}
}

// A behavior only in the first new run cannot be flagged, so it does not call for more runs.
func TestNoiseInTheFirstPairStillStops(t *testing.T) {
	rep, runs := early(t, nil, func(side, run string, r *fakeRun) {
		if side == "new" && run == "r1" {
			r.trace += idExec
		}
	})
	if runs != 4 || rep.ExitCode() != ExitClean || len(rep.UnstableNew) != 1 {
		t.Errorf("runs=%d exit=%d unstable=%v", runs, rep.ExitCode(), rep.UnstableNew)
	}
}

func TestSomethingAddedOrOffDoesEveryRun(t *testing.T) {
	for name, c := range map[string]struct {
		change func(side, run string, r *fakeRun)
		exit   int
	}{
		"added": {func(side, _ string, r *fakeRun) {
			if side == "new" {
				r.trace += idExec
			}
		}, ExitAdded},
		"failing test": {func(_, run string, r *fakeRun) {
			if run == "r1" || run == "r2" || run == "r3" {
				r.meta = `{"exit_code":1}`
			}
		}, ExitInconclusive},
		// Compared anyway, but not all was seen.
		"tests failing alike on both sides": {func(_, _ string, r *fakeRun) {
			r.meta, r.stdout = `{"exit_code":1}`, "1 failing\n"
		}, ExitClean},
		"hung load": {func(side, run string, r *fakeRun) {
			if side == "new" && run == "r2" {
				r.load = hungLoad
			}
		}, ExitInconclusive},
		"load timed out": {func(_, run string, r *fakeRun) {
			if run == "r1" {
				r.meta = `{"load_timed_out":true}`
			}
		}, ExitInconclusive},
		"changed packages not reached": {func(_, _ string, r *fakeRun) { r.trace = nodeExec }, ExitInconclusive},
	} {
		rep, runs := early(t, nil, c.change)
		if runs != 10 || rep.Runs != 5 || rep.RunsAsked != 5 || rep.ExitCode() != c.exit {
			t.Errorf("%s: runs=%d Runs=%d exit=%d reasons=%v", name, runs, rep.Runs, rep.ExitCode(), rep.Reasons)
		}
		if md := Markdown(rep); strings.Contains(md, "Stopped after") {
			t.Errorf("%s: report:\n%s", name, md)
		}
	}
}

// The warning has to be judged against the runs that were done, not the ones first looked at.
func TestInstallWarningDoesEveryRun(t *testing.T) {
	runs := 0
	rep := failing(t, func(string, string) string { runs++; return "node_modules/other" })
	// failing asks for 3 runs per side.
	if runs != 6 || rep.Runs != 3 || len(rep.Warnings) != 1 || rep.Inconclusive {
		t.Errorf("runs=%d Runs=%d warnings=%v reasons=%v", runs, rep.Runs, rep.Warnings, rep.Reasons)
	}
}

func TestAllRunsDoesEveryRun(t *testing.T) {
	rep, runs := early(t, func(o *Options) { o.AllRuns = true }, nil)
	if runs != 10 || rep.Runs != 5 || rep.ExitCode() != ExitClean {
		t.Errorf("runs=%d Runs=%d exit=%d", runs, rep.Runs, rep.ExitCode())
	}
}

func TestTwoRunsOrFewerAreAsBefore(t *testing.T) {
	for _, n := range []int{1, 2} {
		rep, runs := early(t, func(o *Options) { o.Runs = n }, nil)
		md := Markdown(rep)
		if runs != 2*n || rep.Runs != n || rep.RunsAsked != n || strings.Contains(md, "Stopped after") || !strings.Contains(md, "Fewer than 5") {
			t.Errorf("--runs %d: runs=%d Runs=%d asked=%d\n%s", n, runs, rep.Runs, rep.RunsAsked, md)
		}
	}
}
