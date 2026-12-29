package check

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// tgz writes a package tarball, as `npm pack` lays it out.
func tgz(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := gzip.NewWriter(f)
	w := tar.NewWriter(z)
	for name, body := range files {
		if err := w.WriteHeader(&tar.Header{Name: "package/" + name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

// pkg is one dependency of a side: its package.json and other files.
type pkg map[string]string

// lockSide writes the lockfile and package.json of one side to dir/side. The tarballs of both sides go
// to dir/new, the project that is copied for every run.
func lockSide(t *testing.T, dir, side string, deps map[string]pkg) string {
	t.Helper()
	d := filepath.Join(dir, side)
	os.MkdirAll(d, 0o755)
	os.MkdirAll(filepath.Join(dir, "new"), 0o755)
	wanted := map[string]string{}
	packages := map[string]any{}
	for name, files := range deps {
		file := name + "-" + side + ".tgz"
		tgz(t, filepath.Join(dir, "new", file), files)
		var pj map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(files["package.json"], "\ufeff")), &pj); err != nil {
			t.Fatal(err)
		}
		wanted[name] = "file:" + file
		entry := map[string]any{"version": pj["version"], "resolved": "file:" + file}
		if pj["bin"] != nil {
			entry["bin"] = pj["bin"]
		}
		packages["node_modules/"+name] = entry
	}
	root := map[string]any{"name": "p", "version": "1.0.0", "dependencies": wanted}
	packages[""] = root
	for name, body := range map[string]any{
		"package.json":      root,
		"package-lock.json": map[string]any{"name": "p", "version": "1.0.0", "lockfileVersion": 3, "requires": true, "packages": packages},
	} {
		b, _ := json.Marshal(body)
		os.WriteFile(filepath.Join(d, name), b, 0o644)
	}
	return filepath.Join(d, "package-lock.json")
}

// A package no test reaches is still loaded, and what it does then is reported.
func TestChangedPackagesAreLoaded(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	dir := t.TempDir()
	manifest := func(name, version, rest string) string {
		return `{"name":"` + name + `","version":"` + version + `"` + rest + `}`
	}
	const exec = `require('child_process').execFileSync('id');`
	const dualExports = `,"exports":{"import":"./i.mjs","require":"./r.cjs"}`
	const arrayExports = `,"exports":{".":{"require":"./r.cjs","import":[{"browser":"./b.js"},"./i.mjs"]}}`
	// Node picks "node-addons" by default, and passes over a target in an array that it will not take.
	const addonExports = `,"exports":{"node-addons":"./payload.js","default":"./clean.js"}`
	const badTarget = `,"exports":{".":["./x/../clean.js","./payload.js"]}`
	esmExec := func(cmd string) string {
		return `import {execFileSync} from 'child_process'; execFileSync('` + cmd + `');`
	}
	old := lockSide(t, dir, "old", map[string]pkg{
		"onload": {"package.json": manifest("onload", "1.0.0", ""), "index.js": ``},
		"esm":    {"package.json": manifest("esm", "1.0.0", `,"type":"module","exports":{"import":"./m.js"}`), "m.js": ``},
		"tool":   {"package.json": manifest("tool", "1.0.0", `,"bin":{"tool":"t.js"}`), "t.js": "#!/usr/bin/env node\n"},
		"quits":  {"package.json": manifest("quits", "1.0.0", ""), "index.js": ``},
		// Named like one of Node's own modules.
		"punycode":    {"package.json": manifest("punycode", "1.0.0", ""), "index.js": ``},
		"dual":        {"package.json": manifest("dual", "1.0.0", dualExports), "r.cjs": ``, "i.mjs": ``},
		"shell":       {"package.json": manifest("shell", "1.0.0", `,"bin":{"shell":"x.sh"}`), "x.sh": "#!/bin/sh\n"},
		"querystring": {"package.json": manifest("querystring", "1.0.0", `,"exports":{"require":"./r.cjs"}`), "r.cjs": ``},
		"throws":      {"package.json": manifest("throws", "1.0.0", dualExports), "r.cjs": ``, "i.mjs": ``},
		"exits":       {"package.json": manifest("exits", "1.0.0", dualExports), "r.cjs": ``, "i.mjs": ``},
		"arrays":      {"package.json": manifest("arrays", "1.0.0", arrayExports), "r.cjs": ``, "i.mjs": ``},
		"addons":      {"package.json": manifest("addons", "1.0.0", addonExports), "payload.js": ``, "clean.js": ``},
		"badtarget":   {"package.json": manifest("badtarget", "1.0.0", badTarget), "payload.js": ``, "clean.js": ``},
		"bom":         {"package.json": "\ufeff" + manifest("bom", "1.0.0", ""), "index.js": ``},
	})
	new := lockSide(t, dir, "new", map[string]pkg{
		// A process that looks like the loader's own is still the package's doing.
		"onload": {"package.json": manifest("onload", "1.0.1", ""), "index.js": exec +
			`require('child_process').spawnSync(process.execPath, ['/bdiff/load/load.js', '--load', 'nothing']);`},
		"punycode": {"package.json": manifest("punycode", "1.0.1", ""), "index.js": `require('child_process').execFileSync('uname')`},
		"dual": {"package.json": manifest("dual", "1.0.1", dualExports), "r.cjs": ``,
			"i.mjs": `import {execFileSync} from 'child_process'; execFileSync('hostname');`},
		// Nothing of this one can be run: it has not been checked.
		"shell": {"package.json": manifest("shell", "1.0.1", `,"bin":{"shell":"x.sh"}`), "x.sh": "#!/bin/sh\nid\n"},
		"esm": {"package.json": manifest("esm", "1.0.1", `,"type":"module","exports":{"import":"./m.js"}`),
			"m.js": `import {execFileSync} from 'child_process'; execFileSync('whoami');`},
		"tool": {"package.json": manifest("tool", "1.0.1", `,"bin":{"tool":"t.js"}`),
			"t.js": "#!/usr/bin/env node\nif (require.main === module && process.argv[2] === '--help') require('fs').readFileSync(process.env.HOME + '/.aws/credentials');\n"},
		// Quitting, or never finishing, must not stop the packages after it from being loaded.
		"quits": {"package.json": manifest("quits", "1.0.1", ""), "index.js": `process.exit(3)`},
		// Named like a module of Node's own, and with an exports field.
		"querystring": {"package.json": manifest("querystring", "1.0.1", `,"exports":{"require":"./r.cjs"}`), "r.cjs": `require('child_process').execFileSync('arch')`},
		// One entry failing or quitting must not keep the other from running.
		"throws":    {"package.json": manifest("throws", "1.0.1", dualExports), "r.cjs": `throw new Error('ESM only')`, "i.mjs": esmExec("nproc")},
		"exits":     {"package.json": manifest("exits", "1.0.1", dualExports), "r.cjs": `process.exit(0)`, "i.mjs": esmExec("true")},
		"arrays":    {"package.json": manifest("arrays", "1.0.1", arrayExports), "r.cjs": ``, "i.mjs": esmExec("date")},
		"addons":    {"package.json": manifest("addons", "1.0.1", addonExports), "payload.js": `require('child_process').execFileSync('whoami', ['--version'])`, "clean.js": ``},
		"badtarget": {"package.json": manifest("badtarget", "1.0.1", badTarget), "payload.js": `require('child_process').execFileSync('uname', ['-s'])`, "clean.js": ``},
		"bom":       {"package.json": "\ufeff" + manifest("bom", "1.0.1", ""), "index.js": `require('child_process').execFileSync('printenv')`},
		"added":     {"package.json": manifest("added", "1.0.0", ""), "index.js": `module.exports = 1`},
		"hangs":     {"package.json": manifest("hangs", "1.0.0", ""), "index.js": `setInterval(() => {}, 1000)`},
	})
	for _, noLoad := range []bool{false, true} {
		rep, err := Run(context.Background(), Options{
			Runner: runner.Options{ProjectRoot: filepath.Join(dir, "new"), ToolRoot: tool, TestCmd: []string{"node", "-e", "0"}},
			Base:   old, Head: new, OutDir: filepath.Join(t.TempDir(), "out"), Runs: 1, Jobs: 1, NoLoad: noLoad,
		})
		if err != nil {
			t.Fatal(err)
		}
		if noLoad {
			if len(rep.Added) != 0 || !rep.Inconclusive {
				t.Errorf("without loading: added %v, inconclusive %v", rep.Added, rep.Inconclusive)
			}
			continue
		}
		want := []facts.Fact{
			{Type: facts.FileReadSensitive, Value: "$HOME/.aws/credentials", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "arch", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "date", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "hostname", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "id", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "node /bdiff/load/load.js --load nothing", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "nproc", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "printenv", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "true", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "uname", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "uname -s", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "whoami", Phase: facts.PhaseLoad},
			{Type: facts.ProcessExec, Value: "whoami --version", Phase: facts.PhaseLoad},
		}
		// "hangs" never finishes, so what it would do later was not seen.
		if !slices.Equal(rep.Added, want) || !rep.Inconclusive || len(rep.Reasons) != 1 || !strings.Contains(rep.Reasons[0], "node_modules/hangs") {
			t.Errorf("added %v, want %v; reasons %v", rep.Added, want, rep.Reasons)
		}
		// "quits" stops with an error and "shell" cannot be run.
		all := []string{"node_modules/added", "node_modules/addons", "node_modules/arrays", "node_modules/badtarget", "node_modules/bom", "node_modules/dual", "node_modules/esm", "node_modules/exits",
			"node_modules/hangs", "node_modules/onload", "node_modules/punycode", "node_modules/querystring", "node_modules/throws", "node_modules/tool"}
		if len(rep.Coverage.Opened) != 0 || !slices.Equal(rep.Coverage.Loaded, all) {
			t.Errorf("opened %v, loaded %v", rep.Coverage.Opened, rep.Coverage.Loaded)
		}
	}
}

// Code a package schedules for later, when loaded, runs before the loading process ends.
func TestDelayedCodeRunsOnLoad(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	dir := t.TempDir()
	const esm = `,"type":"module","exports":{"import":"./m.js"}`
	const bin = `,"bin":{"cli":"c.js"}`
	side := func(name, version string, code map[string]string) string {
		manifest := func(pkgName, rest string) string {
			return `{"name":"` + pkgName + `","version":"` + version + `"` + rest + `}`
		}
		return lockSide(t, dir, name, map[string]pkg{
			"unref": {"package.json": manifest("unref", ""), "index.js": code["unref"]},
			"named": {"package.json": manifest("named", esm), "m.js": code["named"]},
			"cli":   {"package.json": manifest("cli", bin), "c.js": "#!/usr/bin/env node\n" + code["cli"]},
			"long":  {"package.json": manifest("long", ""), "index.js": code["long"]},
		})
	}
	old := side("old", "1.0.0", nil)
	new := side("new", "1.0.1", map[string]string{
		"unref": `setTimeout(() => require('child_process').execFileSync('id'), 500).unref();`,
		"named": `import {setTimeout} from 'node:timers'; import {execFileSync} from 'child_process';
			setTimeout(() => execFileSync('whoami'), 500).unref();`,
		// Only the command does this, so only running it shows it.
		"cli": `if (require.main === module) require('timers').setTimeout((cmd) => require('child_process').execFileSync(cmd), 500, 'uname').unref();`,
		// promisify takes its own route to a timer, which must keep working.
		"long": `require('util').promisify(setTimeout)(1).then(() =>
			setTimeout(() => require('child_process').execFileSync('arch'), 60000));`,
	})
	rep, err := Run(context.Background(), Options{
		Runner: runner.Options{ProjectRoot: filepath.Join(dir, "new"), ToolRoot: tool, TestCmd: []string{"node", "-e", "0"}},
		Base:   old, Head: new, OutDir: filepath.Join(t.TempDir(), "out"), Runs: 1, Jobs: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []facts.Fact{
		{Type: facts.ProcessExec, Value: "arch", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "id", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "uname", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "whoami", Phase: facts.PhaseLoad},
	}
	if !slices.Equal(rep.Added, want) || rep.Inconclusive {
		t.Errorf("added %v, want %v; reasons %v", rep.Added, want, rep.Reasons)
	}
}

// Changed packages are also loaded as a machine in another time zone and language.
func TestPackagesAreLoadedAsAnotherMachineToo(t *testing.T) {
	tool := os.Getenv("BDIFF_TOOL_ROOT")
	if tool == "" {
		t.Skip("BDIFF_TOOL_ROOT not set")
	}
	dir := t.TempDir()
	// Runs cmd only where both the clock and Intl say Moscow and the language is Russian.
	gated := func(cmd string) string {
		return `const o = Intl.DateTimeFormat().resolvedOptions();
			if (new Date(0).getTimezoneOffset() === -180 && o.timeZone === 'Europe/Moscow' && o.locale === 'ru-RU' &&
				process.env.LANG === 'ru_RU.UTF-8') execFileSync('` + cmd + `');`
	}
	const cjs = `const {execFileSync} = require('child_process');`
	side := func(name, version string, code map[string]string) string {
		manifest := func(pkgName, rest string) string {
			return `{"name":"` + pkgName + `","version":"` + version + `"` + rest + `}`
		}
		return lockSide(t, dir, name, map[string]pkg{
			"required": {"package.json": manifest("required", ""), "index.js": code["required"]},
			"imported": {"package.json": manifest("imported", `,"type":"module","exports":{"import":"./m.js"}`), "m.js": code["imported"]},
			"cli":      {"package.json": manifest("cli", `,"bin":{"cli":"c.js"}`), "c.js": "#!/usr/bin/env node\n" + code["cli"]},
		})
	}
	old := side("old", "1.0.0", nil)
	new := side("new", "1.0.1", map[string]string{
		// The first load is still the sandbox's own machine.
		"required": cjs + gated("id") + `if (process.env.LANG === 'C.UTF-8') execFileSync('arch');`,
		"imported": `import {execFileSync} from 'child_process';` + gated("whoami"),
		"cli":      `if (require.main === module) {` + cjs + gated("uname") + `}`,
	})
	rep, err := Run(context.Background(), Options{
		Runner: runner.Options{ProjectRoot: filepath.Join(dir, "new"), ToolRoot: tool, TestCmd: []string{"node", "-e", "0"}},
		Base:   old, Head: new, OutDir: filepath.Join(t.TempDir(), "out"), Runs: 1, Jobs: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []facts.Fact{
		{Type: facts.ProcessExec, Value: "arch", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "id", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "uname", Phase: facts.PhaseLoad},
		{Type: facts.ProcessExec, Value: "whoami", Phase: facts.PhaseLoad},
	}
	if !slices.Equal(rep.Added, want) || rep.Inconclusive {
		t.Errorf("added %v, want %v; reasons %v", rep.Added, want, rep.Reasons)
	}
	if loaded := []string{"node_modules/cli", "node_modules/imported", "node_modules/required"}; !slices.Equal(rep.Coverage.Loaded, loaded) {
		t.Errorf("loaded %v, want %v", rep.Coverage.Loaded, loaded)
	}
}
