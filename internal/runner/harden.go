package runner

// Prefetch is the only step that runs on the host with the network, on files chosen by whoever wrote
// the project (in CI, anyone who can open a pull request). These keep it from reaching outside the
// workspace copy.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// resolverFiles returns the file /etc/resolv.conf points to when it lies outside /etc and /usr (WSL,
// systemd-resolved), so that names resolve inside the prefetch sandbox.
func resolverFiles() []string {
	p, err := filepath.EvalSymlinks("/etc/resolv.conf")
	if err != nil || strings.HasPrefix(p, "/etc/") || strings.HasPrefix(p, "/usr/") {
		return nil
	}
	return []string{p}
}

// dirs returns ws and every directory on the way down to ws/subdir.
func dirs(ws, subdir string) []string {
	out := []string{ws}
	d := ws
	for _, part := range strings.Split(filepath.Clean(subdir), string(filepath.Separator)) {
		if part != "." && part != "" {
			d = filepath.Join(d, part)
			out = append(out, d)
		}
	}
	return out
}

// checkSubdir refuses a subdir that leaves the workspace, directly or through a symlink.
func checkSubdir(ws, subdir string) error {
	if subdir != "" && !filepath.IsLocal(subdir) {
		return fmt.Errorf("subdir %s must be a relative path inside the project", subdir)
	}
	for _, d := range dirs(ws, subdir)[1:] {
		st, err := os.Lstat(d)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return fmt.Errorf("%s is not a directory (symlinks are refused)", d)
		}
	}
	return nil
}

// checkNoSymlinks refuses a subdir, package.json or lockfile that is a symlink.
func checkNoSymlinks(ws, subdir string) error {
	if err := checkSubdir(ws, subdir); err != nil {
		return err
	}
	for _, name := range []string{"package.json", "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "pnpm-workspace.yaml"} {
		p := filepath.Join(ws, subdir, name)
		st, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file (symlinks are refused)", p)
		}
	}
	return nil
}

// dropNpmrc removes the project's .npmrc files from the run's copy of it. One can steer the
// prefetch, and can stop install scripts or tests from running while npm still reports success.
func dropNpmrc(ws, subdir string) error {
	for _, d := range dirs(ws, subdir) {
		if err := os.Remove(filepath.Join(d, ".npmrc")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// supportsAllowGit reports whether this npm version knows --allow-git (11.10 or later). An older one
// ignores the flag with a warning and would fetch git dependencies.
func supportsAllowGit(version string) bool {
	parts := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (major > 11 || major == 11 && minor >= 10)
}
