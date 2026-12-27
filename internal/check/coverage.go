package check

import (
	"cmp"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/pnpm"
)

// Coverage says which of the packages the head lockfile adds or changes were opened by the tests. A
// change nobody opened has not been checked at all.
type Coverage struct {
	Changed []string // lockfile entries that are new or differ
	Opened  []string // those with a file opened or executed in some new run
	Loaded  []string // changed packages no test opened, run when loaded directly
	Removed int      // entries only in the base lockfile
	Unknown bool     // a lockfile has no "packages" map, so nothing above is filled in
	removed []string // the keys counted in Removed
	tools   map[string]toolState
	// same holds the unchanged entries of a pnpm lockfile, nil for npm. pnpm links packages into
	// other places, so there only a file below one of these is known to be unchanged.
	same map[string]bool
}

func (c Coverage) notExercised() bool {
	return c.Unknown || (len(c.Changed) > 0 && len(c.Opened)+len(c.Loaded) == 0)
}

// toolState says whether a command in node_modules/.bin comes only from unchanged packages.
type toolState int

const (
	toolUnknown toolState = iota
	toolUnchanged
	toolChanged
)

// binNames returns the commands a package declares.
func binNames(key string, e lockEntry) []string {
	var named map[string]any
	if json.Unmarshal([]byte(e.bin), &named) == nil {
		var names []string
		for n := range named {
			names = append(names, n)
		}
		return names
	}
	var one string
	if json.Unmarshal([]byte(e.bin), &one) == nil && one != "" {
		return []string{path.Base(key)}
	}
	return nil
}

// lockEntry holds the fields that decide which code npm installs.
type lockEntry struct {
	version, integrity, resolved, link, name, inBundle, bin string
	identity                                                string // pnpm only
}

// field returns a value in one canonical spelling, so that escaping it differently is not a change.
func field(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// installed returns the lockfile's installed packages, or false if it cannot say. Keys are looked up
// exactly, as npm does: decoding into a struct ignores case, so a pull request could add "Version" or
// "Packages" to show this tool something other than what gets installed.
func installed(lockfile string) (map[string]lockEntry, bool) {
	b, err := os.ReadFile(lockfile)
	if err != nil {
		return nil, false
	}
	if isPnpm(lockfile) {
		packages, _, err := pnpm.Installed(b)
		if err != nil {
			return nil, false
		}
		out := map[string]lockEntry{}
		for k, p := range packages {
			out[k] = lockEntry{identity: p.Identity}
		}
		return out, true
	}
	var top map[string]json.RawMessage
	var packages map[string]map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil || json.Unmarshal(top["packages"], &packages) != nil || packages == nil ||
		(field(top["lockfileVersion"]) != "2" && field(top["lockfileVersion"]) != "3") {
		return nil, false
	}
	out := map[string]lockEntry{}
	for k, e := range packages {
		// The root and local directories are the project's own code.
		if strings.Contains(k, "node_modules/") {
			out[k] = lockEntry{version: field(e["version"]), integrity: field(e["integrity"]), resolved: field(e["resolved"]),
				link: field(e["link"]), name: field(e["name"]), inBundle: field(e["inBundle"]), bin: field(e["bin"])}
		}
	}
	return out, true
}

func isPnpm(lockfile string) bool { return filepath.Base(lockfile) == "pnpm-lock.yaml" }

// differing returns the keys of to that install something from did not. npm's keys are places, so
// an entry is compared with the one in the same place; pnpm's folder names also change with what a
// package sits beside, so its entries are compared by what they are.
func differing(from, to map[string]lockEntry) []string {
	known := map[string]bool{}
	for _, e := range from {
		known[e.identity] = true
	}
	var out []string
	for k, e := range to {
		was, ok := from[k]
		if e.identity != "" && !known[e.identity] || e.identity == "" && (!ok || was != e) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// moved returns, for a pnpm lockfile, the packages a dependency now gets that it did not before,
// each with what it got instead. Such a version can already be installed for someone else, so it
// is in both lockfiles while its use is new. A package that newly appears in the tree and asks for
// something already there does not count, as with npm.
func moved(base, head string) map[string][]string {
	if !isPnpm(head) {
		return nil
	}
	// Both lockfiles are followed side by side from their importers, so that each package is compared
	// with the one in its place, whatever its snapshot's key says.
	type asker struct {
		importer bool
		folder   string
	}
	read := func(lockfile string) (map[asker]map[string][]string, map[string]pnpm.Package) {
		b, err := os.ReadFile(lockfile)
		if err != nil {
			return nil, nil
		}
		packages, edges, err := pnpm.Installed(b)
		if err != nil {
			return nil, nil
		}
		out := map[asker]map[string][]string{}
		for _, e := range edges {
			a := asker{e.Importer, e.From}
			if out[a] == nil {
				out[a] = map[string][]string{}
			}
			out[a][e.Name] = append(out[a][e.Name], e.To)
		}
		return out, packages
	}
	before, was := read(base)
	after, is := read(head)
	type pair struct{ old, new asker }
	var next []pair
	seen := map[pair]bool{}
	follow := func(p pair) {
		if !seen[p] {
			seen[p] = true
			next = append(next, p)
		}
	}
	// A folder in both is also compared with itself, should no importer reach it.
	for a := range after {
		if _, ok := was[a.folder]; ok || a.importer {
			follow(pair{a, a})
		}
	}
	out := map[string][]string{}
	for len(next) > 0 {
		p := next[0]
		next = next[1:]
		for name, targets := range after[p.new] {
			prior := before[p.old][name]
			had := map[string]bool{}
			for _, k := range prior {
				had[was[k].Identity] = true
			}
			for _, k := range targets {
				known := had[is[k].Identity]
				// A new direct dependency is a change the project made, whatever held it before.
				if !known && (p.new.importer || len(prior) > 0) {
					out[k] = append(out[k], prior...)
				}
				for _, old := range prior {
					if !known || was[old].Identity == is[k].Identity {
						follow(pair{asker{false, old}, asker{false, k}})
					}
				}
			}
		}
	}
	return out
}

// loadLists returns, for each side, the lockfile keys to load: every package the head adds or
// changes, and for the old side its counterpart, which npm may have placed elsewhere. Both are nil
// when there is nothing to load or the lockfiles cannot say.
func loadLists(base, head string) (lists [2][]string) {
	b, okB := installed(base)
	h, okH := installed(head)
	if !okB || !okH {
		return lists
	}
	name := func(k string) string { return k[strings.LastIndex(k, "node_modules/")+len("node_modules/"):] }
	elsewhere := map[string]string{}
	keys := make([]string, 0, len(b))
	for k := range b {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y string) int { return cmp.Or(len(x)-len(y), strings.Compare(x, y)) })
	for _, k := range keys {
		if _, ok := elsewhere[name(k)]; !ok {
			elsewhere[name(k)] = k
		}
	}
	old, new := []string{}, []string{}
	shifted := moved(base, head)
	added := differing(b, h)
	for _, k := range added {
		if _, ok := shifted[k]; ok {
			continue
		}
		new = append(new, k)
		if _, ok := b[k]; ok {
			old = append(old, k)
		} else if other, ok := elsewhere[name(k)]; ok {
			old = append(old, other)
		}
	}
	// Where a dependency moved, the old side loads what it got before, not the version it gets now.
	for k, was := range shifted {
		new = append(new, k)
		if len(was) == 0 {
			if other, ok := elsewhere[name(k)]; ok {
				was = []string{other}
			}
		}
		old = append(old, was...)
	}
	if len(new) == 0 {
		return lists
	}
	slices.Sort(old)
	slices.Sort(new)
	return [2][]string{slices.Compact(old), slices.Compact(new)}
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

// links returns what depends on what in a pnpm lockfile, nothing if it cannot be read.
func links(lockfile string) []pnpm.Edge {
	b, err := os.ReadFile(lockfile)
	if err != nil {
		return nil
	}
	_, edges, err := pnpm.Installed(b)
	if err != nil {
		return nil
	}
	return edges
}

// unchanged reports whether key is, or is bundled inside, a package of a pnpm lockfile that did not
// change.
func (c Coverage) unchanged(key string) bool {
	for {
		if same, ok := c.same[key]; ok {
			return same
		}
		i := strings.LastIndex(key, "/node_modules/")
		if i < 0 {
			return false
		}
		key = key[:i]
	}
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
	found := differing(b, h)
	for k := range moved(base, head) {
		found = append(found, k)
	}
	for _, k := range found {
		if !changed[k] {
			changed[k] = true
			c.Changed = append(c.Changed, k)
		}
	}
	slices.Sort(c.Changed)
	if isPnpm(head) {
		c.same = map[string]bool{}
		for k := range h {
			c.same[k] = !changed[k]
		}
		linked := map[string]bool{}
		for _, e := range links(head) {
			was, seen := linked[e.Link]
			linked[e.Link] = (!seen || was) && !changed[e.To]
		}
		for k, same := range linked {
			if _, folder := c.same[k]; !folder {
				c.same[k] = same
			}
		}
		c.removed = differing(h, b)
	} else {
		for k := range b {
			if _, ok := h[k]; !ok {
				c.removed = append(c.removed, k)
			}
		}
	}
	c.Removed = len(c.removed)
	for _, p := range opened {
		// Reading package.json is how a package is resolved, not used.
		if k, rest := owner(strings.TrimPrefix(p, root+"/")); changed[k] && rest != "package.json" {
			c.Opened = append(c.Opened, k)
		}
	}
	c.tools = map[string]toolState{}
	for k, e := range h {
		state := toolUnchanged
		if changed[k] {
			state = toolChanged
		}
		for _, n := range binNames(k, e) {
			c.tools[n] = max(c.tools[n], state)
		}
	}
	for _, k := range c.removed {
		for _, n := range binNames(k, b[k]) {
			c.tools[n] = toolChanged
		}
	}
	slices.Sort(c.Opened)
	c.Opened = slices.Compact(c.Opened)
	return c
}
