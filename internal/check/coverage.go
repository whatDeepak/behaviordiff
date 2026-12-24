package check

import (
	"cmp"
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
	Loaded  []string // changed packages no test opened, read when loaded directly
	Removed int      // entries only in the base lockfile
	Unknown bool     // a lockfile has no "packages" map, so nothing above is filled in
	removed []string // the keys counted in Removed
	tools   map[string]toolState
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
type lockEntry struct{ version, integrity, resolved, link, name, inBundle, bin string }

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
			out[k] = lockEntry{field(e["version"]), field(e["integrity"]), field(e["resolved"]), field(e["link"]),
				field(e["name"]), field(e["inBundle"]), field(e["bin"])}
		}
	}
	return out, true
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
	for k, e := range h {
		if was, ok := b[k]; ok && was == e {
			continue
		}
		new = append(new, k)
		if _, ok := b[k]; ok {
			old = append(old, k)
		} else if other, ok := elsewhere[name(k)]; ok {
			old = append(old, other)
		}
	}
	if len(new) == 0 {
		return lists
	}
	slices.Sort(old)
	slices.Sort(new)
	return [2][]string{slices.Compact(old), new}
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
			c.removed = append(c.removed, k)
		}
	}
	for _, p := range opened {
		// Reading package.json is how a package is resolved, not used.
		if k, rest := owner(strings.TrimPrefix(p, root+"/")); changed[k] && rest != "package.json" {
			c.Opened = append(c.Opened, k)
		}
	}
	slices.Sort(c.Changed)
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
