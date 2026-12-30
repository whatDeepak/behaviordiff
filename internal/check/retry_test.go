package check

import (
	"slices"
	"strings"
	"testing"
)

// failIn makes the tests fail in the named runs, such as "new/r1".
func failIn(dirs ...string) func(side, run string, r *fakeRun) {
	return func(side, run string, r *fakeRun) {
		if slices.Contains(dirs, side+"/"+run) {
			r.meta = `{"exit_code":1}`
		}
	}
}

func TestAFailedRunIsReplaced(t *testing.T) {
	for name, c := range map[string]struct {
		set                 func(*Options)
		change              func(side, run string, r *fakeRun)
		runs, retried, exit int
	}{
		"one new run":              {nil, failIn("new/r1"), 11, 1, ExitClean},
		"two on each side":         {nil, failIn("old/r1", "old/r2", "new/r4", "new/r5"), 14, 4, ExitClean},
		"the replacement too":      {nil, failIn("new/r1", "new/r6"), 12, 2, ExitClean},
		"never enough good runs":   {nil, failIn("new/r1", "new/r6", "new/r7"), 12, 0, ExitInconclusive},
		"more than can be made up": {nil, failIn("new/r1", "new/r2", "new/r3"), 10, 0, ExitInconclusive},
		"every run of a side":      {nil, failIn("new/r1", "new/r2", "new/r3", "new/r4", "new/r5"), 10, 0, ExitInconclusive},
		"strict":                   {func(o *Options) { o.Strict = true }, failIn("new/r1"), 10, 0, ExitInconclusive},
	} {
		rep, runs := early(t, c.set, c.change)
		if runs != c.runs || len(rep.Retried) != c.retried || rep.ExitCode() != c.exit {
			t.Errorf("%s: runs=%d retried=%v exit=%d reasons=%v", name, runs, rep.Retried, rep.ExitCode(), rep.Reasons)
		}
		if got := strings.Contains(Markdown(rep), "were replaced"); got != (c.retried > 0) {
			t.Errorf("%s: report:\n%s", name, Markdown(rep))
		}
	}
}

// A run is not forgiven for failing if it did something that no passing run did.
func TestAFailedRunThatDidSomethingElseIsKept(t *testing.T) {
	rep, _ := early(t, nil, func(side, run string, r *fakeRun) {
		if side == "new" && run == "r1" {
			r.meta = `{"exit_code":1}`
			r.trace += idExec
		}
	})
	if rep.ExitCode() != ExitInconclusive || len(rep.Retried) != 0 || len(rep.UnstableNew) != 1 ||
		len(rep.Reasons) != 1 || !strings.Contains(rep.Reasons[0], "no passing run") {
		t.Errorf("exit=%d retried=%v unstable=%v reasons=%v", rep.ExitCode(), rep.Retried, rep.UnstableNew, rep.Reasons)
	}
}

// A behavior the update added is flagged even if the failed run stopped before showing it.
func TestAddedIsJudgedOnThePassingRuns(t *testing.T) {
	rep, _ := early(t, nil, func(side, run string, r *fakeRun) {
		switch {
		case side == "new" && run == "r1":
			r.meta = `{"exit_code":1}`
		case side == "new":
			r.trace += idExec
		}
	})
	if rep.ExitCode() != ExitAdded || len(rep.Added) != 1 || len(rep.Retried) != 1 {
		t.Errorf("exit=%d added=%v retried=%v reasons=%v", rep.ExitCode(), rep.Added, rep.Retried, rep.Reasons)
	}
}

func TestATimedOutRunDoesNotStandInForAFailedOne(t *testing.T) {
	rep, _ := early(t, nil, func(side, run string, r *fakeRun) {
		switch side + "/" + run {
		case "new/r1":
			r.meta = `{"exit_code":1}`
		case "new/r6", "new/r7":
			r.meta = `{"timed_out":true}`
		}
	})
	if len(rep.Retried) != 0 || rep.ExitCode() != ExitInconclusive {
		t.Errorf("exit=%d retried=%v reasons=%v", rep.ExitCode(), rep.Retried, rep.Reasons)
	}
}

// Extra runs that did not make up the number must not turn a flag into no answer.
func TestExtraRunsThatDidNotHelpAreNotCompared(t *testing.T) {
	rep, _ := early(t, nil, func(side, run string, r *fakeRun) {
		if side != "new" {
			return
		}
		switch run {
		case "r1":
			r.meta, r.trace = `{"exit_code":1}`, r.trace+idExec
		case "r6", "r7":
			r.meta = `{"exit_code":1}`
		default:
			r.trace += idExec
		}
	})
	if rep.ExitCode() != ExitAdded || len(rep.Added) != 1 {
		t.Errorf("exit=%d added=%v unstable=%v", rep.ExitCode(), rep.Added, rep.UnstableNew)
	}
}
