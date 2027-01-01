package check

import (
	"regexp"
	"slices"
	"strconv"
)

// A suite can fail the same way in every run and fail a few more tests in some by chance. No run of
// it passes, so none can be replaced; those with the extra failures are left out instead.

var failedRe = regexp.MustCompile(`(\d+) +(?:failing|failed|failures?)\b|(?:#|ℹ) fail +(\d+)`)

// failureCount adds up the failure counts in a runner's totals.
func failureCount(totals string) (n int) {
	for _, m := range failedRe.FindAllStringSubmatch(totals, -1) {
		v, _ := strconv.Atoi(m[1] + m[2])
		n += v
	}
	return n
}

var numberRe = regexp.MustCompile(`\d+`)

// testCount adds up all the counts. A suite that did not load raises the failures but lowers this.
func testCount(totals string) (n int) {
	for _, m := range numberRe.FindAllString(totals, -1) {
		v, _ := strconv.Atoi(m)
		n += v
	}
	return n
}

// ending is how a run's tests finished.
type ending struct {
	exit   int
	totals string
}

// usualFailure returns how most runs of a side failed: all of them but maxRetries at most, and more
// than half. ok is false when there is no such way.
func usualFailure(tests []testRun) (e ending, ok bool) {
	need := max(len(tests)-maxRetries, len(tests)/2+1)
	seen := map[ending]int{}
	for _, r := range tests {
		e := ending{r.exit, r.totals}
		if seen[e]++; seen[e] >= need && e.exit != 0 && e.totals != "" {
			return e, true
		}
	}
	return ending{}, false
}

// moreFailures marks the runs of each side that ran the same number of tests as the way both sides
// usually fail, and failed more of them. It marks none unless the other runs can then be compared, so a run that differs in any other
// way keeps the check as it was.
func moreFailures(tests [2][]testRun) (odd [2][]bool) {
	var usual [2]ending
	var sums [2]string // of a run that failed the usual way
	for n := range tests {
		e, ok := usualFailure(tests[n])
		if !ok {
			return odd
		}
		usual[n] = e
		i := slices.IndexFunc(tests[n], func(r testRun) bool { return r.exit == e.exit && r.totals == e.totals })
		sums[n] = tests[n][i].sums
	}
	if usual[0] != usual[1] {
		return odd
	}
	var marks [2][]bool
	var kept [2][]testRun
	for n, side := range tests {
		for _, r := range side {
			more := r.exit != 0 && failureCount(r.sums) > failureCount(sums[n]) &&
				testCount(r.sums) == testCount(sums[n])
			marks[n] = append(marks[n], more)
			if !more {
				kept[n] = append(kept[n], r)
			}
		}
	}
	if !sameFailure(kept) {
		return odd
	}
	return marks
}
