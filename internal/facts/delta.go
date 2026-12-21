package facts

// Result is the verdict for one old/new pair of run sets.
type Result struct {
	// Added: present in every new run and in no old run. These are the reported behaviors.
	Added []Fact
	// Removed: present in every old run and in no new run. Informational, never flagged.
	Removed []Fact
	// Unstable: present in some but not all runs of a side, so neither side vouches for it.
	// If such a fact appears only in new runs it is not flagged, it is listed here.
	UnstableOld []Fact
	UnstableNew []Fact
	// Inconclusive is set when a run was flaky or truncated; the caller fills Reasons.
	Inconclusive bool
	Reasons      []string
}

func count(runs [][]Fact) map[Fact]int {
	m := map[Fact]int{}
	for _, r := range runs {
		seen := map[Fact]bool{}
		for _, f := range r {
			if !seen[f] {
				seen[f] = true
				m[f]++
			}
		}
	}
	return m
}

func sorted(fs map[Fact]bool) []Fact {
	out := make([]Fact, 0, len(fs))
	for f := range fs {
		out = append(out, f)
	}
	// reuse the ordering used by Extract
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && less(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func less(a, b Fact) bool {
	if a.Type != b.Type {
		return a.Type < b.Type
	}
	return a.Value < b.Value
}

// Compare applies the flag rule (HANDOFF section 6): a fact is reported only if it is absent from
// every old run and present in every new run.
func Compare(oldRuns, newRuns [][]Fact) Result {
	var r Result
	co, cn := count(oldRuns), count(newRuns)
	no, nn := len(oldRuns), len(newRuns)
	added, removed, uo, un := map[Fact]bool{}, map[Fact]bool{}, map[Fact]bool{}, map[Fact]bool{}
	for f, c := range cn {
		switch {
		case c == nn && co[f] == 0:
			added[f] = true
		case c != nn:
			un[f] = true
		}
	}
	for f, c := range co {
		switch {
		case c == no && cn[f] == 0:
			removed[f] = true
		case c != no:
			uo[f] = true
		}
	}
	r.Added, r.Removed, r.UnstableOld, r.UnstableNew = sorted(added), sorted(removed), sorted(uo), sorted(un)
	return r
}
