package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Tools is where the sandbox gets node and npm.
type Tools struct {
	Bin    string   // goes first on the sandbox's PATH and holds node and npm
	Mounts []string // host directories mounted read-only for them, beyond /usr and /etc
}

// FindTools uses the tool root if one is given, and otherwise the Node install that the node on PATH
// belongs to.
func FindTools(toolRoot string) (Tools, error) {
	if toolRoot != "" {
		root, err := filepath.Abs(toolRoot)
		if err != nil {
			return Tools{}, err
		}
		return Tools{Bin: filepath.Join(root, "node_modules", ".bin"), Mounts: []string{root}}, nil
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return Tools{}, errors.New("node is not on PATH: install Node, or pass --tool-root")
	}
	// Asked rather than followed: version managers put a shim on PATH.
	ask := exec.Command(node, "-p", "process.execPath")
	ask.Dir = "/" // no project's version settings can apply
	b, err := ask.Output()
	if err != nil {
		return Tools{}, fmt.Errorf("%s did not run: %w", node, err)
	}
	real, err := filepath.EvalSymlinks(strings.TrimSpace(string(b)))
	if err != nil {
		return Tools{}, err
	}
	bin := filepath.Dir(real)
	prefix := filepath.Dir(bin)
	npm, err := filepath.EvalSymlinks(filepath.Join(bin, "npm"))
	if filepath.Base(bin) != "bin" || err != nil || !(within("/usr", npm) || within(prefix, npm)) {
		return Tools{}, fmt.Errorf("%s has no npm of its own beside it: pass --tool-root", real)
	}
	if within("/usr", prefix) {
		return Tools{Bin: bin}, nil // already mounted
	}
	// Only these parts: etc may hold a global npmrc with tokens.
	t := Tools{Bin: bin}
	home, err := os.UserHomeDir()
	if err != nil {
		return Tools{}, err
	}
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = h
	}
	for _, name := range []string{"bin", "lib", "include"} {
		dir := filepath.Join(prefix, name)
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		// ~/.local is shared with other programs, so it is as private as the home.
		local := filepath.Join(home, ".local")
		if l, err := filepath.EvalSymlinks(local); err == nil {
			local = l
		}
		if within(prefix, home) || within(resolved, home) || prefix == local || resolved == filepath.Join(local, name) || resolved == filepath.Join(home, ".local", name) {
			return Tools{}, fmt.Errorf("using the Node install at %s would show your home directory to the tests: pass --tool-root", prefix)
		}
		t.Mounts = append(t.Mounts, dir)
	}
	if !within("/usr", npm) && !slices.ContainsFunc(t.Mounts, func(dir string) bool {
		resolved, err := filepath.EvalSymlinks(dir)
		return err == nil && within(resolved, npm)
	}) {
		return Tools{}, fmt.Errorf("the npm of %s is outside its bin, lib and include: pass --tool-root", real)
	}
	return t, nil
}

// within says whether p is dir or below it.
func within(dir, p string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// NpmVersion asks the npm in t for its version, from a directory where no project .npmrc applies.
func NpmVersion(ctx context.Context, t Tools, home string) (string, error) {
	cmd := exec.CommandContext(ctx, filepath.Join(t.Bin, "npm"), "--version")
	cmd.Dir, cmd.Env = "/", []string{"PATH=" + t.Bin + ":" + basePath, "HOME=" + home}
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("npm --version: %w", err)
	}
	v := strings.TrimSpace(string(b))
	if !supportsAllowGit(v) {
		return v, fmt.Errorf("npm %s is too old: 11.10 or later is needed to refuse git dependencies", v)
	}
	return v, nil
}
