package sandbox

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

func TestSnapshotReportsWhatChanged(t *testing.T) {
	home := t.TempDir()
	at := func(p string) string { return filepath.Join(home, p) }
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"same", "edited", "grown", "mode", "gone", "linked"} {
		must(write(at(p), "abc", 0o644))
	}
	must(os.Symlink("same", at("link")))
	before, err := TakeSnapshot(home, nil)
	must(err)

	must(os.WriteFile(at("edited"), []byte("abd"), 0o644))
	must(os.WriteFile(at("grown"), []byte("abcd"), 0o644))
	must(os.Chmod(at("mode"), 0o755))
	must(os.Remove(at("gone")))
	must(os.Remove(at("linked")))
	must(os.Symlink("same", at("linked")))
	must(os.Remove(at("link")))
	must(os.Symlink("edited", at("link")))
	must(write(at("new/deep"), "x", 0o644))
	must(syscall.Mkfifo(at("pipe"), 0o600)) // opening it would block
	must(write(at(".npm/log"), "x", 0o644))
	must(os.Mkdir(at("empty"), 0o755))

	after, err := TakeSnapshot(home, before)
	must(err)
	want := []string{"edited", "gone", "grown", "link", "linked", "mode", "new/deep", "pipe"}
	if got := Changed(before, after, true); !slices.Equal(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestSnapshotSaysWhenItIsIncomplete(t *testing.T) {
	home := t.TempDir()
	if err := write(filepath.Join(home, "hidden/.bashrc"), "x", 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := TakeSnapshot(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(home, "hidden"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(home, "hidden"), 0o755)
	after, err := TakeSnapshot(home, before)
	if os.Geteuid() != 0 && err == nil {
		t.Error("an unreadable folder was not reported")
	}
	if got := Changed(before, after, false); len(got) != 0 {
		t.Errorf("unread files reported as removed: %q", got)
	}
}
