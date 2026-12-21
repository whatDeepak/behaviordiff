package benign_test

import (
	"encoding/json"
	"os"
	"testing"
)

type bump struct {
	ID, Repo, Project, Commit, Date, Package, Kind, Lockfile string
	TestCmd                                                  string `json:"test_cmd"`
}

// The benign set is fixed before any trace is analysed (HANDOFF section 8, Day 1).
func TestBumpList(t *testing.T) {
	b, err := os.ReadFile("bumps.json")
	if err != nil {
		t.Fatal(err)
	}
	var bumps []bump
	if err := json.Unmarshal(b, &bumps); err != nil {
		t.Fatal(err)
	}
	if len(bumps) != 20 {
		t.Fatalf("want 20 bumps, got %d", len(bumps))
	}
	ids, commits, projects := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, x := range bumps {
		if x.ID == "" || x.Repo == "" || x.Commit == "" || x.Date == "" || x.Package == "" || x.TestCmd == "" {
			t.Errorf("incomplete entry %+v", x)
		}
		if x.Lockfile != "committed" && x.Lockfile != "generated" {
			t.Errorf("%s: lockfile %q", x.ID, x.Lockfile)
		}
		if x.Kind != "prod" && x.Kind != "dev" {
			t.Errorf("%s: kind %q", x.ID, x.Kind)
		}
		if ids[x.ID] || commits[x.Repo+x.Commit] {
			t.Errorf("duplicate %s", x.ID)
		}
		ids[x.ID], commits[x.Repo+x.Commit], projects[x.Project] = true, true, true
	}
	if n := len(projects); n < 5 || n > 10 {
		t.Errorf("want 5 to 10 projects, got %d", n)
	}
}
