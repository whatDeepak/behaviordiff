package sandbox

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// maxEntries bounds the walk of a home that package code has had write access to.
const maxEntries = 10000

type entry struct {
	mode fs.FileMode // type and permissions
	size int64
	hash [sha256.Size]byte
	link string
}

// Snapshot is what the fake home holds: every file, link and special file, by path relative to it.
// Folders are not listed, and neither is npm's cache.
type Snapshot map[string]entry

// TakeSnapshot reads home. It never follows a link and only opens regular files. Given the snapshot
// from before the run, it hashes a file only if size and mode could still match, so a huge new file
// costs nothing. An error means part of the home could not be read; the rest is still returned.
func TakeSnapshot(home string, before Snapshot) (Snapshot, error) {
	s := Snapshot{}
	var problem error
	note := func(err error) {
		if problem == nil {
			problem = err
		}
	}
	n := 0
	err := filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			note(err)
			return nil
		}
		rel, err := filepath.Rel(home, p)
		if err != nil {
			return err
		}
		if rel == ".npm" && d.IsDir() {
			return fs.SkipDir
		}
		if n++; n > maxEntries {
			note(fmt.Errorf("more than %d entries in the home", maxEntries))
			return fs.SkipAll
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			note(err)
			return nil
		}
		e := entry{mode: info.Mode(), size: info.Size()}
		old, had := before[rel]
		switch {
		case e.mode&fs.ModeSymlink != 0:
			if e.link, err = os.Readlink(p); err != nil {
				note(err)
			}
		case e.mode.IsRegular() && (before == nil || had && old.size == e.size && old.mode == e.mode):
			if e.hash, err = hashFile(p); err != nil {
				note(err)
			}
		}
		s[rel] = e
		return nil
	})
	if err != nil {
		note(err)
	}
	return s, problem
}

func hashFile(p string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(p)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	return sum, nil
}

// Changed lists, sorted, what was added, changed or removed. When after is incomplete, a missing
// entry may only be unread, so removals are left out.
func Changed(before, after Snapshot, complete bool) []string {
	var out []string
	for p, e := range after {
		if old, ok := before[p]; !ok || old != e {
			out = append(out, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok && complete {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}
