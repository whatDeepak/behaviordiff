package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Needs a real npm: BDIFF_TOOL_ROOT=$HOME/.local/bdiff-node. Every "host" file is a throwaway.
func TestPrefetchCannotReachHostFiles(t *testing.T) {
	root := os.Getenv("BDIFF_TOOL_ROOT")
	if root == "" {
		t.Skip("set BDIFF_TOOL_ROOT to run")
	}
	bin := filepath.Join(root, "node_modules", ".bin")
	d := t.TempDir()
	// lockfile writes package.json and its lockfile the way a pull request author would.
	lockfile := func(t *testing.T, project, pkg string) {
		put(t, filepath.Join(project, "package.json"), pkg)
		c := exec.Command(filepath.Join(bin, "npm"), "install", "--package-lock-only", "--ignore-scripts", "--cache", filepath.Join(d, "c"))
		c.Dir, c.Env = project, []string{"PATH=" + bin + ":" + basePath, "HOME=" + d}
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("lockfile: %v %s", err, b)
		}
	}

	t.Run("no write outside", func(t *testing.T) {
		victim := filepath.Join(d, "victim")
		put(t, filepath.Join(victim, "package.json"), `{"name":"x","version":"1.0.0","bin":{"a":"f.sh"}}`)
		put(t, filepath.Join(victim, "f.sh"), "#!/bin/sh\r\necho hi\r\n")
		os.Chmod(filepath.Join(victim, "f.sh"), 0o600)
		// Two levels below d, like the workspace copy (out1/ws), so ../../victim names the same file in both.
		project := filepath.Join(d, "a", "p1")
		lockfile(t, project, `{"name":"p","version":"1.0.0","scripts":{"test":"true"},"dependencies":{"x":"file:../../victim"}}`)
		// The result does not matter, only that the host file is untouched.
		_, _ = Run(context.Background(), Options{ProjectRoot: project, OutDir: filepath.Join(d, "out1"), ToolRoot: root})
		st, _ := os.Stat(filepath.Join(victim, "f.sh"))
		b, _ := os.ReadFile(filepath.Join(victim, "f.sh"))
		if st.Mode().Perm() != 0o600 || string(b) != "#!/bin/sh\r\necho hi\r\n" {
			t.Errorf("host file changed: mode %o %q", st.Mode().Perm(), b)
		}
	})

	t.Run("no read outside", func(t *testing.T) {
		secret := filepath.Join(d, "secret")
		put(t, filepath.Join(secret, "package", "package.json"), `{"name":"s","version":"1.0.0"}`)
		put(t, filepath.Join(secret, "package", "data"), "host data")
		if b, err := exec.Command("tar", "-C", secret, "-czf", secret+".tgz", "package").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
		project := filepath.Join(d, "p2")
		lockfile(t, project, `{"name":"p","version":"1.0.0","scripts":{"test":"true"},"dependencies":{"s":"file:`+secret+`.tgz"}}`)
		out := filepath.Join(d, "out2")
		_, _ = Run(context.Background(), Options{ProjectRoot: project, OutDir: out, ToolRoot: root, KeepWork: true})
		if _, err := os.Stat(filepath.Join(out, "ws", "node_modules", "s", "data")); err == nil {
			t.Error("a host file was unpacked into the workspace")
		}
	})
}
