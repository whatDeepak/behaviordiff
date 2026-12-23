package sandbox

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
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
	before, err := TakeSnapshot(home)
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

	after, err := TakeSnapshot(home)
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
	before, err := TakeSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(home, "hidden"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(home, "hidden"), 0o755)
	after, err := TakeSnapshot(home)
	if os.Geteuid() != 0 && err == nil {
		t.Error("an unreadable folder was not reported")
	}
	if got := Changed(before, after, false); len(got) != 0 {
		t.Errorf("unread files reported as removed: %q", got)
	}
}

// A file can be swapped between being listed and being opened, if a killed sandbox is still exiting.
func TestHashingNeverFollowsALinkOrBlocks(t *testing.T) {
	dir := t.TempDir()
	pipe, link := filepath.Join(dir, "pipe"), filepath.Join(dir, "link")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/zero", link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{pipe, link} {
		done := make(chan error, 1)
		go func() {
			_, err := hashFile(p, 3)
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s was hashed", p)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("hashing %s did not return", p)
		}
	}
}

// A script can leave a huge sparse file behind; describing it must not read it all.
func TestDescribeDoesNotReadHugeFiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, 1<<40); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- Describe(p) }()
	select {
	case got := <-done:
		if got == "" {
			t.Error("reported absent")
		}
	case <-time.After(2 * time.Second):
		t.Error("still reading")
	}
}

// A file too large to hash, rewritten without changing its size, is still a change.
func TestSnapshotSeesALargeFileRewritten(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "big")
	if err := write(p, "", 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(p, maxHashed+1); err != nil {
		t.Fatal(err)
	}
	before, err := TakeSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond) // past the file system's clock step
	f, err := os.OpenFile(p, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("x")
	f.Close()
	after, err := TakeSnapshot(home)
	if err != nil {
		t.Fatal(err)
	}
	if got := Changed(before, after, true); !slices.Equal(got, []string{"big"}) {
		t.Errorf("got %q", got)
	}
}
