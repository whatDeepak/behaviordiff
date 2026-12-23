package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCleanWorkKeepsEvidenceOnly(t *testing.T) {
	out := t.TempDir()
	keep := []string{"trace.txt", "stdout.txt", "stderr.txt", "meta.json", "prefetch.log"}
	drop := []string{"ws/node_modules/x/index.js", "home/.aws/credentials", "prefetch-home/.npm/a"}
	for _, f := range append(append([]string{}, keep...), drop...) {
		p := filepath.Join(out, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(f), 0o644)
	}
	cleanWork(out)
	for _, f := range keep {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s must be kept", f)
		}
	}
	for _, d := range []string{"ws", "home", "prefetch-home"} {
		if _, err := os.Stat(filepath.Join(out, d)); err == nil {
			t.Errorf("%s must be removed", d)
		}
	}
}

func TestCopyTreeSkipsGitAndNodeModules(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, f := range []string{"package.json", "test/a.js", ".git/HEAD", "node_modules/x/index.js", "old/package.json"} {
		p := filepath.Join(src, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(f), 0o644)
	}
	os.Symlink("package.json", filepath.Join(src, "link"))
	if err := copyTree(src, dst, ""); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"package.json", "test/a.js", "old/package.json", "link"} {
		if _, err := os.Lstat(filepath.Join(dst, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	for _, f := range []string{".git", "node_modules"} {
		if _, err := os.Stat(filepath.Join(dst, f)); err == nil {
			t.Errorf("%s should not be copied", f)
		}
	}
}
