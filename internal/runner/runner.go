// Package runner does one traced run: copy the project to a scratch workspace, prefetch its
// dependencies with install scripts disabled (network on, no package code runs), then run those
// scripts and the test command inside bubblewrap with no network, a fake HOME and strace around the
// whole sandbox.
package runner

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// Options configures a run.
type Options struct {
	ProjectRoot string // directory copied into the workspace (.git and node_modules are skipped)
	Subdir      string // directory below ProjectRoot that holds package.json and the lockfile
	OutDir      string // receives ws/, home/, trace.txt, stdout.txt, stderr.txt, meta.json,
	// home-changes.json, and the -install counterparts of the trace, outputs and home changes
	ToolRoot string            // holds node_modules/.bin/{node,npm}; empty uses the Node on PATH
	NpmCache string            // npm cache or pnpm store for the prefetch; default OutDir/npm-cache. Share it to avoid re-downloads
	TestCmd  []string          // default: npm test, or pnpm test
	Timeout  time.Duration     // for the sandboxed test run, default 5 minutes
	Overlay  map[string]string // workspace-relative path to host file that replaces it; "" removes it
	KeepWork bool              // keep ws/, home/ and prefetch-home/ after the run (default: delete them to save disk)
	// SkipInstallScripts leaves out the traced `npm rebuild` that runs the dependencies' install scripts.
	SkipInstallScripts bool
	// Load lists lockfile keys, such as node_modules/x, to load after the tests in a third traced
	// phase. Nil leaves the phase out; empty runs it with nothing, so that two sides stay comparable.
	Load []string
	// Members lists a workspace's member folders, relative to Subdir.
	Members []string
}

// applyOverlay replaces files in the workspace copy. The destination is removed first, so a symlink
// copied from the project is never written through. An empty source only removes.
func applyOverlay(ws string, files map[string]string) error {
	for rel, src := range files {
		if !filepath.IsLocal(rel) {
			return fmt.Errorf("%s is not inside the project", rel)
		}
		if ok, err := folder(ws, filepath.Dir(rel), src != ""); err != nil || !ok {
			if err != nil {
				return err
			}
			continue // nothing to remove
		}
		dst := filepath.Join(ws, rel)
		if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if src == "" {
			continue
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// folder reports whether ws/rel is there, creating it if asked. No level of it may be a symlink: the
// project chose these names, and writing through one would reach host files.
func folder(ws, rel string, create bool) (bool, error) {
	for _, d := range dirs(ws, rel)[1:] {
		st, err := os.Lstat(d)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if !create {
				return false, nil
			}
			if err := os.Mkdir(d, 0o755); err != nil {
				return false, err
			}
		case err != nil:
			return false, err
		case !st.IsDir():
			return false, fmt.Errorf("%s is not a directory (symlinks are refused)", d)
		}
	}
	return true, nil
}

// cleanWork removes the per-run copies of the project and the fake homes. Errors are ignored: a
// leftover directory costs disk only and must not change a run's result.
func cleanWork(out string) {
	for _, d := range []string{"ws", "home", "prefetch-home", "empty-store"} {
		_ = os.RemoveAll(filepath.Join(out, d))
	}
}

// Meta is written to meta.json next to the trace.
type Meta struct {
	Project    string   `json:"project"`
	Subdir     string   `json:"subdir"`
	TestCmd    []string `json:"test_cmd"`
	PrefetchOK bool     `json:"prefetch_ok"`
	ExitCode   int      `json:"exit_code"`
	TimedOut   bool     `json:"timed_out"`
	TraceBytes int64    `json:"trace_bytes"`
	// The traced `npm rebuild` before the tests; its trace is trace-install.txt.
	InstallExit     int  `json:"install_exit"`
	InstallTimedOut bool `json:"install_timed_out"`
	// Files that decide what the tests run and that the install scripts changed.
	InstallChanged []string `json:"install_changed,omitempty"`
	// The traced loading of changed packages after the tests; its trace is trace-load.txt.
	LoadExit     int       `json:"load_exit"`
	LoadTimedOut bool      `json:"load_timed_out"`
	Started      time.Time `json:"started"`
	DurationMs   int64     `json:"duration_ms"`
	CanaryPaths  []string  `json:"canary_paths"`
}

//go:embed load.js
var loader []byte

const basePath = "/usr/local/bin:/usr/bin:/bin"

// HomeChanges is what one phase left different in the fake home: home-changes.json for the test run,
// home-changes-install.json for the install scripts.
type HomeChanges struct {
	Paths      []string `json:"paths"`                // relative to the home
	Incomplete string   `json:"incomplete,omitempty"` // why some of the home could not be compared
}

const (
	homeChangesFile        = "home-changes.json"
	installHomeChangesFile = "home-changes-install.json"
)

// ReadLoadHomeChanges is ReadHomeChanges for the loading of changed packages.
func ReadLoadHomeChanges(dir string) (HomeChanges, error) {
	return readChanges(filepath.Join(dir, "home-changes-load.json"))
}

// ReadHomeChanges returns what the test run left in the home, and ReadInstallHomeChanges what the
// install scripts did. A trace saved without the file has no changes to report.
func ReadHomeChanges(dir string) (HomeChanges, error) {
	return readChanges(filepath.Join(dir, homeChangesFile))
}

// ReadInstallHomeChanges is ReadHomeChanges for the install scripts.
func ReadInstallHomeChanges(dir string) (HomeChanges, error) {
	return readChanges(filepath.Join(dir, installHomeChangesFile))
}

func readChanges(name string) (HomeChanges, error) {
	var c HomeChanges
	b, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// compareHome writes to name what differs in home since before, and returns the home as it is now.
func compareHome(home string, before sandbox.Snapshot, name string) (sandbox.Snapshot, error) {
	after, serr := sandbox.TakeSnapshot(home)
	changes := HomeChanges{Paths: sandbox.Changed(before, after, serr == nil)}
	if serr != nil {
		changes.Incomplete = serr.Error()
	}
	b, err := json.MarshalIndent(changes, "", "  ")
	if err != nil {
		return nil, err
	}
	return after, os.WriteFile(name, append(b, '\n'), 0o644)
}

// Run performs the run and returns its metadata. A failing test command is not an error: it is
// recorded in Meta.ExitCode. An error means the prefetch or the sandbox itself could not run.
func Run(ctx context.Context, o Options) (Meta, error) {
	m := Meta{Project: o.ProjectRoot, Subdir: o.Subdir, Started: time.Now().UTC()}
	if o.Timeout == 0 {
		o.Timeout = 5 * time.Minute
	}
	out, err := filepath.Abs(o.OutDir)
	if err != nil {
		return m, err
	}
	tools, err := FindTools(o.ToolRoot)
	if err != nil {
		return m, err
	}
	ws, home := filepath.Join(out, "ws"), filepath.Join(out, "home")
	store := filepath.Join(out, "empty-store")
	work := []string{ws, home, filepath.Join(out, "prefetch-home"), store}
	// A package from an earlier run can leave symlinks in these, and writing through one would reach
	// host files. Never reuse them. This comes before cleanWork is deferred, so nothing is deleted.
	for _, d := range work {
		if _, err := os.Lstat(d); !errors.Is(err, fs.ErrNotExist) {
			return m, fmt.Errorf("%s already exists: use a new output directory", d)
		}
	}
	if !o.KeepWork {
		defer cleanWork(out) // the trace, stdout, stderr, meta.json and prefetch.log are all that scoring needs
	}
	for _, d := range work {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return m, err
		}
	}
	if err := copyTree(o.ProjectRoot, ws, o.Subdir, o.Members...); err != nil {
		return m, fmt.Errorf("copy project: %w", err)
	}
	// Before the overlay, which writes into subdir.
	if err := checkSubdir(ws, o.Subdir); err != nil {
		return m, err
	}
	if err := applyOverlay(ws, o.Overlay); err != nil {
		return m, fmt.Errorf("overlay: %w", err)
	}
	if err := checkNoSymlinks(ws, o.Subdir); err != nil {
		return m, err
	}
	can, err := sandbox.SeedHome(home, nil)
	if err != nil {
		return m, err
	}
	m.CanaryPaths = can.SensitivePaths()

	// Phase 1: prefetch. Network on, scripts off, and a clean environment so no host variable leaks.
	cache := o.NpmCache
	if cache == "" {
		cache = filepath.Join(out, "npm-cache")
	}
	// bwrap needs an absolute path to mount.
	if cache, err = filepath.Abs(cache); err != nil {
		return m, err
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return m, err
	}
	install := npmInstaller
	if pnpmProject(ws, o.Subdir) {
		install = pnpmInstaller
	}
	inst, err := install(ctx, tools, ws, o.Subdir, filepath.Join(out, "prefetch-home"))
	if err != nil {
		return m, err
	}
	if len(o.TestCmd) == 0 {
		o.TestCmd = inst.test
	}
	m.TestCmd = o.TestCmd
	// The lockfile and package.json can make npm and pnpm read and write arbitrary paths, so they only
	// see the workspace, the cache and the toolchain.
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return m, err
	}
	var log []byte
	for _, step := range inst.fetch {
		args := sandbox.Config{
			Workspace: ws, Home: filepath.Join(out, "prefetch-home"), Cache: cache, ToolDirs: tools.Mounts,
			Subdir: o.Subdir, Network: step.network,
			Env:     map[string]string{"HOME": sandbox.HomeDir, "PATH": tools.Bin + ":" + basePath, "CI": "true", "npm_config_update_notifier": "false"},
			Command: step.command,
		}
		if step.network {
			args.ROFiles = resolverFiles()
		}
		pre := exec.CommandContext(ctx, bwrap, sandbox.Args(args)...)
		pre.Env = []string{"PATH=" + basePath}
		b, err := pre.CombinedOutput()
		log = append(log, b...)
		// The installer has had write access to the workspace: check again before touching it from the host.
		if serr := checkSubdir(ws, o.Subdir); serr != nil {
			return m, serr
		}
		if err != nil {
			_ = os.WriteFile(filepath.Join(out, "prefetch.log"), log, 0o644)
			return m, fmt.Errorf("prefetch failed (see %s): %w", filepath.Join(out, "prefetch.log"), err)
		}
	}
	m.PrefetchOK = true
	if inst.afterFetch != nil {
		if err := inst.afterFetch(); err != nil {
			return m, err
		}
	}
	members := slices.Concat(o.Members, inst.members)

	// Taken after the prefetch, and again between the phases, so that each shows only its own changes.
	before, err := sandbox.TakeSnapshot(home)
	if err != nil {
		return m, fmt.Errorf("snapshot of the fake home: %w", err)
	}

	// Phase 2: sandboxed, traced test run.
	env := map[string]string{
		"HOME": sandbox.HomeDir, "PATH": tools.Bin + ":" + basePath, "CI": "1", "LANG": "C.UTF-8",
		"npm_config_update_notifier": "false", "npm_config_audit": "false", "npm_config_fund": "false",
		// These outrank the .npmrc of any folder the tests run npm in, where one could otherwise
		// stop scripts from running while npm reports success.
		"npm_config_script_shell": "/bin/sh", "npm_config_ignore_scripts": "false", "npm_config_usage": "false",
		// Else npm fills /tmp with hundreds of cache files with random names, which would be facts.
		"NODE_DISABLE_COMPILE_CACHE": "1",
	}
	for k, v := range inst.env {
		env[k] = v
	}
	for k, v := range can.Env {
		env[k] = v
	}
	cfg := sandbox.Config{Workspace: ws, Home: home, ToolDirs: tools.Mounts, Subdir: o.Subdir, Env: env, Untrusted: true}
	if !o.SkipInstallScripts {
		// What the prefetch left out, run here instead: offline and traced.
		// The shell waits for what the scripts leave running: the sandbox ends with its command.
		cfg.Command = append([]string{"/bin/bash", "--norc", "-c", waitAll, "bash"}, inst.rebuild...)
		setup := testSetup(ws, o.Subdir, members...)
		// Mounted read-only, so no script can change what runs the ones after it.
		shell := filepath.Join(out, "script-shell")
		if err := os.WriteFile(shell, []byte(scriptShell), 0o755); err != nil {
			return m, err
		}
		install := cfg
		install.Command, install.Shell = cfg.Command, shell
		if inst.emptyStore {
			install.Cache = store
		}
		// A failure still leaves tests to run; it is recorded and makes the run inconclusive.
		t, err := traced(ctx, out, "-install", bwrap, install, o.Timeout)
		if err != nil {
			return m, fmt.Errorf("install scripts: %w", err)
		}
		m.InstallExit, m.InstallTimedOut = t.exit, t.timedOut
		for name, state := range testSetup(ws, o.Subdir, members...) {
			if setup[name] != state {
				m.InstallChanged = append(m.InstallChanged, name)
			}
		}
		slices.Sort(m.InstallChanged)
		if before, err = compareHome(home, before, filepath.Join(out, installHomeChangesFile)); err != nil {
			return m, err
		}
	}
	cfg.Command = o.TestCmd
	t, err := traced(ctx, out, "", bwrap, cfg, o.Timeout)
	if err != nil {
		return m, err
	}
	m.ExitCode, m.TimedOut, m.TraceBytes = t.exit, t.timedOut, t.traceBytes
	m.DurationMs = time.Since(m.Started).Milliseconds()

	// The trace shows only the paths a call was given, so what lasts is also read from the home itself.
	if before, err = compareHome(home, before, filepath.Join(out, homeChangesFile)); err != nil {
		return m, err
	}

	// Phase 3: load what changed, after the tests so that it cannot change what they do.
	if o.Load != nil {
		dir := filepath.Join(out, "loader")
		list, err := json.Marshal(o.Load)
		if err != nil {
			return m, err
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			return m, err
		}
		for name, body := range map[string][]byte{"load.js": loader, "list.json": list} {
			if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
				return m, err
			}
		}
		load := cfg
		load.Loader = dir
		load.Command = []string{"/bin/bash", "--norc", "-c", waitAll, "bash", filepath.Join(tools.Bin, "node"), sandbox.Loader + "/load.js"}
		t, err := traced(ctx, out, "-load", bwrap, load, o.Timeout)
		if err != nil {
			return m, fmt.Errorf("load packages: %w", err)
		}
		m.LoadExit, m.LoadTimedOut = t.exit, t.timedOut
		if _, err := compareHome(home, before, filepath.Join(out, "home-changes-load.json")); err != nil {
			return m, err
		}
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	return m, os.WriteFile(filepath.Join(out, "meta.json"), append(mb, '\n'), 0o644)
}

// waitAll runs its arguments, then waits until only the shell and the sandbox's init are left. It
// pauses with bash's own read on a pipe nobody writes to: running sleep would show in the trace.
const waitAll = `"$@"; rc=$?
exec 9<> <(:)
while :; do
  left=
  for p in /proc/[0-9]*; do case ${p#/proc/} in 1|$$) ;; *) left=1 ;; esac; done
  [ "$left" ] || break
  read -r -t 0.2 -u 9
done
exit $rc`

type tracedResult struct {
	exit       int
	timedOut   bool
	traceBytes int64
}

// traced runs cfg's command in the sandbox under strace, writing trace<suffix>.txt and the command's
// output to stdout<suffix>.txt and stderr<suffix>.txt in out.
func traced(ctx context.Context, out, suffix, bwrap string, cfg sandbox.Config, timeout time.Duration) (tracedResult, error) {
	var r tracedResult
	strace, err := exec.LookPath("strace")
	if err != nil {
		return r, err
	}
	trace := filepath.Join(out, "trace"+suffix+".txt")
	// Outside every sandbox mount, so package code cannot change what is loaded.
	filterPath := filepath.Join(out, "seccomp.bpf")
	if err := os.WriteFile(filterPath, sandbox.Filter(), 0o644); err != nil {
		return r, err
	}
	filter, err := os.Open(filterPath)
	if err != nil {
		return r, err
	}
	defer filter.Close()
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(tctx, strace, sandbox.StraceArgs(trace, bwrap, cfg)...)
	stdout, err := os.Create(filepath.Join(out, "stdout"+suffix+".txt"))
	if err != nil {
		return r, err
	}
	defer stdout.Close()
	stderr, err := os.Create(filepath.Join(out, "stderr"+suffix+".txt"))
	if err != nil {
		return r, err
	}
	defer stderr.Close()
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.Env = []string{"PATH=" + basePath}
	cmd.ExtraFiles = []*os.File{filter} // file descriptor 3
	runErr := cmd.Run()
	r.timedOut = errors.Is(tctx.Err(), context.DeadlineExceeded)
	var ee *exec.ExitError
	switch {
	case runErr == nil:
	case errors.As(runErr, &ee):
		r.exit = ee.ExitCode()
	default:
		return r, runErr
	}
	if st, err := os.Stat(trace); err == nil {
		r.traceBytes = st.Size()
	}
	if r.traceBytes == 0 {
		return r, errors.New("no trace was written: strace or bwrap did not start")
	}
	return r, nil
}

// testSetup describes what decides what the test run does: package.json and .npmrc at the workspace
// root and at every level down to subdir, any of which npm may take as the project root, and each
// workspace member's package.json.
func testSetup(ws, subdir string, members ...string) map[string]string {
	names := []string{"package.json", ".npmrc", "pnpm-workspace.yaml"}
	for d := filepath.Clean(subdir); d != "."; d = filepath.Dir(d) {
		names = append(names, d, filepath.Join(d, "package.json"), filepath.Join(d, ".npmrc"), filepath.Join(d, "pnpm-workspace.yaml"))
	}
	for _, m := range members {
		d := filepath.Join(subdir, m)
		names = append(names, d, filepath.Join(d, "package.json"))
	}
	out := map[string]string{}
	for _, name := range names {
		out[name] = sandbox.Describe(filepath.Join(ws, name))
	}
	return out
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func copyTree(src, dst, subdir string, members ...string) error {
	var memberModules []string
	for _, m := range members {
		memberModules = append(memberModules, filepath.Join(subdir, m, "node_modules"))
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		// Installed packages (next to the project or subdir, or anywhere npm left its hidden lockfile)
		// would let both sides run a stale copy; other nested ones are usually committed test fixtures.
		// A node_modules symlink is never copied: npm would follow it.
		installed := d.Name() == "node_modules" &&
			(d.Type()&fs.ModeSymlink != 0 || rel == "node_modules" || rel == filepath.Join(subdir, "node_modules") ||
				slices.Contains(memberModules, rel) ||
				exists(filepath.Join(p, ".package-lock.json")))
		if d.Name() == ".git" || installed {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			l, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(l, target)
		case d.Type().IsRegular():
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			st, err := in.Stat()
			if err != nil {
				return err
			}
			mode := fs.FileMode(0o644)
			if st.Mode()&0o111 != 0 {
				mode = 0o755
			}
			w, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(w, in); err != nil {
				w.Close()
				return err
			}
			return w.Close()
		}
		return nil
	})
}
