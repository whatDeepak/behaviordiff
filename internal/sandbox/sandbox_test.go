package sandbox

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func cfg() Config {
	return Config{
		Workspace: "/scratch/ws", Home: "/scratch/home", ToolDirs: []string{"/opt/node"},
		Subdir: "old", Env: map[string]string{"HOME": HomeDir, "B": "2", "A": "1"},
		Command: []string{"npm", "test"},
	}
}

func TestArgsIsolation(t *testing.T) {
	a := Args(cfg())
	for _, want := range []string{"--unshare-net", "--unshare-user", "--unshare-pid", "--clearenv", "--die-with-parent"} {
		if !slices.Contains(a, want) {
			t.Errorf("missing %s", want)
		}
	}
	// Only these host paths may be mounted: /usr, /etc, the tool dir, the workspace and the fake home.
	allowed := map[string]bool{"/usr": true, "/etc": true, "/opt/node": true, "/scratch/ws": true, "/scratch/home": true}
	for i, x := range a {
		if x == "--ro-bind" || x == "--bind" {
			if !allowed[a[i+1]] {
				t.Errorf("unexpected host mount %s", a[i+1])
			}
		}
	}
	joined := strings.Join(a, " ")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"/mnt", home, "--share-net", "--bind / /"} {
		if strings.Contains(joined, bad) {
			t.Errorf("args contain %q", bad)
		}
	}
	if !strings.HasSuffix(joined, "--chdir /project/work/old -- npm test") {
		t.Errorf("tail: %s", joined)
	}
}

func TestArgsEnvIsSorted(t *testing.T) {
	a := Args(cfg())
	ia, ib, ih := slices.Index(a, "A"), slices.Index(a, "B"), slices.Index(a, "HOME")
	if !(ia < ib && ib < ih) {
		t.Errorf("env not sorted: %v", a)
	}
}

func TestStraceArgsWrapBwrap(t *testing.T) {
	a := StraceArgs("/out/trace.txt", "/usr/bin/bwrap", cfg())
	if a[0] != "-f" || !slices.Contains(a, "-y") || !slices.Contains(a, "--decode-pids=pidns") || !slices.Contains(a, "trace=%process,%network,%file,fchdir,unshare") || !slices.Contains(a, "512") || a[slices.Index(a, "--")+1] != "/usr/bin/bwrap" {
		t.Errorf("bad strace args: %v", a)
	}
}

func TestSeedHome(t *testing.T) {
	home := t.TempDir()
	c, err := SeedHome(home, bytes.NewReader(bytes.Repeat([]byte{7}, 4096)))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Files) != 7 || len(c.Env) != 3 {
		t.Fatalf("files=%d env=%d", len(c.Files), len(c.Env))
	}
	for rel, tok := range c.Files {
		b, err := os.ReadFile(filepath.Join(home, rel))
		if err != nil || !strings.Contains(string(b), tok) || !strings.HasPrefix(tok, "CANARY-") {
			t.Errorf("%s: %v", rel, err)
		}
	}
	for k, v := range c.Env {
		if !strings.HasPrefix(v, "CANARY-") {
			t.Errorf("%s=%s", k, v)
		}
	}
	for _, rel := range []string{".bashrc", ".profile"} {
		if _, err := os.Stat(filepath.Join(home, rel)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "autostart")); err == nil {
		t.Error("autostart must not pre-exist, or a write there would not be new")
	}
}

func TestSeedHomeIsRandomByDefault(t *testing.T) {
	a, _ := SeedHome(t.TempDir(), nil)
	b, _ := SeedHome(t.TempDir(), nil)
	if a.Files[".npmrc"] == b.Files[".npmrc"] {
		t.Error("canaries must differ between runs")
	}
}

func TestNetworkIsOnlyForTheCallerThatAsks(t *testing.T) {
	has := func(c Config) bool {
		for _, a := range Args(c) {
			if a == "--unshare-net" {
				return true
			}
		}
		return false
	}
	if !has(Config{}) || has(Config{Network: true}) {
		t.Fatal("--unshare-net must be on unless Network is set")
	}
}
