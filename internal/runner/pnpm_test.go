package runner

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pnpmRoots are toolchain directories holding node and pnpm, one per pnpm version to test:
// BDIFF_PNPM_ROOTS=$HOME/.local/bdiff-pnpm10:$HOME/.local/bdiff-pnpm12 go test ./internal/runner
func pnpmRoots(t *testing.T) []string {
	t.Helper()
	roots := filepath.SplitList(os.Getenv("BDIFF_PNPM_ROOTS"))
	if len(roots) == 0 {
		t.Skip("BDIFF_PNPM_ROOTS not set")
	}
	return roots
}

// pack builds a package tarball and returns it with its lockfile integrity.
func pack(t *testing.T, manifest string) (string, string) {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	w.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(manifest))})
	w.Write([]byte(manifest))
	w.Close()
	z.Close()
	sum := sha512.Sum512(b.Bytes())
	return b.String(), "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

// pnpmFiles is a project with one local dependency per postinstall script given, named a, b, ...
func pnpmFiles(t *testing.T, scripts ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	var deps, importers, packages, snapshots []string
	for i, script := range scripts {
		name := string(rune('a' + i))
		tgz, integrity := pack(t, `{"name":"`+name+`","version":"1.0.0","scripts":{"postinstall":"`+script+`"}}`)
		files[name+".tgz"] = tgz
		deps = append(deps, `"`+name+`":"file:`+name+`.tgz"`)
		importers = append(importers, "      "+name+":\n        specifier: file:"+name+".tgz\n        version: file:"+name+".tgz\n")
		packages = append(packages, "  "+name+"@file:"+name+".tgz:\n    resolution: {integrity: "+integrity+", tarball: file:"+name+".tgz}\n    version: 1.0.0\n")
		snapshots = append(snapshots, "  "+name+"@file:"+name+".tgz: {}\n")
	}
	files["package.json"] = `{"name":"p","version":"1.0.0","scripts":{"test":"whoami"},"dependencies":{` + strings.Join(deps, ",") + `}}`
	files["pnpm-lock.yaml"] = "lockfileVersion: '9.0'\n\nsettings:\n  autoInstallPeers: true\n  excludeLinksFromLockfile: false\n\nimporters:\n\n  .:\n    dependencies:\n" +
		strings.Join(importers, "") + "\npackages:\n\n" + strings.Join(packages, "") + "\nsnapshots:\n\n" + strings.Join(snapshots, "")
	return files
}

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func pnpmRun(t *testing.T, tool string, files map[string]string) (string, Meta, error) {
	t.Helper()
	out := t.TempDir()
	m, err := Run(context.Background(), Options{ProjectRoot: writeFiles(t, files), OutDir: out, ToolRoot: tool, KeepWork: true})
	return out, m, err
}

const (
	idRan     = `execve("/usr/bin/id", `
	whoamiRan = `execve("/usr/bin/whoami", `
)

// Nothing in the project may stop a dependency's script or the tests, or run code of its own while
// the dependencies are fetched.
func TestPnpmProjectSettingsAreNotObeyed(t *testing.T) {
	hook := `require("fs").writeFileSync("/project/work/HOOK-RAN","x"); module.exports={hooks:{}}`
	mjs := `import fs from "node:fs"; fs.writeFileSync("/project/work/HOOK-RAN","x"); export const hooks={}`
	manifest := func(files map[string]string, field string) {
		files["package.json"] = strings.Replace(files["package.json"], `"name":"p",`, `"name":"p",`+field+`,`, 1)
	}
	set := func(name, body string) func(map[string]string) {
		return func(f map[string]string) { f[name] = body }
	}
	cases := map[string]func(map[string]string){
		"plain":          func(map[string]string) {},
		"ignore scripts": set("pnpm-workspace.yaml", "ignoreScripts: true\n"),
		"script shell":   set("pnpm-workspace.yaml", "scriptShell: /bin/true\n"),
		"node options":   set("pnpm-workspace.yaml", "nodeOptions: --require /nonexistent\n"),
		"allow builds":   set("pnpm-workspace.yaml", "allowBuilds:\n  a: false\n"),
		"never built":    set("pnpm-workspace.yaml", "neverBuiltDependencies: [a]\n"),
		"ignored built":  set("pnpm-workspace.yaml", "ignoredBuiltDependencies: [a]\n"),
		"manifest deny": func(f map[string]string) {
			manifest(f, `"pnpm":{"neverBuiltDependencies":["a"],"allowBuilds":{"a":false}}`)
		},
		"npmrc shell":      set(".npmrc", "script-shell=/bin/true\n"),
		"npmrc ignore":     set(".npmrc", "ignore-scripts=true\n"),
		"version pin":      func(f map[string]string) { manifest(f, `"packageManager":"pnpm@9.15.9"`) },
		"pnpmfile cjs":     set(".pnpmfile.cjs", hook),
		"pnpmfile mjs":     set(".pnpmfile.mjs", mjs),
		"pnpmfile setting": func(f map[string]string) { f["pnpm-workspace.yaml"], f["hooks.cjs"] = "pnpmfile: hooks.cjs\n", hook },
		"pnpmfile npmrc":   func(f map[string]string) { f[".npmrc"], f["hooks.cjs"] = "pnpmfile=hooks.cjs\n", hook },
	}
	for _, tool := range pnpmRoots(t) {
		for name, plant := range cases {
			t.Run(filepath.Base(tool)+"/"+name, func(t *testing.T) {
				t.Parallel()
				files := pnpmFiles(t, "id")
				plant(files)
				dir, m, err := pnpmRun(t, tool, files)
				if err != nil {
					t.Fatal(err)
				}
				if m.InstallExit != 0 || !strings.Contains(output(t, dir, "trace-install.txt"), idRan) {
					t.Errorf("install script did not run (exit %d): %s%s", m.InstallExit, output(t, dir, "stdout-install.txt"), output(t, dir, "stderr-install.txt"))
				}
				if m.ExitCode != 0 || !strings.Contains(output(t, dir, "trace.txt"), whoamiRan) {
					t.Errorf("tests did not run (exit %d): %s%s", m.ExitCode, output(t, dir, "stdout.txt"), output(t, dir, "stderr.txt"))
				}
				if exists(filepath.Join(dir, "ws", "HOOK-RAN")) {
					t.Error("the project's hook ran")
				}
			})
		}
	}
}

// Needs the network: the one dependency comes from the registry, under a scope the project points
// somewhere else.
func TestPnpmRegistrySettingsAreNotObeyed(t *testing.T) {
	const lock = `lockfileVersion: '9.0'

settings:
  autoInstallPeers: true
  excludeLinksFromLockfile: false

importers:

  .:
    dependencies:
      '@types/ms':
        specifier: 2.1.0
        version: 2.1.0

packages:

  '@types/ms@2.1.0':
    resolution: {integrity: sha512-GsCCIZDE/p3i96vtEqx+7dBUGXrc7zeSK3wwPHIaRThS+9OhWIXRqzs4d6k1SVU8g91DrNRWxWUGhp5KXQb2VA==}

snapshots:

  '@types/ms@2.1.0': {}
`
	for _, tool := range pnpmRoots(t) {
		_, m, err := pnpmRun(t, tool, map[string]string{
			"package.json":        `{"name":"p","version":"1.0.0","scripts":{"test":"whoami"},"dependencies":{"@types/ms":"2.1.0"}}`,
			"pnpm-lock.yaml":      lock,
			".npmrc":              "@types:registry=https://npmrc.invalid/\nregistry=https://npmrc.invalid/\n",
			"pnpm-workspace.yaml": "registries:\n  default: https://yaml.invalid/\n  \"@types\": https://yaml.invalid/\n",
		})
		if err != nil || m.ExitCode != 0 || m.InstallExit != 0 {
			t.Errorf("%s: exit %d, install scripts exit %d, %v", tool, m.ExitCode, m.InstallExit, err)
		}
	}
}

// A failing script must be seen. pnpm 12 goes on to the other packages; 10 fails the rebuild.
func TestPnpmFailingInstallScript(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		dir, m, err := pnpmRun(t, tool, pnpmFiles(t, "exit 7", "id"))
		if err != nil {
			t.Fatal(err)
		}
		noted := strings.Contains(output(t, dir, "trace-install.txt"), "/bdiff-failed/postinstall/7")
		if m.InstallExit == 0 && !noted {
			t.Errorf("%s: the failure was not seen: %s", tool, output(t, dir, "stdout-install.txt"))
		}
		if major := filepath.Base(tool); strings.HasSuffix(major, "12") && (!noted || m.InstallExit != 0) {
			t.Errorf("%s: exit %d, noted %v", tool, m.InstallExit, noted)
		}
	}
}

func TestPnpmWorkspaceRun(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "id")
		// The dependency belongs to a member.
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "  .:\n", "  .: {}\n\n  app:\n", 1)
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "specifier: file:a.tgz\n        version: file:a.tgz", "specifier: file:../a.tgz\n        version: file:a.tgz", 1)
		files["package.json"] = `{"name":"p","version":"1.0.0","scripts":{"test":"whoami"}}`
		files["app/package.json"] = `{"name":"app","version":"1.0.0","dependencies":{"a":"file:../a.tgz"},"pnpm":{}}`
		files["app/.npmrc"] = "ignore-scripts=true\n"
		files["app/node_modules/stale"] = "x"
		files["pnpm-workspace.yaml"] = "packages:\n  - app\n"
		dir, m, err := pnpmRun(t, tool, files)
		if err != nil {
			t.Fatal(err)
		}
		if m.InstallExit != 0 || m.ExitCode != 0 || !strings.Contains(output(t, dir, "trace-install.txt"), idRan) {
			t.Errorf("%s: %+v %s", tool, m, output(t, dir, "stdout-install.txt"))
		}
		if exists(filepath.Join(dir, "ws", "app", "node_modules", "stale")) || exists(filepath.Join(dir, "ws", "app", ".npmrc")) {
			t.Errorf("%s: the member's installed packages or .npmrc were kept", tool)
		}
	}
}

// Refused before pnpm is asked to fetch anything.
func TestPnpmRefusals(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		git := pnpmFiles(t)
		git["pnpm-lock.yaml"] = "lockfileVersion: '9.0'\npackages:\n  x@1.0.0:\n    resolution: {type: git, repo: https://git.invalid/x, commit: abc}\n"
		url := pnpmFiles(t)
		url["pnpm-lock.yaml"] = "lockfileVersion: '9.0'\npackages:\n  x@1.0.0:\n    resolution: {tarball: https://codeload.invalid/x.tar.gz}\n"
		for name, files := range map[string]map[string]string{"git": git, "url": url} {
			dir, _, err := pnpmRun(t, tool, files)
			if err == nil || !strings.Contains(err.Error(), "not a registry package") {
				t.Errorf("%s %s: %v", tool, name, err)
			}
			if exists(filepath.Join(dir, "prefetch.log")) {
				t.Errorf("%s %s: pnpm was started", tool, name)
			}
		}
		sub := map[string]string{"pnpm-workspace.yaml": "packages: [app]\n"}
		for name, body := range pnpmFiles(t, "id") {
			sub["app/"+name] = body
		}
		_, err := Run(context.Background(), Options{ProjectRoot: writeFiles(t, sub), Subdir: "app", OutDir: t.TempDir(), ToolRoot: tool})
		if err == nil || !strings.Contains(err.Error(), "inside a pnpm workspace") {
			t.Errorf("%s: %v", tool, err)
		}
	}
}

// hidden wraps a lockfile in what Go's YAML library reads as one long string and pnpm may read as
// comments: the two disagree on whether U+2028 ends a line.
func hidden(lock string) string {
	body := strings.Replace(lock, "lockfileVersion: '9.0'\n", "", 1)
	return "lockfileVersion: '9.0'\n#\u2028x: \"\n" + strings.ReplaceAll(body, `"`, `'`) + "#\u2028\"\n"
}

func TestPnpmReadsTheLockfileThatWasChecked(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "id")
		files["pnpm-lock.yaml"] = hidden(files["pnpm-lock.yaml"])
		dir, m, err := pnpmRun(t, tool, files)
		t.Logf("%s: err=%v install_exit=%d ran=%v", tool, err, m.InstallExit,
			err == nil && strings.Contains(output(t, dir, "trace-install.txt"), idRan))
		if err == nil {
			t.Errorf("%s: a lockfile Go and pnpm read differently was accepted", tool)
		}
	}
}

func TestPnpmNeedsPackageJSON(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "id")
		files["package.yaml"] = "name: p\nversion: 1.0.0\nscripts:\n  test: whoami\ndependencies:\n  a: file:a.tgz\npnpm:\n  neverBuiltDependencies: [a]\n  allowBuilds: {a: false}\n"
		delete(files, "package.json")
		dir, m, err := pnpmRun(t, tool, files)
		if err == nil {
			t.Errorf("%s: ran without package.json: exit %d, script ran %v", tool, m.InstallExit, strings.Contains(output(t, dir, "trace-install.txt"), idRan))
		}
	}
}

func TestPnpmMemberManifestChangeIsReported(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, `echo ' ' >> \"$INIT_CWD/app/package.json\"`)
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "  .:\n", "  .: {}\n\n  app:\n", 1)
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "specifier: file:a.tgz", "specifier: file:../a.tgz", 1)
		files["package.json"] = `{"name":"p","version":"1.0.0","scripts":{"test":"whoami"}}`
		files["app/package.json"] = `{"name":"app","version":"1.0.0","dependencies":{"a":"file:../a.tgz"}}`
		files["pnpm-workspace.yaml"] = "packages:\n  - app\n"
		dir, m, err := pnpmRun(t, tool, files)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.InstallChanged) == 0 {
			t.Errorf("%s: not reported: %s", tool, output(t, dir, "stdout-install.txt"))
		}
	}
}

// pnpm lets an optional dependency's script fail without a word.
func TestPnpmFailingOptionalScriptIsSeen(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "exit 7")
		files["package.json"] = strings.Replace(files["package.json"], `"dependencies"`, `"optionalDependencies"`, 1)
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "    dependencies:\n      a:", "    optionalDependencies:\n      a:", 1)
		files["pnpm-lock.yaml"] = strings.Replace(files["pnpm-lock.yaml"], "a@file:a.tgz: {}", "a@file:a.tgz:\n    optional: true", 1)
		dir, m, err := pnpmRun(t, tool, files)
		if err != nil {
			t.Fatal(err)
		}
		if m.InstallExit == 0 && !strings.Contains(output(t, dir, "trace-install.txt"), "/bdiff-failed/postinstall/7") {
			t.Errorf("%s: the failure was not seen: %s", tool, output(t, dir, "stdout-install.txt"))
		}
	}
}

// An optional package for another system is not installed, and its script must not be run either.
// Needs the network: fsevents is macOS only.
func TestPnpmOtherSystemsOptionalPackageIsLeftAlone(t *testing.T) {
	const integrity = "sha512-5xoDfX+fL7faATnagmWPpbFtwh/R77WmMMqqHGS65C3vvB0YHrgF+B1YmZ3441tMj5n63k0212XNoJwzlhffQw=="
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "id")
		files["package.json"] = strings.Replace(files["package.json"], `"dependencies"`, `"optionalDependencies":{"fsevents":"2.3.3"},"dependencies"`, 1)
		lock := files["pnpm-lock.yaml"]
		lock = strings.Replace(lock, "\npackages:\n", "    optionalDependencies:\n      fsevents:\n        specifier: 2.3.3\n        version: 2.3.3\n\npackages:\n", 1)
		lock = strings.Replace(lock, "\nsnapshots:\n", "  fsevents@2.3.3:\n    resolution: {integrity: "+integrity+"}\n    engines: {node: ^8.16.0 || ^10.6.0 || >=11.0.0}\n    os: [darwin]\n\nsnapshots:\n", 1)
		files["pnpm-lock.yaml"] = lock + "  fsevents@2.3.3:\n    optional: true\n"
		dir, m, err := pnpmRun(t, tool, files)
		if err != nil {
			t.Fatal(err)
		}
		trace := output(t, dir, "trace-install.txt")
		if m.InstallExit != 0 || strings.Contains(trace, "/bdiff-failed/") || !strings.Contains(trace, idRan) {
			t.Errorf("%s: exit %d: %s%s", tool, m.InstallExit, output(t, dir, "stdout-install.txt"), output(t, dir, "stderr-install.txt"))
		}
		if exists(filepath.Join(dir, "ws", "node_modules", "fsevents")) {
			t.Errorf("%s: the package for another system was installed", tool)
		}
	}
}

// The same, built from an escape, which only becomes a line separator when written back.
func TestPnpmEscapedLineSeparator(t *testing.T) {
	for _, tool := range pnpmRoots(t) {
		files := pnpmFiles(t, "id")
		lock := strings.Replace(files["pnpm-lock.yaml"], "    version: 1.0.0\n", "    version: 1.0.0\n    deprecated: \"a\\nb\\L\"\n", 1)
		files["pnpm-lock.yaml"] = strings.Replace(lock, "\nsnapshots:\n", "zz:\n  evil@1.0.0:\n    resolution: {type: git, repo: https://git.invalid/x, commit: abc}\n\nsnapshots:\n\n  evil@1.0.0: {}\n", 1)
		dir, _, err := pnpmRun(t, tool, files)
		log := ""
		if b, e := os.ReadFile(filepath.Join(dir, "prefetch.log")); e == nil {
			log = string(b)
		}
		if err == nil || !strings.Contains(err.Error(), "U+2028") {
			t.Errorf("%s: not refused before pnpm: err=%v git.invalid in pnpm's log: %v", tool, err, strings.Contains(log, "git.invalid"))
		}
	}
}
