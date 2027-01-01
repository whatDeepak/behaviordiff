package check

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// testRun is what one run shows about how its tests went.
type testRun struct {
	dir    string
	exit   int      // 0 unless the test command failed by itself
	totals string   // the runner's counts, such as "12 passing"
	sums   string   // totals without the counts of single files
	files  []string // the project's own files the tests opened
}

var (
	ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")
	// The counts that mocha, jest, vitest, ava, tap and node:test print.
	totalsRe = regexp.MustCompile(`(?m)\b\d+ +(?:passing|passed|failing|failed|failures?|pending|skipped)\b|^(?:#|ℹ) (?:tests|pass|fail|skipped|todo) +\d+`)
	// What vitest prints beside each failing file, such as "(9 tests | 1 failed)".
	perFileRe = regexp.MustCompile(`\(\d+ tests? \|[^)\n]*\)`)
)

const maxOutput = 1 << 20 // the totals come last

func tail(name string) string {
	f, err := os.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > maxOutput {
		if _, err := f.Seek(-maxOutput, io.SeekEnd); err != nil {
			return ""
		}
	}
	b, _ := io.ReadAll(io.LimitReader(f, maxOutput))
	return string(b)
}

func readTestRun(dir string, exit int, ev []facts.Event) testRun {
	r := testRun{dir: dir, exit: exit}
	var totals, sums []string
	for _, name := range []string{"stdout.txt", "stderr.txt"} {
		out := ansiRe.ReplaceAllString(tail(filepath.Join(dir, name)), "")
		totals = append(totals, totalsRe.FindAllString(out, -1)...)
		sums = append(sums, totalsRe.FindAllString(perFileRe.ReplaceAllString(out, ""), -1)...)
	}
	slices.Sort(totals)
	slices.Sort(sums)
	r.totals, r.sums = strings.Join(totals, ", "), strings.Join(sums, ", ")
	for _, p := range facts.Opened(ev, sandbox.WorkDir) {
		if !strings.Contains(p, "node_modules/") {
			r.files = append(r.files, p)
		}
	}
	return r
}

// sameFailure reports whether every run of both sides failed with the same exit code and totals, and
// every new run still opened each file of the project that the old side always did. Without totals
// nothing tells a test that fails from a package that no longer loads.
func sameFailure(tests [2][]testRun) bool {
	first := tests[0][0]
	if first.totals == "" {
		return false
	}
	for _, side := range tests {
		for _, r := range side {
			if r.exit == 0 || r.exit != first.exit || r.totals != first.totals {
				return false
			}
		}
	}
	for _, f := range first.files {
		missing := func(r testRun) bool { return !slices.Contains(r.files, f) }
		if !slices.ContainsFunc(tests[0], missing) && slices.ContainsFunc(tests[1], missing) {
			return false
		}
	}
	return true
}

// judgeTests returns a note when failing tests can be compared anyway, and otherwise why each failed
// run makes the check inconclusive.
func judgeTests(tests [2][]testRun, strict bool) (note string, reasons []string) {
	if !strict && sameFailure(tests) {
		note = fmt.Sprintf("The tests failed before and after, with exit code %d", tests[0][0].exit)
		if t := tests[0][0].totals; t != "" {
			note += " (" + t + ")"
		}
		return note + ". What the tests did was compared; what they skip after failing was not seen.", nil
	}
	for _, side := range tests {
		for _, r := range side {
			if r.exit != 0 {
				reasons = append(reasons, fmt.Sprintf("%s: test exit %d, timed_out=false", r.dir, r.exit))
			}
		}
	}
	return "", reasons
}
