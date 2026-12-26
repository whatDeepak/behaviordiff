package pnpm

import (
	"strings"
	"testing"
)

const registryLock = `lockfileVersion: '9.0'

importers:
  .:
    dependencies:
      ms:
        specifier: 2.1.3
        version: 2.1.3

packages:

  ms@2.1.3:
    resolution: {integrity: sha512-6FlzubTLZG3J2a/NVCAleEhjzq5oxgHyaCU9yYXvcLsvoVaHJq/s5xXI6/XXP6tz7R9xAOtHnSO/tXtF3WRTlA==}

  dep@file:dep-1.0.0.tgz:
    resolution: {integrity: sha512-abc=, tarball: file:dep-1.0.0.tgz}

  linked@file:dir:
    resolution: {directory: dir, type: directory}

  std@1.0.0:
    resolution: {integrity: sha512-abc=, tarball: https://registry.npmjs.org/std/-/std-1.0.0.tgz}

snapshots:
  ms@2.1.3: {}
`

func TestCheckLockAcceptsRegistryAndLocal(t *testing.T) {
	// pnpm 12 puts its own version's packages in a first document.
	two := "---\n" + registryLock + "\n---\n" + registryLock
	for name, lock := range map[string]string{"one document": registryLock, "two": two} {
		if _, err := CheckLock([]byte(lock)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCheckLockRefusesEverythingElse(t *testing.T) {
	entry := func(resolution string) string {
		return "lockfileVersion: '9.0'\npackages:\n  x@1.0.0:\n    resolution: " + resolution + "\n"
	}
	for name, lock := range map[string]string{
		"git":                entry("{type: git, repo: file:///r, commit: abc}"),
		"hosted git":         entry("{tarball: https://codeload.github.com/o/r/tar.gz/abc}"),
		"other registry":     entry("{integrity: sha512-a, tarball: https://evil.invalid/x.tgz}"),
		"look-alike host":    entry("{integrity: sha512-a, tarball: https://registry.npmjs.org.evil.invalid/x.tgz}"),
		"plain http":         entry("{integrity: sha512-a, tarball: http://registry.npmjs.org/x.tgz}"),
		"no integrity":       entry("{tarball: https://registry.npmjs.org/x/-/x-1.0.0.tgz}"),
		"empty":              entry("{}"),
		"downloaded runtime": entry("{type: variations, variants: []}"),
		"unknown key":        entry("{integrity: sha512-a, extra: 1}"),
		"git in a directory": entry("{type: directory, directory: d, repo: file:///r}"),
		"none":               "lockfileVersion: '9.0'\npackages:\n  x@1.0.0:\n    version: 1.0.0\n",
		"old version":        "lockfileVersion: '6.0'\npackages: {}\n",
		"no version":         "packages: {}\n",
		"second document":    registryLock + "\n---\n" + entry("{type: git, repo: r, commit: c}"),
		"alias":              "lockfileVersion: '9.0'\nx: &a {type: git}\npackages:\n  x@1.0.0:\n    resolution: *a\n",
		"merge key":          entry("{<<: {type: git}, integrity: sha512-a}"),
		"duplicate key":      entry("{integrity: sha512-a}") + "packages: {}\n",
		"tag":                entry("!!binary aGk="),
		"not yaml":           "{",
		"line separator":     "lockfileVersion: '9.0'\n#\u2028x: \"\npackages: {}\n#\u2028\"\n",
		"next line":          registryLock + "#\u0085\n",
		"not UTF-8":          registryLock + "#\xff\n",
		// Written back as a block, this escape would swallow the next line for another parser.
		"escaped separator":    "lockfileVersion: '9.0'\npackages:\n  ms@2.1.3:\n    resolution: {integrity: sha512-a}\n    deprecated: \"a\\nb\\L\"\nzz:\n  evil@1.0.0:\n    resolution: {type: git, repo: r, commit: c}\n",
		"escaped next line":    entry("{integrity: \"sha512-a\\N\"}"),
		"escaped in a key":     "lockfileVersion: '9.0'\n\"x\\u2029\": 1\n",
		"empty file":           "",
		"packages not a map":   "lockfileVersion: '9.0'\npackages: [a]\n",
		"resolution not a map": entry("git+https://evil.invalid/r"),
	} {
		if _, err := CheckLock([]byte(lock)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCleanWorkspaceKeepsOnlyWhatShapesTheTree(t *testing.T) {
	out, err := CleanWorkspace([]byte(`packages:
  - packages/*
catalog:
  ms: 2.1.3
overrides:
  ms: 2.1.3
autoInstallPeers: false
publicHoistPattern: ['*eslint*']
allowBuilds:
  dep: false
neverBuiltDependencies: [dep]
ignoredBuiltDependencies: [dep]
onlyBuiltDependencies: []
registries:
  "@acme": https://evil.invalid/
pnpmfile: hooks.cjs
configDependencies:
  x: 1.0.0
ignoreScripts: true
scriptShell: /bin/true
storeDir: /elsewhere
somethingNew: true
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"packages":`, `"packages/*"`, `"catalog":`, `"overrides":`, `"autoInstallPeers": false`, `"publicHoistPattern":`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("lost %q:\n%s", want, out)
		}
	}
	for _, gone := range []string{"allowBuilds", "BuiltDependencies", "evil.invalid", "pnpmfile", "configDependencies", "ignoreScripts", "scriptShell", "storeDir", "somethingNew"} {
		if strings.Contains(string(out), gone) {
			t.Errorf("kept %q:\n%s", gone, out)
		}
	}
	for _, empty := range []string{"", "# nothing\n"} {
		if out, err := CleanWorkspace([]byte(empty)); err != nil || strings.TrimSpace(string(out)) != "{}" {
			t.Errorf("%q: %q, %v", empty, out, err)
		}
	}
	for _, bad := range []string{"- a\n", "a: &x 1\npackages: *x\n", "{<<: {ignoreScripts: true}}", "a: 1\n---\nignoreScripts: true\n"} {
		if _, err := CleanWorkspace([]byte(bad)); err == nil {
			t.Errorf("%q: accepted", bad)
		}
	}
}

func TestCleanManifest(t *testing.T) {
	same := "{\n  \"name\": \"p\",\n  \"pnpm\": {\"overrides\": {\"ms\": \"2.1.3\"}}\n}\n"
	if out, err := CleanManifest([]byte(same)); err != nil || string(out) != same {
		t.Errorf("changed a manifest with nothing to remove: %q, %v", out, err)
	}
	in := "{\n  \"name\": \"p\",\n  \"pnpm\": {\"overrides\": {\"ms\": \"2.1.3\"}, \"allowBuilds\": {\"dep\": false}},\n  \"z\": [1,  2]\n}\n"
	out, err := CleanManifest([]byte(in))
	want := "{\n  \"name\": \"p\",\n  \"pnpm\": {\"overrides\":{\"ms\": \"2.1.3\"}},\n  \"z\": [1,  2]\n}\n"
	if err != nil || string(out) != want {
		t.Errorf("got %q, %v", out, err)
	}
	// Both occurrences of a repeated field go through the same filter.
	twice := `{"pnpm":{"allowBuilds":{"a":false}},"pnpm":{"neverBuiltDependencies":["a"]}}`
	if out, err := CleanManifest([]byte(twice)); err != nil || string(out) != `{"pnpm":{},"pnpm":{}}` {
		t.Errorf("twice: %q, %v", out, err)
	}
	if out, err := CleanManifest([]byte("\ufeff{\"pnpm\":1}")); err != nil || !strings.Contains(string(out), `"pnpm":{}`) {
		t.Errorf("not an object: %q, %v", out, err)
	}
	for _, bad := range []string{"[]", "{", `{"a":1} x`} {
		if _, err := CleanManifest([]byte(bad)); err == nil {
			t.Errorf("%q: accepted", bad)
		}
	}
}

func TestImporters(t *testing.T) {
	lock := "---\nlockfileVersion: '9.0'\nimporters:\n  .: {}\npackages: {}\n---\nlockfileVersion: '9.0'\nimporters:\n  .: {}\n  packages/app: {}\npackages: {}\n"
	got, err := Members([]byte(lock))
	if err != nil || len(got) != 1 || got[0] != "packages/app" {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := Members([]byte("lockfileVersion: '9.0'\nimporters:\n  ../up: {}\n")); err == nil {
		t.Error("a member outside the project was accepted")
	}
}

func TestLockIsWrittenBackFromWhatWasChecked(t *testing.T) {
	out, err := CheckLock([]byte("---\n" + registryLock + "# a note\n---\n" + registryLock))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "a note") || strings.Count(string(out), "---\n") != 2 {
		t.Errorf("got:\n%s", out)
	}
	if again, err := CheckLock(out); err != nil || string(again) != string(out) {
		t.Errorf("not stable: %v\n%s", err, again)
	}
	got, err := Required([]byte("lockfileVersion: '9.0'\nsnapshots:\n  x@1.0.0:\n    optional: true\n  optional@1.0.0:\n    optionalDependencies:\n      optional: 1.0.0\n"))
	if err != nil || strings.Contains(string(got), `"optional": true`) || !strings.Contains(string(got), `"optional": "1.0.0"`) {
		t.Errorf("%v\n%s", err, got)
	}
}
