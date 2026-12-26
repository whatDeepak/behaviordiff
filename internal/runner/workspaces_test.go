package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTreeSkipsMembersNodeModules(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	put(t, filepath.Join(src, "app/packages/a/node_modules/x/index.js"), "stale")
	put(t, filepath.Join(src, "app/packages/a/index.js"), "")
	if err := copyTree(src, dst, "app", "packages/a"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dst, "app/packages/a/node_modules")) || !exists(filepath.Join(dst, "app/packages/a/index.js")) {
		t.Error("a member's installed packages must not be copied, and its own files must be")
	}
}

// A member only the base has is put back, and never through a symlink the project planted.
func TestOverlayCreatesFoldersAndNeverFollowsOne(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	src := filepath.Join(t.TempDir(), "package.json")
	put(t, src, "{}")
	if err := applyOverlay(ws, map[string]string{"packages/gone/package.json": src}); err != nil || !exists(filepath.Join(ws, "packages/gone/package.json")) {
		t.Fatalf("missing folder: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, "packages/link")); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(outside, "keep"), "x")
	for _, rel := range []string{"packages/link/package.json", "packages/link/deeper/package.json", "packages/link/keep", "../x"} {
		for _, from := range []string{src, ""} {
			if err := applyOverlay(ws, map[string]string{rel: from}); err == nil {
				t.Errorf("%s (from %q) was accepted", rel, from)
			}
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Errorf("outside the workspace: %v", entries)
	}
	// Removing what is not there is fine, and creates nothing.
	if err := applyOverlay(ws, map[string]string{"packages/none/package.json": ""}); err != nil || exists(filepath.Join(ws, "packages/none")) {
		t.Errorf("remove of a missing file: %v", err)
	}
}
