package sandbox

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"syscall"
)

// These bound the reading of a home that package code has had write access to. A file larger than
// maxHashed is not read, as a script can leave a huge sparse one: its change time stands in for its
// content, which package code cannot set back.
const (
	maxEntries   = 10000
	maxHashed    = 16 << 20
	maxHashedAll = 256 << 20
)

type entry struct {
	mode  fs.FileMode // type and permissions
	size  int64
	hash  [sha256.Size]byte
	link  string
	ctime syscall.Timespec // only for a file too large to hash
}

// Snapshot is what the fake home holds: every file, link and special file, by path relative to it.
// Folders are not listed, and neither is npm's cache.
type Snapshot map[string]entry

// TakeSnapshot reads home. It never follows a link and only opens regular files. Which files it
// hashes depends on the home alone, so any two snapshots compare. An error means part of the home
// could not be read; the rest is still returned.
func TakeSnapshot(home string) (Snapshot, error) {
	s := Snapshot{}
	var problem error
	note := func(err error) {
		if problem == nil {
			problem = err
		}
	}
	n, hashed := 0, int64(0)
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
		switch {
		case e.mode&fs.ModeSymlink != 0:
			if e.link, err = os.Readlink(p); err != nil {
				note(err)
			}
		case e.mode.IsRegular() && e.size > maxHashed:
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				e.ctime = st.Ctim
			}
		case e.mode.IsRegular():
			if hashed += e.size; hashed > maxHashedAll {
				note(fmt.Errorf("more than %d bytes to compare in the home", maxHashedAll))
			} else if e.hash, err = hashFile(p, e.size); err != nil {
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

// hashFile hashes the first size bytes of a regular file. It refuses a link and does not wait on a
// pipe, in case the file was swapped after it was listed.
func hashFile(p string, size int64) (sum [sha256.Size]byte, err error) {
	f, err := os.OpenFile(p, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return sum, err
	} else if !info.Mode().IsRegular() {
		return sum, fmt.Errorf("%s is no longer a regular file", p)
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, size)); err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	return sum, nil
}

// Describe says what is at p without following a symlink there: absent, its mode and, for a regular
// file, a hash of its content.
func Describe(p string) string {
	info, err := os.Lstat(p)
	if err != nil {
		return ""
	}
	if !info.Mode().IsRegular() {
		return info.Mode().String()
	}
	if info.Size() > maxHashed {
		return fmt.Sprintf("%s %d", info.Mode(), info.Size())
	}
	sum, err := hashFile(p, info.Size())
	if err != nil {
		return "unreadable"
	}
	return fmt.Sprintf("%s %d %x", info.Mode(), info.Size(), sum)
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
