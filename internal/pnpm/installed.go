package pnpm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Package is one folder pnpm installs under node_modules/.pnpm.
type Package struct {
	// Identity says which code is in the folder: name, version, patch and where it came from. Peer
	// packages are left out, since the same code installed beside other ones is not a change.
	Identity string
}

// Edge is one dependency: who asks, under which name, and the folder it is given.
type Edge struct {
	// From is the folder of the asking package, or an importer's in the project, marked by Importer.
	From     string
	Importer bool
	Name, To string
	// Link is where the dependency is found by the one asking: a link to the folder To.
	Link string
}

type dependencies struct {
	Dependencies         map[string]any `yaml:"dependencies"`
	DevDependencies      map[string]any `yaml:"devDependencies"`
	OptionalDependencies map[string]any `yaml:"optionalDependencies"`
}

// Installed returns the packages a lockfile installs, by their folder below the install root, and
// what depends on what.
func Installed(data []byte) (map[string]Package, []Edge, error) {
	docs, err := readLock(data)
	if err != nil {
		return nil, nil, err
	}
	// An earlier document locks the pinned pnpm itself, which is not installed into the project.
	lock := docs[len(docs)-1]
	out := map[string]Package{}
	dirs, names := map[string]string{}, map[string]string{} // by snapshot
	snapshots := make([]string, 0, len(lock.Snapshots))
	for s := range lock.Snapshots {
		snapshots = append(snapshots, s)
	}
	slices.Sort(snapshots)
	for _, snapshot := range snapshots {
		key := withoutSuffix(snapshot)
		at := strings.LastIndex(key, "@")
		if i := strings.Index(key, "@file:"); i > 0 {
			at = i // a path may hold an @
		}
		entry, ok := lock.Packages[key]
		if at <= 0 || !ok {
			return nil, nil, fmt.Errorf("pnpm-lock.yaml: no package entry for %s", snapshot)
		}
		name, version := key[:at], key[at+1:]
		if v, ok := entry["version"].(string); ok {
			version = v
		}
		resolution, err := json.Marshal(entry["resolution"])
		if err != nil {
			return nil, nil, err
		}
		dir := "node_modules/.pnpm/" + folderName(snapshot) + "/node_modules/" + name
		if _, ok := out[dir]; ok {
			return nil, nil, errors.New("pnpm-lock.yaml: two entries would share the folder " + dir)
		}
		patch := patchHash.FindString(snapshot[len(key):])
		out[dir] = Package{strings.Join([]string{name, version, patch, string(resolution)}, "\n")}
		dirs[snapshot], names[snapshot] = dir, name
	}

	var edges []Edge
	// add records the dependencies in d. A version is the rest of a snapshot's key, or all of it for
	// a dependency installed under another name. One that is neither, such as a linked member, has no
	// folder.
	add := func(from, links string, importer bool, d dependencies) {
		for _, group := range []map[string]any{d.Dependencies, d.DevDependencies, d.OptionalDependencies} {
			for name, v := range group {
				if m, ok := v.(map[string]any); ok { // an importer's: {specifier, version}
					v = m["version"]
				}
				ref, _ := v.(string)
				to, ok := dirs[name+"@"+ref]
				if !ok {
					to, ok = dirs[ref]
				}
				if ok {
					edges = append(edges, Edge{From: from, Importer: importer, Name: name, To: to, Link: links + "/" + name})
				}
			}
		}
	}
	for folder, node := range lock.Importers {
		var d dependencies
		if err := node.Decode(&d); err != nil {
			return nil, nil, fmt.Errorf("pnpm-lock.yaml: importer %s: %w", folder, err)
		}
		links := "node_modules"
		if folder != "." {
			links = folder + "/node_modules"
		}
		add(folder, links, true, d)
	}
	for snapshot, v := range lock.Snapshots {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		var d map[string]json.RawMessage
		if err := json.Unmarshal(b, &d); err != nil {
			return nil, nil, fmt.Errorf("pnpm-lock.yaml: %s: %w", snapshot, err)
		}
		var groups dependencies
		for key, to := range map[string]*map[string]any{"dependencies": &groups.Dependencies, "optionalDependencies": &groups.OptionalDependencies} {
			if raw, ok := d[key]; ok {
				if err := json.Unmarshal(raw, to); err != nil {
					return nil, nil, fmt.Errorf("pnpm-lock.yaml: %s: %w", snapshot, err)
				}
			}
		}
		dir := dirs[snapshot]
		add(dir, strings.TrimSuffix(dir, "/"+names[snapshot]), false, groups)
	}
	return out, edges, nil
}

// withoutSuffix drops the peers and patch from a snapshot's key: the bracketed groups at its end. A
// bracket elsewhere is part of a path.
func withoutSuffix(snapshot string) string {
	for strings.HasSuffix(snapshot, ")") {
		open, depth := -1, 0
		for i := len(snapshot) - 1; i >= 0; i-- {
			if snapshot[i] == ')' {
				depth++
			} else if snapshot[i] == '(' {
				if depth--; depth == 0 {
					open = i
					break
				}
			}
		}
		if open < 0 {
			break
		}
		snapshot = snapshot[:open]
	}
	return snapshot
}

var (
	patchHash     = regexp.MustCompile(`\(patch_hash=[^()]*\)`)
	notInFileName = regexp.MustCompile(`[\\/:*?"<>|#]`)
	parens        = regexp.MustCompile(`\)\(|\(|\)`)
)

// maxFolder is pnpm's default for virtual-store-dir-max-length, which the run keeps.
const maxFolder = 120

// folderName is pnpm's depPathToFilename.
func folderName(snapshot string) string {
	f := notInFileName.ReplaceAllString(snapshot, "+")
	if strings.Contains(f, "(") {
		f = parens.ReplaceAllString(strings.TrimSuffix(f, ")"), "_")
	}
	if len(f) > maxFolder || (f != strings.ToLower(f) && !strings.HasPrefix(f, "file+")) {
		sum := sha256.Sum256([]byte(f))
		f = f[:min(len(f), maxFolder-33)] + "_" + hex.EncodeToString(sum[:])[:32]
	}
	return f
}
