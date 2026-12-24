package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// plant commits into app/ the files of a repository whose main branch already holds the new
// lockfile, which a pull request can do with ordinary files.
const plant = `fake=$(mktemp -d); git init -q --bare -b main "$fake"
git --git-dir="$fake" --work-tree=app add -A
git --git-dir="$fake" --work-tree=app -c user.name=t -c user.email=t@t.invalid commit -qm planted
git --git-dir="$fake" config core.bare false; git --git-dir="$fake" config core.worktree .
cp -r "$fake"/. app/`

func checkRef(dir string) (int, string) {
	var out, errw bytes.Buffer
	code := run([]string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main"}, &out, &errw)
	return code, out.String() + errw.String()
}

func TestARepositoryPlantedInTheProjectIsNotUsed(t *testing.T) {
	dir := repo(t)
	sh(t, dir, plant)
	if code, out := checkRef(dir); code != 2 || !strings.Contains(out, "repository") {
		t.Errorf("code=%d %s", code, out)
	}
}

// An unchanged project reached through a symlink would compare equal to itself.
func TestASymlinkedSubdirIsNotReportedUnchanged(t *testing.T) {
	dir := repo(t)
	sh(t, dir, `git checkout -q -- app && mv app decoy && ln -s decoy app && git add -A && git -c user.name=t -c user.email=t@t.invalid commit -qm link`)
	if code, out := checkRef(dir); code != 2 || !strings.Contains(out, "symlink") {
		t.Errorf("code=%d %s", code, out)
	}
}

func TestANodeInTheSharedLocalPrefixIsRefused(t *testing.T) {
	prefix := nodeInstall(t)
	home := filepath.Dir(prefix) + "/" + filepath.Base(prefix) + "-home"
	sh(t, filepath.Dir(prefix), "mkdir -p "+home+" && cp -a "+prefix+" "+home+"/.local")
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("PATH", home+"/.local/bin:/usr/bin:/bin")
	t.Setenv("HOME", home)
	var out, errw bytes.Buffer
	if code := run([]string{"doctor"}, &out, &errw); code != 2 || !strings.Contains(out.String(), "home") {
		t.Errorf("code=%d\n%s", code, out.String())
	}
}

func TestAnNpmOutsideTheMountedFoldersIsRefused(t *testing.T) {
	prefix := nodeInstall(t)
	sh(t, prefix, "mkdir libexec && mv lib/node_modules/npm libexec/npm && ln -sfn ../libexec/npm/bin/npm-cli.js bin/npm")
	t.Setenv("PATH", prefix+"/bin:/usr/bin:/bin")
	var out, errw bytes.Buffer
	if code := run([]string{"doctor"}, &out, &errw); code != 2 || !strings.Contains(out.String(), "FAIL  node") {
		t.Errorf("code=%d\n%s", code, out.String())
	}
}

// A dependency can ship a program called node, git or bwrap; none may run outside the sandbox.
func TestProgramsFromNodeModulesAreNotRunOnTheHost(t *testing.T) {
	prefix := nodeInstall(t)
	bin := t.TempDir() + "/node_modules/.bin"
	marker := t.TempDir() + "/ran"
	os.MkdirAll(bin, 0o755)
	for _, name := range []string{"node", "git", "bwrap", "strace"} {
		os.WriteFile(bin+"/"+name, []byte("#!/bin/sh\necho "+name+" >>"+marker+"\n"), 0o755)
	}
	t.Setenv("PATH", bin+":"+prefix+"/bin:/usr/bin:/bin")
	var out, errw bytes.Buffer
	run([]string{"doctor"}, &out, &errw)
	if ran, err := os.ReadFile(marker); err == nil {
		t.Errorf("ran on the host: %s", ran)
	}
}

func TestANodeInASymlinkedLocalPrefixIsRefused(t *testing.T) {
	prefix := nodeInstall(t)
	home := prefix + "-home"
	sh(t, filepath.Dir(prefix), "mkdir -p "+home+" && cp -a "+prefix+" "+home+"/dotlocal && ln -s dotlocal "+home+"/.local")
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("PATH", home+"/.local/bin:/usr/bin:/bin")
	t.Setenv("HOME", home)
	var out, errw bytes.Buffer
	if code := run([]string{"doctor"}, &out, &errw); code != 2 || !strings.Contains(out.String(), "home") {
		t.Errorf("code=%d\n%s", code, out.String())
	}
}

// A submodule's git directory is under .git too, but its history is somebody else's.
func TestASubmoduleBelowTheProjectCannotAnswerForTheBase(t *testing.T) {
	dir := repo(t)
	sh(t, dir, `lib=$(mktemp -d); cp app/package.json app/package-lock.json "$lib"/
git init -q -b main "$lib"; git -C "$lib" add -A; git -C "$lib" -c user.name=t -c user.email=t@t.invalid commit -qm new
git rm -rqf app; rm -rf app; git -c protocol.file.allow=always submodule add -q "$lib" app`)
	if code, out := checkRef(dir); code != 2 || !strings.Contains(out, "repository") {
		t.Errorf("code=%d %s", code, out)
	}
}
