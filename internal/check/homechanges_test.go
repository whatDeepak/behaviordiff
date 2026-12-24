package check

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
)

func TestLoadRunReadsWhatChangedInTheHome(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"trace.txt":         `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n",
		"home-changes.json": `{"paths":[".bashrc"],"incomplete":"permission denied"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fs, reason, err := LoadRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fs, facts.Fact{Type: facts.PersistenceWrite, Value: "$HOME/.bashrc"}) || !strings.Contains(reason, "could not be fully compared") {
		t.Errorf("facts %v reason %q", fs, reason)
	}
}
