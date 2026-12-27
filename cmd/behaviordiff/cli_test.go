package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionIsStampedAtBuildTime(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bd")
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version=v9.9.9", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command(bin, "version").Output(); err != nil || string(out) != "v9.9.9\n" {
		t.Errorf("out=%q err=%v", out, err)
	}
}

func sh(t *testing.T, dir, script string) {
	t.Helper()
	c := exec.Command("bash", "-ec", script)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", script, err, out)
	}
}

// nodeInstall lays out a Node install the way version managers do, with a global npmrc.
func nodeInstall(t *testing.T) string {
	t.Helper()
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	prefix, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sh(t, prefix, `mkdir -p bin lib/node_modules etc
cp "$(`+tool+`/node_modules/.bin/node -p process.execPath)" bin/node
cp -r `+tool+`/node_modules/npm lib/node_modules/npm
ln -s ../lib/node_modules/npm/bin/npm-cli.js bin/npm
echo '//registry.invalid/:_authToken=canary-global-token' > etc/npmrc`)
	return prefix
}

// repo is fx-exec with the old lockfile in one commit and the new one in the working tree.
func repo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx, _ := filepath.Abs("../../fixtures/fx-exec")
	sh(t, dir, `cp -r `+fx+`/tarballs . && cp -r `+fx+`/old app
git init -q -b main . && git add . && git -c user.name=t -c user.email=t@t.invalid commit -qm old
cp `+fx+`/new/package.json `+fx+`/new/package-lock.json app/`)
	return dir
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func TestCheckAgainstABaseRefWithTheNodeOnPath(t *testing.T) {
	prefix := nodeInstall(t)
	dir := repo(t)
	t.Setenv("PATH", prefix+"/bin:/usr/bin:/bin")
	chdir(t, dir)
	var out, errw bytes.Buffer
	// The test command fails if the install's global npmrc can be read.
	code := run([]string{"check", "--subdir", "app", "--base-ref", "main", "--runs", "1", "--out", t.TempDir(), "--",
		"node", "-e", "require('fx-exec'); try { require('fs').readFileSync('" + prefix + "/etc/npmrc'); process.exit(7) } catch {}"}, &out, &errw)
	if code != 1 || !strings.Contains(out.String(), "process_exec") {
		t.Errorf("code=%d\n%s\n%s", code, out.String(), errw.String())
	}
}

func TestCheckSaysWhenTheLockfileDidNotChange(t *testing.T) {
	dir := repo(t)
	sh(t, dir, "git checkout -q -- app")
	var out, errw bytes.Buffer
	code := run([]string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main"}, &out, &errw)
	if code != 0 || !strings.Contains(out.String(), "did not change") {
		t.Errorf("code=%d\n%s\n%s", code, out.String(), errw.String())
	}
}

func TestCheckRefusesBadBaseRefs(t *testing.T) {
	dir := repo(t)
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"unknown":           {[]string{"--base-ref", "nope"}, "nope"},
		"looks like a flag": {[]string{"--base-ref", "--output=x"}, "not a commit"},
		"both":              {[]string{"--base-ref", "main", "--base", "x"}, "not both"},
		"neither":           {nil, "required"},
	} {
		var out, errw bytes.Buffer
		args := append([]string{"check", "--project", dir, "--subdir", "app"}, c.args...)
		if code := run(args, &out, &errw); code != 2 || !strings.Contains(errw.String(), c.want) {
			t.Errorf("%s: code=%d %s", name, code, errw.String())
		}
	}
}

func TestToolsThatWouldExposeTheHomeAreRefused(t *testing.T) {
	prefix := nodeInstall(t)
	dir := repo(t)
	t.Setenv("PATH", prefix+"/bin:/usr/bin:/bin")
	t.Setenv("HOME", prefix+"/lib/me")
	var out, errw bytes.Buffer
	code := run([]string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main", "--runs", "1", "--out", t.TempDir()}, &out, &errw)
	if code != 2 || !strings.Contains(errw.String(), "home") {
		t.Errorf("code=%d %s", code, errw.String())
	}
}

func TestDoctor(t *testing.T) {
	prefix := nodeInstall(t)
	t.Setenv("PATH", prefix+"/bin:/usr/bin:/bin")
	var out, errw bytes.Buffer
	if code := run([]string{"doctor"}, &out, &errw); code != 0 || strings.Contains(out.String(), "FAIL") {
		t.Errorf("code=%d\n%s%s", code, out.String(), errw.String())
	}
	// An old bwrap, and no node.
	bad := t.TempDir()
	os.WriteFile(bad+"/bwrap", []byte("#!/bin/sh\necho bubblewrap 0.6.1\n"), 0o755)
	t.Setenv("PATH", bad)
	out.Reset()
	code := run([]string{"doctor"}, &out, &errw)
	for _, want := range []string{"FAIL  bwrap", "0.8", "FAIL  strace", "FAIL  node", "FAIL  git", "fix:"} {
		if code != 2 || !strings.Contains(out.String(), want) {
			t.Errorf("code=%d, missing %q in\n%s", code, want, out.String())
		}
	}
}

// A Windows checkout ends lines with CRLF while git keeps LF: the lockfile is still the same.
func TestCheckSaysUnchangedOnACRLFCheckout(t *testing.T) {
	dir := repo(t)
	sh(t, dir, "git checkout -q -- app && sed -i 's/$/\\r/' app/package-lock.json app/package.json")
	var out, errw bytes.Buffer
	code := run([]string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main", "--runs", "1", "--no-load", "--out", t.TempDir(), "--", "true"}, &out, &errw)
	if code != 0 || !strings.Contains(out.String(), "did not change") {
		t.Errorf("code=%d\n%s\n%s", code, out.String(), errw.String())
	}
}

// A change of package manager, with the new one's lockfile already lying in the base, must not read
// as an unchanged lockfile.
func TestCheckRefusesAChangeOfPackageManagerFromABaseRef(t *testing.T) {
	for kept, removed := range map[string]string{"pnpm-lock.yaml": "package-lock.json", "package-lock.json": "pnpm-lock.yaml"} {
		dir := repo(t)
		sh(t, dir, "git checkout -q -- app && echo '{}' >app/package-lock.json && echo \"lockfileVersion: '9.0'\" >app/pnpm-lock.yaml && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm both && rm app/"+removed)
		args := []string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main", "--out", t.TempDir()}
		var out, errw bytes.Buffer
		if code := run(args, &out, &errw); code != 2 || !strings.Contains(errw.String(), removed) {
			t.Errorf("%s kept: code=%d\n%s%s", kept, code, out.String(), errw.String())
		}
		// Naming the lockfile is the user's word that it is the one installed.
		out.Reset()
		if code := run(append(args, "--head", filepath.Join(dir, "app", kept)), &out, &errw); code != 0 || !strings.Contains(out.String(), "did not change") {
			t.Errorf("%s named: code=%d\n%s%s", kept, code, out.String(), errw.String())
		}
	}
}
