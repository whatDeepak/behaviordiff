package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTreeSkipsGitAndNodeModules(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, f := range []string{"package.json", "test/a.js", ".git/HEAD", "node_modules/x/index.js", "old/package.json"} {
		p := filepath.Join(src, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(f), 0o644)
	}
	os.Symlink("package.json", filepath.Join(src, "link"))
	if err := copyTree(src, dst); err != nil {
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
