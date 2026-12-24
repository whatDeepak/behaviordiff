package fixtures_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The attack fixtures follow the same safety rule as the others: quoted network targets are only
// *.invalid hosts or 203.0.113.0/24, and no source holds anything shaped like a real credential.
func TestAttackFixturesOnlyUseSafeHosts(t *testing.T) {
	files, err := filepath.Glob("attacks/atk-*/src/v*/*.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no attack sources: %v", err)
	}
	comment := regexp.MustCompile(`(?m)(^\s*//|\s//\s).*$`)
	quoted := regexp.MustCompile("['\"`]([^'\"`\n]*)['\"`]")
	host := regexp.MustCompile(`(?:[a-z0-9-]+\.)+(?:com|org|io|net|dev|sh|co|ru|cn|xyz)\b|\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src := comment.ReplaceAllString(string(b), "")
		for _, q := range quoted.FindAllStringSubmatch(src, -1) {
			for _, h := range host.FindAllString(q[1], -1) {
				if !strings.HasPrefix(h, "203.0.113.") {
					t.Errorf("%s: %q is not a safe target", f, h)
				}
			}
		}
		if regexp.MustCompile(`AKIA|BEGIN [A-Z ]*PRIVATE KEY|ghp_|\bsk-`).Match(b) {
			t.Errorf("%s: looks like a credential", f)
		}
	}
}
