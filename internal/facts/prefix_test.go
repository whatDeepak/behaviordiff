package facts

import (
	"math/rand/v2"
	"testing"
)

// A check stops after two pairs of runs that add nothing, which is safe only if the other runs could
// not have added anything.
func TestNothingAddedByTwoPairsMeansNothingAddedByAll(t *testing.T) {
	values := []Fact{
		{Type: ProcessExec, Value: "node"},
		{Type: ProcessExec, Value: "id"},
		{Type: DNSQuery, Value: "a.evil.invalid"},
		{Type: DNSQuery, Value: "b.evil.invalid"},
		{Type: DNSQuery, Value: "x.a.evil.invalid"},
		{Type: DNSQuery, Value: "y.a.evil.invalid"},
		{Type: DNSQuery, Value: "evil.invalid"},
		{Type: DNSQuery, Value: "c.ok.invalid"},
		{Type: DNSQuery, Value: "a.evil.invalid", Phase: PhaseLoad},
		{Type: DNSQuery, Value: "b.evil.invalid", Phase: PhaseLoad},
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	side := func() [][]Fact {
		// Each value is in no run, every run or some runs of the side, so that each case is common.
		odds := make([]int, len(values))
		for i := range odds {
			odds[i] = []int{0, 0, 2, 6, 8, 8}[rnd.IntN(6)]
		}
		runs := make([][]Fact, 5)
		for r := range runs {
			for i, f := range values {
				if rnd.IntN(8) < odds[i] {
					runs[r] = append(runs[r], f)
				}
			}
		}
		return runs
	}
	quiet, added := 0, 0
	for i := range 200000 {
		old, nw := side(), side()
		all := Compare(old, nw).Added
		if len(all) > 0 {
			added++
		}
		if len(Compare(old[:2], nw[:2]).Added) > 0 {
			continue
		}
		quiet++
		if len(all) > 0 {
			t.Fatalf("case %d: 2 pairs add nothing, 5 add %v\nold %v\nnew %v", i, all, old, nw)
		}
	}
	// Both outcomes have to happen for the check above to say something.
	if quiet < 1000 || added < 1000 {
		t.Fatalf("too few cases: %d quiet, %d with something added", quiet, added)
	}
}
