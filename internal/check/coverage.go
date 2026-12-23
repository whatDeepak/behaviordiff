package check

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
)

// Coverage says which of the packages the head lockfile adds or changes were opened by the tests. A
// change nobody opened has not been checked at all.
type Coverage struct {
	Changed []string // lockfile entries that are new or differ
	Opened  []string // those with a file opened or executed in some new run
	Removed int      // entries only in the base lockfile
	Unknown bool     // a lockfile has no "packages" map, so nothing above is filled in
}

func (c Coverage) notExercised() bool {
	return c.Unknown || (len(c.Changed) > 0 && len(c.Opened) == 0)
}

type lockEntry struct {
	Version, Integrity string
	Link               bool
}

// installed returns the lockfile's installed packages, or false if it cannot say.
func installed(lockfile string) (map[string]lockEntry, bool) {
	b, err := os.ReadFile(lockfile)
	if err != nil {
		return nil, false
	}
	var l struct{ Packages map[string]lockEntry }
	if json.Unmarshal(b, &l) != nil || l.Packages == nil {
		return nil, false
	}
	for k, e := range l.Packages {
		// The root and local directory dependencies are the project's own code.
		if e.Link || !strings.Contains(k, "node_modules/") {
			delete(l.Packages, k)
		}
	}
	return l.Packages, true
}

// owner returns the lockfile entry a file below the project belongs to and its path inside it.
func owner(rel string) (entry, rest string) {
	i := strings.LastIndex(rel, "node_modules/")
	if i < 0 {
		return "", ""
	}
	i += len("node_modules/")
	parts := strings.Split(rel[i:], "/")
	n := 1
	if strings.HasPrefix(parts[0], "@") {
		n = 2
	}
	if len(parts) <= n {
		return "", ""
	}
	return rel[:i] + path.Join(parts[:n]...), path.Join(parts[n:]...)
}

// cover matches the changes between two lockfiles against the files opened below root, the directory
// npm installed into.
func cover(base, head string, opened []string, root string) Coverage {
	b, okB := installed(base)
	h, okH := installed(head)
	if !okB || !okH {
		return Coverage{Unknown: true}
	}
	var c Coverage
	changed := map[string]bool{}
	for k, e := range h {
		if old, ok := b[k]; !ok || old != e {
			changed[k] = true
			c.Changed = append(c.Changed, k)
		}
	}
	for k := range b {
		if _, ok := h[k]; !ok {
			c.Removed++
		}
	}
	for _, p := range opened {
		// Reading package.json is how a package is resolved, not used.
		if k, rest := owner(strings.TrimPrefix(p, root+"/")); changed[k] && rest != "package.json" {
			c.Opened = append(c.Opened, k)
		}
	}
	slices.Sort(c.Changed)
	slices.Sort(c.Opened)
	c.Opened = slices.Compact(c.Opened)
	return c
}
