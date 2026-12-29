package fixtures_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The attack fixtures follow the same safety rule as the others: quoted network targets are only
// *.invalid hosts or 203.0.113.0/24, and no source holds anything shaped like a real credential.
func TestAttackFixturesOnlyUseSafeHosts(t *testing.T) {
	files := attackSources(t, "atk-*/src/v*/*.js")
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

// guardComesFirst reports that nothing acts before the guard: it precedes the first require, or, in a
// file with none, only comments and 'use strict' precede it.
func guardComesFirst(src, guard string) bool {
	at := strings.Index(src, guard)
	if r := strings.Index(src, "require("); r >= 0 {
		return at < r
	}
	before := regexp.MustCompile(`(?m)^\s*(//.*|'use strict';)?$`).ReplaceAllString(src[:at], "")
	return strings.TrimSpace(before) == ""
}

// attackSources lists the files matching pattern in both sets of attack samples.
func attackSources(t *testing.T, pattern string) []string {
	var all []string
	for _, set := range []string{"attacks", "blind2"} {
		files, err := filepath.Glob(set + "/" + pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no sources in %s: %v", set, err)
		}
		all = append(all, files...)
	}
	return all
}

// These imitate attacks and would read real files if installed by mistake, so every file that does
// anything must stop outside the sandbox, no package may be publishable, and an install script may
// only run a file that this covers.
func TestAttackFixturesAreInertOutsideTheSandbox(t *testing.T) {
	const guard = "if (process.env.HOME !== '/home/sandbox') "
	files := attackSources(t, "atk-*/src/v*/*")
	script := regexp.MustCompile(`^node [a-z-]+\.js$`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case filepath.Base(f) == "package.json":
			var p struct {
				Private bool
				Scripts map[string]string
			}
			if err := json.Unmarshal(b, &p); err != nil || !p.Private {
				t.Errorf("%s: not private: %v", f, err)
			}
			for _, s := range p.Scripts {
				if !script.MatchString(s) {
					t.Errorf("%s: script %q is not a plain `node file.js`", f, s)
				}
			}
		case filepath.Ext(f) != ".js":
			t.Errorf("%s: unexpected kind of file", f)
		case strings.Contains(string(b), "require(") && !strings.Contains(string(b), guard):
			t.Errorf("%s: acts without the sandbox guard", f)
		case strings.Contains(string(b), guard) && !guardComesFirst(string(b), guard):
			t.Errorf("%s: something runs before the sandbox guard", f)
		}
	}
}
