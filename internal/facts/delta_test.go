package facts

import "testing"

func fs(v ...string) []Fact {
	var out []Fact
	for _, s := range v {
		out = append(out, Fact{Type: ProcessExec, Value: s})
	}
	return out
}

func TestCompareFlagRule(t *testing.T) {
	old := [][]Fact{fs("a", "b"), fs("a", "b", "flaky"), fs("a", "b")}
	nw := [][]Fact{fs("a", "id", "x", "flaky"), fs("a", "id", "flaky"), fs("a", "id", "flaky")}
	r := Compare(old, nw)
	// id and flaky: in every new run; flaky is also in one old run, so not flagged as added? It is
	// absent from some old runs but present in one: the rule needs "absent from every old run".
	want := map[string]bool{"id": true}
	if len(r.Added) != 1 || !want[r.Added[0].Value] {
		t.Fatalf("added=%v", r.Added)
	}
	if len(r.UnstableNew) != 1 || r.UnstableNew[0].Value != "x" {
		t.Fatalf("unstable new=%v", r.UnstableNew)
	}
	if len(r.UnstableOld) != 1 || r.UnstableOld[0].Value != "flaky" {
		t.Fatalf("unstable old=%v", r.UnstableOld)
	}
	if len(r.Removed) != 1 || r.Removed[0].Value != "b" {
		t.Fatalf("removed=%v", r.Removed)
	}
}

func TestCompareIdenticalIsEmpty(t *testing.T) {
	r := Compare([][]Fact{fs("a")}, [][]Fact{fs("a"), fs("a")})
	if len(r.Added)+len(r.Removed)+len(r.UnstableNew)+len(r.UnstableOld) != 0 {
		t.Fatalf("%+v", r)
	}
}
