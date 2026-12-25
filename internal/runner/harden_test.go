package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A committed node_modules symlink would make npm ci install, and delete, outside the workspace.
func TestCopyTreeSkipsNodeModulesSymlink(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, filepath.Join(src, "package.json"), "{}")
	os.Symlink(t.TempDir(), filepath.Join(src, "node_modules"))
	if err := copyTree(src, dst, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "node_modules")); err == nil {
		t.Fatal("node_modules symlink was copied")
	}
}

func TestCheckNoSymlinks(t *testing.T) {
	outside := t.TempDir()
	put(t, filepath.Join(outside, "package.json"), "{}")
	ws := t.TempDir()
	put(t, filepath.Join(ws, "ok", "package.json"), "{}")
	if err := checkNoSymlinks(ws, "ok"); err != nil {
		t.Fatal(err)
	}
	os.Symlink(outside, filepath.Join(ws, "dirlink"))
	for _, name := range []string{"package.json", "package-lock.json", "npm-shrinkwrap.json"} {
		os.MkdirAll(filepath.Join(ws, name+".d"), 0o755)
		os.Symlink(filepath.Join(outside, "package.json"), filepath.Join(ws, name+".d", name))
	}
	for _, sub := range []string{"dirlink", "package.json.d", "package-lock.json.d", "npm-shrinkwrap.json.d", "../x"} {
		if err := checkNoSymlinks(ws, sub); err == nil {
			t.Errorf("%s: no error", sub)
		}
	}
}

func TestDropNpmrcRemovesEveryLevelAndOnlyTheLink(t *testing.T) {
	ws, outside := t.TempDir(), filepath.Join(t.TempDir(), "npmrc")
	root, sub := filepath.Join(ws, ".npmrc"), filepath.Join(ws, "a", "b", ".npmrc")
	put(t, outside, "keep")
	put(t, sub, "registry=http://x.invalid")
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	if err := dropNpmrc(ws, "a/b"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{root, sub} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s still there", p)
		}
	}
	if b, _ := os.ReadFile(outside); string(b) != "keep" {
		t.Errorf("the link's target changed: %q", b)
	}
}

func TestSupportsAllowGit(t *testing.T) {
	for v, want := range map[string]bool{"11.10.0": true, "11.21.3\n": true, "12.0.0": true, "11.9.0": false, "10.9.2": false, "": false, "x": false} {
		if got := supportsAllowGit(v); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

// Needs a real npm: BDIFF_TOOL_ROOT=$HOME/.local/bdiff-node. The git dependency is a local, empty package.
func TestPrefetchRefusesGitDependencies(t *testing.T) {
	root := os.Getenv("BDIFF_TOOL_ROOT")
	if root == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run")
	}
	d := t.TempDir()
	dep, project := filepath.Join(d, "dep"), filepath.Join(d, "project")
	put(t, filepath.Join(dep, "package.json"), `{"name":"gitdep","version":"1.0.0"}`)
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "x"}} {
		c := exec.Command("git", args...)
		c.Dir = dep
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, b)
		}
	}
	put(t, filepath.Join(project, "package.json"), `{"name":"p","version":"1.0.0","scripts":{"test":"true"},"dependencies":{"gitdep":"git+file://`+dep+`"}}`)
	lock := exec.Command(filepath.Join(root, "node_modules/.bin/npm"), "install", "--package-lock-only", "--ignore-scripts", "--allow-git=all", "--cache", filepath.Join(d, "c"))
	lock.Dir = project
	lock.Env = []string{"PATH=" + filepath.Join(root, "node_modules/.bin") + ":" + basePath, "HOME=" + d}
	if b, err := lock.CombinedOutput(); err != nil {
		t.Fatalf("lockfile: %v %s", err, b)
	}
	_, err := Run(context.Background(), Options{ProjectRoot: project, OutDir: filepath.Join(d, "out"), ToolRoot: root})
	if err == nil || !strings.Contains(err.Error(), "prefetch failed") {
		t.Fatalf("err=%v", err)
	}
	log, _ := os.ReadFile(filepath.Join(d, "out", "prefetch.log"))
	if !strings.Contains(string(log), "EALLOWGIT") {
		t.Fatalf("not refused for git:\n%s", log)
	}
}

// Found on real projects: tests execute fixture scripts and load fixtures committed under node_modules.
func TestCopyTreeKeepsExecutableBitAndNestedFixtures(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, filepath.Join(src, "test", "bin.js"), "#!/usr/bin/env node\n")
	os.Chmod(filepath.Join(src, "test", "bin.js"), 0o755)
	put(t, filepath.Join(src, "test", "fixtures", "node_modules", "x.css"), "a{}")
	put(t, filepath.Join(src, "node_modules", "installed", "i.js"), "")
	put(t, filepath.Join(src, "app", "node_modules", "installed", "i.js"), "")
	// npm leaves this file in any node_modules it installed; a committed fixture has none.
	put(t, filepath.Join(src, "lib", "node_modules", ".package-lock.json"), "{}")
	os.Symlink(t.TempDir(), filepath.Join(src, "test", "node_modules"))
	if err := copyTree(src, dst, "app"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dst, "test", "bin.js")); err != nil || st.Mode()&0o111 == 0 {
		t.Error("executable bit lost")
	}
	if _, err := os.Stat(filepath.Join(dst, "test", "fixtures", "node_modules", "x.css")); err != nil {
		t.Error("committed fixture under a nested node_modules was not copied")
	}
	for _, gone := range []string{"node_modules", "app/node_modules", "test/node_modules", "lib/node_modules"} {
		if _, err := os.Lstat(filepath.Join(dst, gone)); err == nil {
			t.Errorf("%s was copied", gone)
		}
	}
}
