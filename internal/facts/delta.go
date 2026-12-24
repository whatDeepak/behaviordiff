package facts

import "strings"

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

// domains returns a fact for each domain that every new run looked something up under and no old run
// did. A name that carries data differs from run to run, so only its domain can be seen in all of
// them. A domain an added name already shows is left out, and so is a single label such as "com".
func domains(old map[Fact]int, newRuns [][]Fact, added map[Fact]bool) []Fact {
	parents := func(f Fact) (out []Fact) {
		for name := f.Value; ; {
			_, rest, ok := strings.Cut(name, ".")
			if !ok || !strings.Contains(rest, ".") {
				return out
			}
			name = rest
			out = append(out, Fact{Type: f.Type, Value: rest, Phase: f.Phase})
		}
	}
	known := map[Fact]bool{}
	for f := range old {
		if f.Type == DNSQuery {
			for _, p := range parents(f) {
				known[p] = true
			}
		}
	}
	for f := range added {
		if f.Type == DNSQuery {
			for _, p := range parents(f) {
				known[p] = true
			}
		}
	}
	under := make([][]Fact, len(newRuns))
	for i, run := range newRuns {
		for _, f := range run {
			if f.Type == DNSQuery {
				under[i] = append(under[i], parents(f)...)
			}
		}
	}
	every := count(under)
	// Of the domains that qualify, only the longest says something: the others contain it.
	covered := map[Fact]bool{}
	for f, c := range every {
		if c == len(newRuns) && !known[f] {
			for _, p := range parents(f) {
				covered[p] = true
			}
		}
	}
	var out []Fact
	for f, c := range every {
		if c == len(newRuns) && !known[f] && !covered[f] {
			f.Value = "*." + f.Value
			out = append(out, f)
		}
	}
	return out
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
	for _, f := range domains(co, newRuns, added) {
		added[f] = true
	}
	r.Added, r.Removed, r.UnstableOld, r.UnstableNew = sorted(added), sorted(removed), sorted(uo), sorted(un)
	return r
}
