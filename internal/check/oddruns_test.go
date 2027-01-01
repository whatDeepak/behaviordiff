package check

import (
	"fmt"
	"strings"
	"testing"
)

// vitest is what it prints when two files always fail one test each, and a third sometimes fails too.
func vitest(failed int) string {
	out, files := "(9 tests | 1 failed)\n(72 tests | 1 failed)\n", 2
	if failed > 2 {
		out, files = out+fmt.Sprintf("(202 tests | %d failed)\n", failed-2), 3
	}
	return out + fmt.Sprintf("Test Files  %d failed | %d passed (4)\nTests  %d failed | %d passed (307)\n", files, 4-files, failed, 307-failed)
}

// failCounts makes every run fail, with the number of failed tests that counts gives for it, such as
// "new/r1", or 2.
func failCounts(counts map[string]int, also func(side, run string, r *fakeRun)) func(side, run string, r *fakeRun) {
	return func(side, run string, r *fakeRun) {
		n, ok := counts[side+"/"+run]
		if !ok {
			n = 2
		}
		r.meta, r.stdout = `{"exit_code":1}`, vitest(n)
		if also != nil {
			also(side, run, r)
		}
	}
}

// When every run fails the same way but a few fail more tests, those are left out.
func TestRunsWithMoreFailuresAreLeftOut(t *testing.T) {
	two := map[string]int{"old/r1": 4, "old/r2": 3, "new/r1": 3, "new/r5": 3}
	for name, c := range map[string]struct {
		set           func(*Options)
		change        func(side, run string, r *fakeRun)
		runs, leftOut int
		exit          int
	}{
		"two on each side":  {nil, failCounts(two, nil), 10, 4, ExitClean},
		"one of three runs": {func(o *Options) { o.Runs = 3 }, failCounts(map[string]int{"new/r1": 3}, nil), 6, 1, ExitClean},
		"three on a side":   {nil, failCounts(map[string]int{"new/r1": 3, "new/r2": 3, "new/r3": 3}, nil), 10, 0, ExitInconclusive},
		"fewer failures":    {nil, failCounts(map[string]int{"new/r1": 1}, nil), 10, 0, ExitInconclusive},
		"the sides differ": {nil, failCounts(map[string]int{"new/r1": 3, "new/r2": 3, "new/r3": 3, "new/r4": 3, "new/r5": 3,
			"old/r1": 4}, nil), 10, 0, ExitInconclusive},
		"strict": {func(o *Options) { o.Strict = true }, failCounts(two, nil), 10, 0, ExitInconclusive},
		"a timed-out run": {nil, failCounts(two, func(side, run string, r *fakeRun) {
			if side == "new" && run == "r2" {
				r.meta = `{"timed_out":true}`
			}
		}), 10, 0, ExitInconclusive},
		"no counts": {nil, failCounts(two, func(_, _ string, r *fakeRun) { r.stdout = "" }), 10, 0, ExitInconclusive},
		// mocha exits with the number of failures.
		"the exit code is the count": {nil, func(side, run string, r *fakeRun) {
			n := 2
			if run == "r1" {
				n = 3
			}
			r.meta, r.stdout = fmt.Sprintf(`{"exit_code":%d}`, n), fmt.Sprintf("  %d passing\n  %d failing\n", 302-n, n)
		}, 10, 2, ExitClean},
		"a passing run": {nil, failCounts(two, func(side, run string, r *fakeRun) {
			if side == "new" && run == "r3" {
				r.meta, r.stdout = `{"exit_code":0}`, "Tests  307 passed (307)\n"
			}
		}), 10, 0, ExitInconclusive},
	} {
		rep, runs := early(t, c.set, c.change)
		if runs != c.runs || len(rep.LeftOut) != c.leftOut || rep.ExitCode() != c.exit {
			t.Errorf("%s: runs=%d leftOut=%v exit=%d reasons=%v", name, runs, rep.LeftOut, rep.ExitCode(), rep.Reasons)
		}
		if got := strings.Contains(Markdown(rep), "were left out"); got != (c.leftOut > 0) {
			t.Errorf("%s: report:\n%s", name, Markdown(rep))
		}
	}
}

// A run is not left out if it did something that no kept run did.
func TestARunWithMoreFailuresThatDidSomethingElseIsReported(t *testing.T) {
	rep, _ := early(t, nil, failCounts(map[string]int{"new/r1": 3}, func(side, run string, r *fakeRun) {
		if side == "new" && run == "r1" {
			r.trace += idExec
		}
	}))
	if rep.ExitCode() != ExitInconclusive || len(rep.LeftOut) != 0 || len(rep.UnstableNew) != 1 ||
		len(rep.Reasons) != 1 || !strings.Contains(rep.Reasons[0], "no kept run") {
		t.Errorf("exit=%d leftOut=%v unstable=%v reasons=%v", rep.ExitCode(), rep.LeftOut, rep.UnstableNew, rep.Reasons)
	}
}

// A behavior the update added is flagged even if the runs left out stopped before showing it.
func TestAddedIsJudgedOnTheKeptRuns(t *testing.T) {
	rep, _ := early(t, nil, failCounts(map[string]int{"new/r1": 3, "new/r2": 3}, func(side, run string, r *fakeRun) {
		if side == "new" && run != "r1" && run != "r2" {
			r.trace += idExec
		}
	}))
	if rep.ExitCode() != ExitAdded || len(rep.Added) != 1 || len(rep.LeftOut) != 2 {
		t.Errorf("exit=%d added=%v leftOut=%v reasons=%v", rep.ExitCode(), rep.Added, rep.LeftOut, rep.Reasons)
	}
}

// A suite that did not load counts as a failure too, but then fewer tests ran.
func TestARunThatRanFewerTestsIsNotLeftOut(t *testing.T) {
	rep, _ := early(t, nil, func(side, run string, r *fakeRun) {
		r.meta, r.stdout = `{"exit_code":1}`, "Test Files  1 failed | 3 passed (4)\nTests  2 failed | 305 passed (307)\n"
		if side == "new" && run == "r1" {
			r.stdout = "Test Files  2 failed | 2 passed (4)\nTests  2 failed | 260 passed (262)\n"
		}
	})
	if rep.ExitCode() != ExitInconclusive || len(rep.LeftOut) != 0 {
		t.Errorf("exit=%d leftOut=%v reasons=%v", rep.ExitCode(), rep.LeftOut, rep.Reasons)
	}
}
