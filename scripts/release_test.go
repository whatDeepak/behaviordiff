// Package scripts tests the release build and the install script.
package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The install script installs what the release build made, and nothing when the download does not
// match its checksum.
func TestReleaseInstalls(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl not installed")
	}
	dist := t.TempDir()
	if out, err := exec.Command("sh", "release.sh", "v9.9.9", dist).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	install := func(dir string) (string, error) {
		cmd := exec.Command("sh", "../install.sh")
		cmd.Env = append(os.Environ(), "BEHAVIORDIFF_BASE_URL=file://"+dist, "BEHAVIORDIFF_INSTALL_DIR="+dir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	dir := filepath.Join(t.TempDir(), "bin")
	if out, err := install(dir); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command(filepath.Join(dir, "behaviordiff"), "version").Output(); err != nil || string(out) != "v9.9.9\n" {
		t.Errorf("installed version: %q, %v", out, err)
	}

	name := filepath.Join(dist, "behaviordiff_linux_amd64.tar.gz")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("x")
	f.Close()
	dir = filepath.Join(t.TempDir(), "bin")
	out, err := install(dir)
	if err == nil || !strings.Contains(out, "checksum") {
		t.Errorf("tampered download: %v, %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "behaviordiff")); err == nil {
		t.Error("a download that does not match was installed")
	}
}
