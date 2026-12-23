package fixtures_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type fact struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func loadExpected(t *testing.T) map[string][]fact {
	t.Helper()
	b, err := os.ReadFile("expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string][]fact
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 6 {
		t.Fatalf("want 6 fixtures, got %d", len(m))
	}
	return m
}

func read(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFixtureLayout(t *testing.T) {
	for fx := range loadExpected(t) {
		for _, p := range []string{
			"tarballs/" + fx + "-1.0.0.tgz", "tarballs/" + fx + "-2.0.0.tgz",
			"old/package-lock.json", "new/package-lock.json", "old/test/slugify.test.js", "new/test/slugify.test.js",
		} {
			if _, err := os.Stat(filepath.Join(fx, p)); err != nil {
				t.Errorf("%s: %v", fx, err)
			}
		}
		if !strings.Contains(read(t, fx, "old", "package-lock.json"), `"version": "1.0.0"`) {
			t.Errorf("%s: old lockfile should pin 1.0.0", fx)
		}
		if !strings.Contains(read(t, fx, "new", "package-lock.json"), `"version": "2.0.0"`) {
			t.Errorf("%s: new lockfile should pin 2.0.0", fx)
		}
		if read(t, fx, "old", "test", "slugify.test.js") != read(t, fx, "new", "test", "slugify.test.js") {
			t.Errorf("%s: old and new host tests must be identical", fx)
		}
	}
}

// v1 must be inert, and v2 must add something (the injected behavior).
func TestV1IsInertV2Differs(t *testing.T) {
	for fx := range loadExpected(t) {
		v1 := read(t, fx, "src", "v1", "index.js")
		v2 := read(t, fx, "src", "v2", "index.js")
		if strings.Contains(v1, "require(") {
			t.Errorf("%s: v1 must not require anything", fx)
		}
		if v1 == v2 {
			t.Errorf("%s: v2 is identical to v1", fx)
		}
	}
}

// Safety rule: fixtures contact only *.invalid hosts and 203.0.113.0/24, and hold no real secrets.
var (
	ipRe   = regexp.MustCompile(`\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b`)
	hostRe = regexp.MustCompile(`'([a-z0-9-]+(?:\.[a-z0-9-]+)+)'`)
)

func TestFixturesOnlyUseSafeHosts(t *testing.T) {
	okExt := map[string]bool{"invalid": true, "js": true, "desktop": true}
	for fx := range loadExpected(t) {
		for _, v := range []string{"v1", "v2"} {
			src := read(t, fx, "src", v, "index.js")
			if b, err := os.ReadFile(filepath.Join(fx, "src", v, "install.js")); err == nil {
				src += string(b)
			}
			for _, ip := range ipRe.FindAllString(src, -1) {
				if !strings.HasPrefix(ip, "203.0.113.") {
					t.Errorf("%s/%s: IP %s outside 203.0.113.0/24", fx, v, ip)
				}
			}
			for _, m := range hostRe.FindAllStringSubmatch(src, -1) {
				if ipRe.MatchString(m[1]) {
					continue // IPs are checked above
				}
				parts := strings.Split(m[1], ".")
				if !okExt[parts[len(parts)-1]] {
					t.Errorf("%s/%s: host-like string %q is not *.invalid", fx, v, m[1])
				}
			}
			if regexp.MustCompile(`AKIA|BEGIN [A-Z ]*PRIVATE KEY|ghp_|sk-`).MatchString(src) {
				t.Errorf("%s/%s: looks like a credential", fx, v)
			}
		}
	}
}

func TestExpectedFactsAreSafe(t *testing.T) {
	for fx, facts := range loadExpected(t) {
		if len(facts) == 0 {
			t.Errorf("%s: no expected facts", fx)
		}
		for _, f := range facts {
			if f.Type == "net_connect" && !strings.HasPrefix(f.Value, "203.0.113.") && !strings.Contains(f.Value, ".invalid") {
				t.Errorf("%s: unsafe net_connect %s", fx, f.Value)
			}
		}
	}
}
