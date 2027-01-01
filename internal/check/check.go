// Package check runs a project's tests several times under a base and a head lockfile and applies the
// flag rule to the two sets of runs.
package check

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/runner"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// Options configures a check.
type Options struct {
	Runner runner.Options // ProjectRoot, Subdir, ToolRoot, NpmCache, TestCmd, Timeout, KeepWork
	Base   string         // lockfile before the bump
	Head   string         // lockfile after the bump
	OutDir string         // receives old/rN, new/rN and the npm cache
	Runs   int            // runs per side
	Jobs   int            // runs in parallel
	NoLoad bool           // do not load the changed packages after the tests
	Strict bool           // a failing test run is inconclusive even if it failed before the change too
	// AllRuns does every run even when the first pairs show nothing new and nothing off.
	AllRuns bool

	run func(context.Context, runner.Options) (runner.Meta, error) // tests replace it
}

// Report is the outcome of a check. It is also what report.json holds.
type Report struct {
	facts.Result
	Base, Head      string
	BasePackageJSON string // package.json used with Base ("" means the project's own)
	HeadPackageJSON string
	Runs, Jobs      int // Runs is how many per side were done
	RunsAsked       int
	OutDir          string
	Coverage        Coverage
	// Warnings are things that limit what was seen without making the result inconclusive.
	Warnings []string
	// TestsFailed says that the tests failed both before and after in the same way, and were compared
	// anyway.
	TestsFailed string
	// Retried are the runs whose tests failed and that were left out, other runs having replaced them.
	Retried []string
	// LeftOut are the runs that failed more tests than the others, which all failed the same way, and
	// that were left out of the comparison. Nothing replaced them.
	LeftOut []string
}

// firstPairs is how many runs per side are looked at before doing the rest.
const firstPairs = 2

// maxRetries is how many runs per side may be made up for ones whose tests failed.
const maxRetries = 2

// Exit codes of a check.
const (
	ExitClean        = 0
	ExitAdded        = 1
	ExitError        = 2
	ExitInconclusive = 3
)

// ExitCode maps a report to the process exit code. Added facts win over an inconclusive run.
func (r Report) ExitCode() int {
	switch {
	case len(r.Added) > 0:
		return ExitAdded
	case r.Inconclusive:
		return ExitInconclusive
	}
	return ExitClean
}

// LoadRun reads one run directory. reason is non-empty when the run makes a comparison inconclusive.
// A missing meta.json is not an error: a bare trace can still be read.
func LoadRun(dir string) (fs []facts.Fact, reason string, err error) {
	fs, _, _, failed, exit, reason, err := loadRun(dir)
	// With no lockfiles to compare, no failed script can be excused.
	notes := []string{}
	for f := range failed {
		notes = append(notes, f.String())
	}
	slices.Sort(notes)
	if exit != 0 {
		notes = append(notes, fmt.Sprintf("test exit %d", exit))
	}
	for _, n := range notes {
		if reason == "" {
			reason = dir
		}
		reason += "; " + n
	}
	return fs, reason, err
}

// loadRun reads a run's traces and what it left in the fake home. ev and loaded are the events of
// the tests and of the loading: coverage counts them apart, and running an install script is neither.
func loadRun(dir string) (fs []facts.Fact, ev, loaded []facts.Event, failed map[installFailure]ran, exit int, reason string, err error) {
	ev, err = readTrace(filepath.Join(dir, "trace.txt"))
	if err != nil {
		return nil, nil, nil, nil, 0, "", err
	}
	loaded, err = readTrace(filepath.Join(dir, "trace-load.txt"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil, nil, 0, "", err
	}
	// Saved runs may have no install trace.
	install, err := readTrace(filepath.Join(dir, "trace-install.txt"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil, nil, 0, "", err
	}
	var why []string
	if b, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		var m runner.Meta
		if json.Unmarshal(b, &m) == nil {
			if m.InstallExit != 0 || m.InstallTimedOut {
				why = append(why, fmt.Sprintf("install scripts exit %d, timed_out=%v", m.InstallExit, m.InstallTimedOut))
			}
			if len(m.InstallChanged) > 0 {
				why = append(why, "install scripts changed "+strings.Join(m.InstallChanged, ", ")+", which the tests then ran with")
			}
			// A plain failure is the caller's to judge, against the other side.
			if m.TimedOut {
				why = append(why, fmt.Sprintf("test exit %d, timed_out=%v", m.ExitCode, m.TimedOut))
			} else {
				exit = m.ExitCode
			}
			if m.LoadExit != 0 || m.LoadTimedOut {
				why = append(why, fmt.Sprintf("loading the changed packages exit %d, timed_out=%v", m.LoadExit, m.LoadTimedOut))
			}
		}
	}
	changes, err := runner.ReadHomeChanges(dir)
	if err != nil {
		return nil, nil, nil, nil, 0, "", err
	}
	installChanges, err := runner.ReadInstallHomeChanges(dir)
	if err != nil {
		return nil, nil, nil, nil, 0, "", err
	}
	loadChanges, err := runner.ReadLoadHomeChanges(dir)
	if err != nil {
		return nil, nil, nil, nil, 0, "", err
	}
	unresolved, first := 0, ""
	// Each trace is read on its own, with its own home changes: the two sandboxes reuse the same
	// process numbers, and what one phase did must not be counted for the other.
	extract := func(events []facts.Event, changes runner.HomeChanges) []facts.Fact {
		var written []string
		for _, p := range changes.Paths {
			written = append(written, path.Join(sandbox.HomeDir, p))
		}
		return facts.Extract(events, facts.Options{Home: sandbox.HomeDir, Work: sandbox.WorkDir, Written: written, Unresolved: func(call, path string) {
			if unresolved++; unresolved == 1 {
				first = fmt.Sprintf("%s %q", call, path)
			}
		}})
	}
	fs, failed = extract(ev, changes), installFailures(install)
	if len(install) > 0 || len(loaded) > 0 {
		for _, f := range extract(install, installChanges) {
			f.Phase = facts.PhaseInstall
			fs = append(fs, f)
		}
		for _, f := range extract(facts.WithoutSpawns(loaded, sandbox.Loader+"/load.js"), loadChanges) {
			f.Phase = facts.PhaseLoad
			fs = append(fs, f)
		}
		slices.SortFunc(fs, func(x, y facts.Fact) int {
			return cmp.Or(strings.Compare(x.Type, y.Type), strings.Compare(x.Value, y.Value), strings.Compare(x.Phase, y.Phase))
		})
	}
	if facts.Ambiguous(ev) || facts.Ambiguous(install) || facts.Ambiguous(loaded) {
		why = append(why, "the trace does not show which process started which")
	}
	for _, c := range []runner.HomeChanges{installChanges, changes, loadChanges} {
		if c.Incomplete != "" {
			why = append(why, "the fake home could not be fully compared: "+c.Incomplete)
		}
	}
	if unresolved > 0 {
		why = append(why, fmt.Sprintf("%d path(s) could not be resolved, first: %s", unresolved, first))
	}
	if len(why) > 0 {
		reason = dir + ": " + strings.Join(why, "; ")
	}
	return fs, ev, loaded, failed, exit, reason, nil
}

func readTrace(name string) ([]facts.Event, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return facts.ParseTrace(f)
}

// NoSymlinks refuses a path reached through any symlink. In CI a pull request can plant one anywhere
// in the checkout, and the tool cannot know where the checkout ends.
func NoSymlinks(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	if resolved != abs {
		return fmt.Errorf("%s is reached through a symlink, which is refused: pass the real path", path)
	}
	return nil
}

// overlay returns the files that turn a copy of the project into the tree of one lockfile: the
// lockfile itself and, if one sits next to it, its package.json.
func overlay(subdir, lockfile string) (files map[string]string, packageJSON string, err error) {
	abs, err := filepath.Abs(lockfile)
	if err != nil {
		return nil, "", err
	}
	// Lstat: in CI these paths can come from the pull request, where a symlink could name a host file.
	if st, err := os.Lstat(abs); err != nil || !st.Mode().IsRegular() {
		return nil, "", fmt.Errorf("lockfile %s is not a regular file", lockfile)
	}
	name := "package-lock.json"
	if base := filepath.Base(abs); base == "npm-shrinkwrap.json" || isPnpm(abs) {
		name = base
	}
	files = map[string]string{filepath.Join(subdir, name): abs}
	switch name {
	case "package-lock.json":
		// npm prefers a shrinkwrap over the lockfile, which would make both sides identical.
		files[filepath.Join(subdir, "npm-shrinkwrap.json")] = ""
	case "pnpm-lock.yaml":
		// An npm lockfile would have npm installing instead.
		files[filepath.Join(subdir, "package-lock.json")] = ""
		files[filepath.Join(subdir, "npm-shrinkwrap.json")] = ""
	}
	pj := filepath.Join(filepath.Dir(abs), "package.json")
	if st, err := os.Lstat(pj); err == nil {
		if !st.Mode().IsRegular() {
			return nil, "", fmt.Errorf("%s is not a regular file (symlinks are refused)", pj)
		}
		files[filepath.Join(subdir, "package.json")] = pj
		packageJSON = pj
		if name == "pnpm-lock.yaml" {
			// Catalogs and overrides live here, so each side has its own, or none.
			ws := filepath.Join(filepath.Dir(abs), "pnpm-workspace.yaml")
			switch st, err := os.Lstat(ws); {
			case errors.Is(err, os.ErrNotExist):
				files[filepath.Join(subdir, "pnpm-workspace.yaml")] = ""
			case err != nil || !st.Mode().IsRegular():
				return nil, "", fmt.Errorf("%s is not a regular file (symlinks are refused)", ws)
			default:
				files[filepath.Join(subdir, "pnpm-workspace.yaml")] = ws
			}
		}
	}
	return files, packageJSON, nil
}

// The package.json fields that decide what npm installs.
var dependencyFields = []string{"dependencies", "devDependencies", "optionalDependencies", "peerDependencies",
	"peerDependenciesMeta", "bundleDependencies", "bundledDependencies", "overrides", "workspaces", "pnpm"}

// baseManifest returns the package.json for the old side: the head's, so that both sides run the same
// scripts and config, with the dependencies of the base. The head file is edited in place rather than
// written out again, because a project's own tests may check its formatting and key order.
func baseManifest(base, head []byte) ([]byte, error) {
	base, head = withoutBOM(base), withoutBOM(head)
	var b, h map[string]json.RawMessage
	if err := json.Unmarshal(base, &b); err != nil {
		return nil, fmt.Errorf("base package.json: %w", err)
	}
	if err := json.Unmarshal(head, &h); err != nil {
		return nil, fmt.Errorf("head package.json: %w", err)
	}

	d := json.NewDecoder(bytes.NewReader(head))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("head package.json: not an object")
	}
	start := int(d.InputOffset())
	end, lead := start, "\n  "
	var members []string
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("head package.json: %w", err)
		}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil, fmt.Errorf("head package.json: %w", err)
		}
		name, _ := t.(string)
		next := int(d.InputOffset())
		// What is between the last value and this one: a comma, space, the key and the value.
		text := head[end:next]
		keyAt := bytes.IndexByte(text, '"')
		lead = string(text[:keyAt]) // the comma, if any, goes back in when the members are joined
		if i := strings.IndexByte(lead, ','); i >= 0 {
			lead = lead[i+1:]
		}
		member := string(text[keyAt : len(text)-len(v)])
		end = next
		if slices.Contains(dependencyFields, name) {
			bv, ok := b[name]
			if !ok {
				continue
			}
			v = bv
		}
		members = append(members, lead+member+string(v))
	}
	for _, f := range dependencyFields {
		if v, ok := b[f]; ok {
			if _, inHead := h[f]; !inHead {
				key, err := json.Marshal(f)
				if err != nil {
					return nil, err
				}
				members = append(members, lead+string(key)+": "+string(v))
			}
		}
	}

	out := append([]byte{}, head[:start]...)
	out = append(out, strings.Join(members, ",")...)
	return append(out, head[end:]...), nil
}

// sameTests points the old side at a package.json that runs the head's tests.
func sameTests(o Options, files map[string]string, basePJ, headPJ string) error {
	if basePJ == "" {
		return nil
	}
	if headPJ == "" {
		headPJ = filepath.Join(o.Runner.ProjectRoot, o.Runner.Subdir, "package.json")
	}
	st, err := os.Lstat(headPJ)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", headPJ)
	}
	p, err := mergeManifests(o.OutDir, "old-package.json", basePJ, headPJ)
	if err != nil {
		return err
	}
	files[filepath.Join(o.Runner.Subdir, "package.json")] = p
	return nil
}

// mergeManifests returns the package.json for the old side: basePJ itself when the head's is the
// same, and otherwise a file written into out.
func mergeManifests(out, name, basePJ, headPJ string) (string, error) {
	b, err := os.ReadFile(basePJ)
	if err != nil {
		return "", err
	}
	h, err := os.ReadFile(headPJ)
	if err != nil {
		return "", err
	}
	if string(b) == string(h) {
		return basePJ, nil
	}
	merged, err := baseManifest(b, h)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	p, err := filepath.Abs(filepath.Join(out, name))
	if err != nil {
		return "", err
	}
	return p, os.WriteFile(p, merged, 0o644)
}

// within reports whether p is dir or below it, after resolving symlinks where they exist.
func within(p, dir string) bool {
	resolve := func(s string) string {
		s, _ = filepath.Abs(s)
		rest := ""
		for {
			if r, err := filepath.EvalSymlinks(s); err == nil {
				return filepath.Join(r, rest)
			}
			parent := filepath.Dir(s)
			if parent == s {
				return filepath.Join(s, rest)
			}
			s, rest = parent, filepath.Join(filepath.Base(s), rest)
		}
	}
	rel, err := filepath.Rel(resolve(dir), resolve(p))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkTree makes sure npm will install from the lockfile put into subdir. Without a package.json
// there, or inside a workspace, npm uses a lockfile further up and both sides would be identical.
func checkTree(project, subdir string, files map[string]string) error {
	if subdir != "" && !filepath.IsLocal(subdir) {
		return fmt.Errorf("--subdir %s must be a relative path inside the project", subdir)
	}
	if _, ok := files[filepath.Join(subdir, "package.json")]; !ok {
		if _, err := os.Stat(filepath.Join(project, subdir, "package.json")); err != nil {
			return fmt.Errorf("no package.json in --subdir %q or next to the lockfile: npm would ignore the lockfile", subdir)
		}
	}
	if _, ok := files[filepath.Join(subdir, "pnpm-lock.yaml")]; ok {
		return nil // the runner refuses a pnpm workspace above the folder
	}
	for d := filepath.Clean(subdir); d != "."; {
		d = filepath.Dir(d)
		p := filepath.Join(project, d, "package.json")
		st, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		// A symlink to something like /dev/zero would be read until memory runs out.
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", p)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var pj map[string]json.RawMessage
		if err := json.Unmarshal(b, &pj); err != nil {
			return fmt.Errorf("%s: %w", filepath.Join(d, "package.json"), err)
		}
		if _, ok := pj["workspaces"]; ok {
			return fmt.Errorf("--subdir %s is inside the npm workspace at %s, whose lockfile npm would use: point --project or --subdir at that folder", subdir, filepath.Join(project, d))
		}
	}
	return nil
}

// Run performs the runs and compares them. When the first pairs show nothing added and nothing off,
// the others are left out: a behavior not in every one of the first new runs and absent from the old
// ones cannot be flagged later.
func Run(ctx context.Context, o Options) (Report, error) {
	rep := Report{Base: o.Base, Head: o.Head, Runs: o.Runs, RunsAsked: o.Runs, Jobs: o.Jobs, OutDir: o.OutDir}
	if o.Runs < 1 || o.Jobs < 1 {
		return rep, errors.New("--runs and --jobs must be at least 1")
	}
	if within(o.OutDir, o.Runner.ProjectRoot) {
		return rep, errors.New("--out must be outside the project directory")
	}
	// Anything already there (a symlinked npm-cache or stdout.txt) would be followed.
	if _, err := os.Lstat(o.OutDir); err == nil {
		if err := NoSymlinks(o.OutDir); err != nil {
			return rep, err
		}
		entries, err := os.ReadDir(o.OutDir)
		if err != nil {
			return rep, err
		}
		if len(entries) > 0 {
			return rep, fmt.Errorf("--out %s is not empty: use a new directory", o.OutDir)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return rep, err
	}
	run := o.run
	if run == nil {
		run = runner.Run
	}
	sides := [2]struct {
		name  string
		files map[string]string
	}{{name: "old"}, {name: "new"}}
	if isPnpm(o.Base) != isPnpm(o.Head) {
		return rep, errors.New("one lockfile is pnpm's and the other npm's: a change of package manager cannot be compared")
	}
	for _, p := range []string{o.Runner.ProjectRoot, o.Base, o.Head} {
		if err := NoSymlinks(p); err != nil {
			return rep, err
		}
	}
	var err error
	if sides[0].files, rep.BasePackageJSON, err = overlay(o.Runner.Subdir, o.Base); err != nil {
		return rep, err
	}
	if sides[1].files, rep.HeadPackageJSON, err = overlay(o.Runner.Subdir, o.Head); err != nil {
		return rep, err
	}
	if err := sameTests(o, sides[0].files, rep.BasePackageJSON, rep.HeadPackageJSON); err != nil {
		return rep, err
	}
	members, err := workspaceOverlay(o, [2]map[string]string{sides[0].files, sides[1].files},
		[2]string{rep.BasePackageJSON, rep.HeadPackageJSON})
	if err != nil {
		return rep, err
	}
	o.Runner.Members = members
	for _, s := range sides {
		if err := checkTree(o.Runner.ProjectRoot, o.Runner.Subdir, s.files); err != nil {
			return rep, err
		}
	}

	var loads [2][]string
	if !o.NoLoad {
		loads = loadLists(o.Base, o.Head)
	}

	// Old and new alternate, so both sides run under the same machine load.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// runOne does run i of side n.
	runOne := func(n, i int) error {
		ro := o.Runner
		ro.OutDir = filepath.Join(o.OutDir, sides[n].name, fmt.Sprintf("r%d", i))
		// Without --npm-cache each side gets its own, so one side's prefetch cannot alter the other's.
		if ro.NpmCache == "" {
			ro.NpmCache = filepath.Join(o.OutDir, "npm-cache-"+sides[n].name)
		}
		ro.Overlay, ro.Load = sides[n].files, loads[n]
		if _, err := run(ctx, ro); err != nil {
			return fmt.Errorf("run %s: %w", ro.OutDir, err)
		}
		return nil
	}
	// runPairs does the runs of both sides numbered from to to.
	runPairs := func(from, to int) error {
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			first error
			slots = make(chan struct{}, o.Jobs)
		)
		for i := from; i <= to; i++ {
			for n := range sides {
				slots <- struct{}{}
				if ctx.Err() != nil {
					<-slots
					continue
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					defer func() { <-slots }()
					if err := runOne(n, i); err != nil {
						mu.Lock()
						if first == nil {
							first = err
						}
						mu.Unlock()
						cancel()
					}
				}()
			}
		}
		wg.Wait()
		if first != nil {
			return first
		}
		return ctx.Err()
	}

	done := 0
	if !o.AllRuns && o.Runs > firstPairs {
		if err := runPairs(1, firstPairs); err != nil {
			return rep, err
		}
		early, quiet, err := judge(rep, o, firstPairs, [2]int{})
		if err != nil || quiet {
			return early, err
		}
		done = firstPairs
	}
	if err := runPairs(done+1, o.Runs); err != nil {
		return rep, err
	}
	// A side where few runs failed gets others in their place. One that mostly or always fails does
	// not: that is not chance.
	var extra [2]int
	for n := range sides {
		ending := func(i int) (int, bool) {
			return testEnd(filepath.Join(o.OutDir, sides[n].name, fmt.Sprintf("r%d", i)))
		}
		failed, timedOut := 0, false
		for i := 1; i <= o.Runs; i++ {
			exit, late := ending(i)
			if exit != 0 {
				failed++
			}
			timedOut = timedOut || late
		}
		// A timeout leaves the check inconclusive whatever else is run.
		if o.Strict || timedOut || failed == 0 || failed > maxRetries || failed == o.Runs {
			continue
		}
		for passed := o.Runs - failed; passed < o.Runs && extra[n] < maxRetries; {
			extra[n]++
			if err := runOne(n, o.Runs+extra[n]); err != nil {
				return rep, err
			}
			if exit, late := ending(o.Runs + extra[n]); exit == 0 && !late {
				passed++
			}
		}
	}
	rep, _, err = judge(rep, o, o.Runs, extra)
	return rep, err
}

// testEnd says how a run's test command ended: its exit code, 0 if it did not fail by itself, and
// whether it was stopped for taking too long.
func testEnd(dir string) (exit int, timedOut bool) {
	var m runner.Meta
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return 0, false
	}
	if m.TimedOut {
		return 0, true
	}
	return m.ExitCode, false
}

// judge compares the first pairs runs of each side, and the extra ones made for failed runs, and
// completes rep with the outcome. quiet says that nothing was added and nothing was off: no failing
// test, no reason to be inconclusive, no warning.
func judge(rep Report, o Options, pairs int, extra [2]int) (_ Report, quiet bool, _ error) {
	rep.Runs = pairs
	type one struct {
		facts          []facts.Fact
		test           testRun
		opened, onLoad []string
		passed, late   bool
	}
	var runs [2][]one
	var reasons []string
	failures := map[installFailure]*seenFailure{}
	for n, side := range []string{"old", "new"} {
		for i := 1; i <= pairs+extra[n]; i++ {
			dir := filepath.Join(o.OutDir, side, fmt.Sprintf("r%d", i))
			fs, ev, loaded, failed, exit, reason, err := loadRun(dir)
			if err != nil {
				return rep, false, err
			}
			for f, r := range failed {
				if failures[f] == nil {
					failures[f] = &seenFailure{}
				}
				failures[f].runs++
				failures[f].opened = append(failures[f].opened, r.opened...)
				failures[f].rewritten = failures[f].rewritten || r.rewritten
			}
			_, late := testEnd(dir)
			r := one{facts: fs, test: readTestRun(dir, exit, ev), passed: exit == 0 && !late, late: late}
			if side == "new" {
				r.opened = facts.Opened(ev, sandbox.WorkDir)
				r.onLoad = facts.Looked(loaded, "/bdiff-loaded")
				for _, k := range facts.Looked(loaded, "/bdiff-hung") {
					reasons = append(reasons, fmt.Sprintf("%s: loading %s did not finish, so what it does later was not seen", dir, k))
				}
			}
			if reason != "" {
				reasons = append(reasons, reason)
			}
			runs[n] = append(runs[n], r)
		}
	}

	// Where all runs fail, the ones that failed more tests than most are left out. A timeout leaves
	// the check inconclusive whatever is left out.
	var ended [2][]testRun
	late := false
	for n, side := range runs {
		for _, r := range side {
			ended[n] = append(ended[n], r.test)
			late = late || r.late
		}
	}
	var odds [2][]bool
	if !o.Strict && !late {
		odds = moreFailures(ended)
	}
	// What any run of either side did that passed or, where all fail, that is kept.
	usual := map[facts.Fact]bool{}
	for n, side := range runs {
		for i, r := range side {
			if r.passed || odds[n] != nil && !odds[n][i] {
				for _, f := range r.facts {
					usual[f] = true
				}
			}
		}
	}
	var all [2][][]facts.Fact
	var tests [2][]testRun
	var opened, onLoad, odd []string
	var oddFacts []facts.Fact
	rep.Retried, rep.LeftOut = nil, nil
	for n, side := range runs {
		passed := 0
		for _, r := range side {
			if r.passed {
				passed++
			}
		}
		// With enough passing runs the failed ones are left out of the comparison.
		madeUp := !o.Strict && passed >= pairs
		for i, r := range side {
			// An old run that did something no other did only makes the comparison stricter.
			var other []facts.Fact
			if n == 1 {
				other = slices.DeleteFunc(slices.Clone(r.facts), func(f facts.Fact) bool { return usual[f] })
			}
			// Extra runs that did not make up the number are only listed: comparing them could turn a
			// behavior in every run asked for into an unstable one.
			if !madeUp && i >= pairs {
				oddFacts = append(oddFacts, other...)
				continue
			}
			if madeUp && r.test.exit != 0 {
				if len(other) == 0 {
					rep.Retried = append(rep.Retried, fmt.Sprintf("%s: test exit %d", r.test.dir, r.test.exit))
				} else {
					oddFacts = append(oddFacts, other...)
					odd = append(odd, fmt.Sprintf("%s: test exit %d, and it did something no passing run did", r.test.dir, r.test.exit))
				}
				continue
			}
			if odds[n] != nil && odds[n][i] {
				if len(other) == 0 {
					rep.LeftOut = append(rep.LeftOut, fmt.Sprintf("%s: test exit %d", r.test.dir, r.test.exit))
				} else {
					oddFacts = append(oddFacts, other...)
					odd = append(odd, fmt.Sprintf("%s: test exit %d, more tests failed than in most runs, and it did something no kept run did", r.test.dir, r.test.exit))
				}
				continue
			}
			all[n] = append(all[n], r.facts)
			tests[n] = append(tests[n], r.test)
			opened = append(opened, r.opened...)
			onLoad = append(onLoad, r.onLoad...)
		}
	}
	reasons = append(reasons, odd...)
	rep.Result = facts.Compare(all[0], all[1])
	for _, f := range oddFacts {
		if !slices.Contains(rep.UnstableNew, f) {
			rep.UnstableNew = append(rep.UnstableNew, f)
		}
	}
	note, failing := judgeTests(tests, o.Strict)
	rep.TestsFailed, reasons = note, append(reasons, failing...)
	root := path.Join(sandbox.WorkDir, o.Runner.Subdir)
	rep.Coverage = cover(o.Base, o.Head, opened, root)
	for _, k := range rep.Coverage.Changed {
		if slices.Contains(onLoad, k) && !slices.Contains(rep.Coverage.Opened, k) {
			rep.Coverage.Loaded = append(rep.Coverage.Loaded, k)
		}
	}
	warnings, more := judgeFailures(failures, rep.Coverage, o.Runner.Subdir, len(runs[0])+len(runs[1]))
	rep.Warnings, reasons = warnings, append(reasons, more...)
	rep.Reasons, rep.Inconclusive = reasons, len(reasons) > 0 || rep.Coverage.notExercised()
	failed := func(r testRun) bool { return r.exit != 0 }
	quiet = len(rep.Added) == 0 && !rep.Inconclusive && len(rep.Warnings) == 0 && len(rep.Retried)+len(rep.LeftOut) == 0 &&
		!slices.ContainsFunc(tests[0], failed) && !slices.ContainsFunc(tests[1], failed)
	return rep, quiet, nil
}
