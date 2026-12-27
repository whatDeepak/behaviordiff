package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/pnpm"
)

// Members returns a workspace's member folders, relative to the lockfile: the packages it lists
// outside node_modules, when the package.json beside it declares workspaces. Whoever wrote the
// lockfile chose these paths, so one that is not a plain path below it is refused.
func Members(packageJSON, lockfile []byte) ([]string, error) {
	// Maps, so that keys are matched exactly, as npm matches them.
	var manifest, top, packages map[string]json.RawMessage
	if err := json.Unmarshal(withoutBOM(packageJSON), &manifest); err != nil {
		return nil, fmt.Errorf("package.json: %w", err)
	}
	if _, ok := manifest["workspaces"]; !ok {
		return nil, nil
	}
	if json.Unmarshal(lockfile, &top) != nil || json.Unmarshal(top["packages"], &packages) != nil {
		return nil, nil // coverage reports a lockfile it cannot read
	}
	var out []string
	for k := range packages {
		if k == "" || slices.Contains(strings.Split(k, "/"), "node_modules") {
			continue
		}
		if !filepath.IsLocal(k) || path.Clean(k) != k || k == "." {
			return nil, fmt.Errorf("workspace member %q is not a path inside the project", k)
		}
		out = append(out, k)
	}
	slices.Sort(out)
	return out, nil
}

// MembersOf returns the members named by a lockfile of either kind.
func MembersOf(lockfile string, packageJSON, data []byte) ([]string, error) {
	if isPnpm(lockfile) {
		return pnpm.Members(data)
	}
	return Members(packageJSON, data)
}

// withoutBOM drops a byte order mark, which npm accepts and encoding/json does not.
func withoutBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\ufeff")) }

// manifestFile reports whether there is a package.json at p, and refuses one reached through a
// symlink or that is not a regular file.
func manifestFile(p string) (bool, error) {
	st, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, fmt.Errorf("%s is not a regular file (symlinks are refused)", p)
	}
	return true, NoSymlinks(p)
}

// workspaceOverlay adds the members' package.json files to each side's overlay, as overlay and
// sameTests do for the root's, and returns every member of either side. packageJSON is each side's
// root manifest, "" for the project's own.
func workspaceOverlay(o Options, files [2]map[string]string, packageJSON [2]string) ([]string, error) {
	project := filepath.Join(o.Runner.ProjectRoot, o.Runner.Subdir)
	locks := [2]string{o.Base, o.Head}
	var members [2][]string
	baseListed := map[string]json.RawMessage{}
	for i, lock := range locks {
		pj := packageJSON[i]
		if pj == "" {
			pj = filepath.Join(project, "package.json")
		}
		if ok, err := manifestFile(pj); err != nil || !ok {
			if err != nil {
				return nil, err
			}
			continue // checkTree reports it
		}
		manifest, err := os.ReadFile(pj)
		if err != nil {
			return nil, err
		}
		b, err := os.ReadFile(lock)
		if err != nil {
			return nil, err
		}
		if members[i], err = MembersOf(lock, manifest, b); err != nil {
			return nil, err
		}
		if i == 0 && isPnpm(lock) {
			// The root is listed too, so that a base without members still counts as read.
			baseListed["."] = nil
			for _, m := range members[0] {
				baseListed[m] = nil
			}
		} else if i == 0 {
			var top map[string]json.RawMessage
			if json.Unmarshal(b, &top) == nil {
				_ = json.Unmarshal(top["packages"], &baseListed)
			}
		}
	}

	all := slices.Concat(members[0], members[1])
	slices.Sort(all)
	all = slices.Compact(all)
	for n, m := range all {
		rel := filepath.Join(o.Runner.Subdir, m, "package.json")
		// beside is the manifest next to a side's lockfile, if that side lists the member.
		beside := func(i int) (string, error) {
			if !slices.Contains(members[i], m) {
				return "", nil
			}
			p, err := filepath.Abs(filepath.Join(filepath.Dir(locks[i]), m, "package.json"))
			if err != nil {
				return "", err
			}
			ok, err := manifestFile(p)
			if !ok {
				p = ""
			}
			return p, err
		}
		head, err := beside(1)
		if err != nil {
			return nil, err
		}
		if head != "" {
			files[1][rel] = head
		} else if slices.Contains(members[1], m) {
			head = filepath.Join(project, m, "package.json")
			if ok, err := manifestFile(head); err != nil || !ok {
				return nil, cmpErr(err, fmt.Errorf("workspace member %s has no package.json", m))
			}
		}
		base, err := beside(0)
		if err != nil {
			return nil, err
		}
		switch {
		case base == "":
			if _, listed := baseListed[m]; !listed && len(baseListed) > 0 {
				files[0][rel] = "" // added by the change
			}
		case head == "":
			files[0][rel] = base
		default:
			old, err := mergeManifests(o.OutDir, fmt.Sprintf("old-member-%d.json", n), base, head)
			if err != nil {
				return nil, fmt.Errorf("workspace member %s: %w", m, err)
			}
			files[0][rel] = old
		}
	}
	return all, nil
}

func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
