package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/check"
)

// currentDir is the working directory by its real path: a lockfile reached through a symlink is
// refused, and nobody typed this path.
func currentDir() (string, error) {
	d, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(d)
}

// baseFromRef writes the lockfile called lockName and the package.json that ref holds for dir into
// out, with a workspace's member manifests and pnpm's workspace file, and returns the lockfile's path.
// Unless the lockfile was chosen by name, ref must not hold the other package manager's.
func baseFromRef(project, dir, ref, out, lockName string, chosen bool) (string, error) {
	git := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	}
	// A project can hold files that make git treat a folder as a repository of its own and answer
	// for the base commit. It cannot hold a .git folder.
	gitDir, err := git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", fmt.Errorf("%s is not in a git repository", dir)
	}
	if d := strings.TrimSpace(string(gitDir)); !strings.Contains(d+"/", "/.git/") {
		return "", fmt.Errorf("git would take %s for a repository, which has no .git folder: refused", d)
	}
	// Nor may a repository nested in the project, such as a submodule, answer for it.
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("%s is not in the working tree of a git repository", dir)
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return "", err
	}
	if t := strings.TrimSpace(string(top)); abs != t && !strings.HasPrefix(abs, strings.TrimSuffix(t, "/")+"/") {
		return "", fmt.Errorf("%s is a repository of its own inside the project (a submodule?): pass it as --project", t)
	}
	var sha string
	if !strings.HasPrefix(ref, "-") { // git would read it as an option
		b, err := git("rev-parse", "--verify", "--quiet", ref+"^{commit}")
		if err == nil {
			sha = strings.TrimSpace(string(b))
		}
	}
	if sha == "" {
		return "", fmt.Errorf("%s is not a commit in the git repository at %s", ref, dir)
	}
	// "./" makes git resolve the path from dir, not from the repository root.
	isPnpm := lockName == "pnpm-lock.yaml"
	if _, err := git("cat-file", "-e", sha+":./npm-shrinkwrap.json"); err == nil && !isPnpm {
		return "", fmt.Errorf("%s has npm-shrinkwrap.json, which is not supported", ref)
	}
	// A project changing package manager may have had the new one's lockfile lying there, unused.
	others := []string{"pnpm-lock.yaml"}
	if isPnpm {
		others = []string{"package-lock.json", "npm-shrinkwrap.json"}
	}
	for _, other := range others {
		if _, err := git("cat-file", "-e", sha+":./"+other); err == nil && !chosen {
			return "", fmt.Errorf("%s has %s: the package manager may have changed, which cannot be compared (name the lockfile that was installed with --head)", ref, other)
		}
	}
	save := func(name string) ([]byte, error) {
		b, err := git("cat-file", "blob", sha+":./"+name)
		if err != nil {
			return nil, fmt.Errorf("%s has no %s there", ref, name)
		}
		p := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		return b, os.WriteFile(p, b, 0o644)
	}
	if !isPnpm {
		lockName = "package-lock.json"
	}
	lock, err := save(lockName)
	if err != nil {
		return "", err
	}
	manifest, err := save("package.json")
	if err != nil {
		return "", err
	}
	if isPnpm {
		if _, err := git("cat-file", "-e", sha+":./pnpm-workspace.yaml"); err == nil {
			if _, err := save("pnpm-workspace.yaml"); err != nil {
				return "", err
			}
		}
	}
	members, err := check.MembersOf(lockName, manifest, lock)
	if err != nil {
		return "", fmt.Errorf("%s: %w", ref, err)
	}
	for _, m := range members {
		if _, err := save(m + "/package.json"); err != nil {
			return "", err
		}
	}
	return filepath.Join(out, lockName), nil
}

func sameFile(a, b string) (bool, error) {
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	// Lstat: a symlink here could name any host file.
	if st, err := os.Lstat(b); err != nil || !st.Mode().IsRegular() {
		return false, fmt.Errorf("lockfile %s is not a regular file", b)
	}
	y, err := os.ReadFile(b)
	// A Windows checkout ends lines with CRLF where git keeps LF. JSON escapes a line break inside
	// a string, so dropping the CR cannot make two different lockfiles equal.
	lf := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	return bytes.Equal(lf(x), lf(y)), err
}
