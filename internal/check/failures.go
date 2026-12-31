package check

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// installFailure is one install script that did not succeed.
type installFailure struct {
	// pkg is the directory of the failing package relative to the workspace, which for an installed
	// one below subdir is subdir plus its lockfile key.
	pkg, event string
	exit       int
}

func (f installFailure) String() string {
	name := f.pkg
	if name == "" {
		name = "the project"
	}
	return fmt.Sprintf("%s script of %s failed with exit %d", f.event, name, f.exit)
}

// ran is what one failed script opened, and whether another script had written to any of it.
type ran struct {
	opened    []string
	rewritten bool
}

// installFailures returns a run's failed install scripts, each with what its script ran.
func installFailures(events []facts.Event) map[installFailure]ran {
	out := map[installFailure]ran{}
	scripts := facts.Scripts(events, sandbox.ScriptShell, sandbox.FailedScripts, sandbox.WorkDir)
	writers := map[string][]int{}
	for i, s := range scripts {
		for _, p := range s.Wrote {
			writers[p] = append(writers[p], i)
		}
	}
	for i, s := range scripts {
		for _, note := range s.Failed {
			// event/exit/project/work/dir/package.json
			p := strings.SplitN(note, "/", 3)
			if len(p) != 3 {
				p = []string{note, "", ""}
			}
			code, _ := strconv.Atoi(p[1])
			dir := strings.TrimPrefix(path.Dir("/"+p[2]), sandbox.WorkDir)
			f := installFailure{strings.TrimPrefix(dir, "/"), p[0], code}
			r := out[f]
			r.opened = append(r.opened, s.Opened...)
			r.rewritten = r.rewritten || slices.ContainsFunc(s.Opened, func(p string) bool {
				// A folder that was moved into place carries everything in it.
				for ; p != "/" && p != "."; p = path.Dir(p) {
					if slices.ContainsFunc(writers[p], func(w int) bool { return w != i }) {
						return true
					}
				}
				return false
			})
			out[f] = r
		}
	}
	return out
}

// seenFailure collects one failure over all runs.
type seenFailure struct {
	runs      int
	opened    []string
	rewritten bool
}

// affected reports whether the installed package at key, or one it is nested in, is among keys. A
// bundled package's own entry can stay the same while the package that carries its code changes.
func affected(key string, keys map[string]bool) bool {
	for key != "" {
		if keys[key] {
			return true
		}
		i := strings.LastIndex(key, "/node_modules/")
		if i < 0 {
			break
		}
		key = key[:i]
	}
	return false
}

// judgeFailures excuses a failed install script only when neither its package nor any package whose
// files it opened changed, and it failed the same way in all runs of both sides: then it cannot be
// what the update added. Anything else was not seen past its failure, so the result is inconclusive.
func judgeFailures(failures map[installFailure]*seenFailure, c Coverage, subdir string, runs int) (warnings, reasons []string) {
	differ := map[string]bool{}
	for _, k := range slices.Concat(c.Changed, c.removed) {
		differ[k] = true
	}
	root := path.Join(sandbox.WorkDir, subdir) + "/"
	for f, seen := range failures {
		key := f.pkg
		if subdir != "" && subdir != "." {
			key = strings.TrimPrefix(strings.TrimPrefix(key, path.Clean(subdir)), "/")
		}
		// Reading changed data counts too: a script may act on it past the point where it failed.
		changedCode := slices.ContainsFunc(seen.opened, func(p string) bool {
			rel := strings.TrimPrefix(p, root)
			if dir, name := path.Split(rel); strings.HasSuffix(dir, "node_modules/.bin/") {
				return !unchangedTool(name, c)
			}
			k, _ := owner(rel)
			return affected(k, differ) || c.same != nil && k != "" && !c.unchanged(k)
		})
		switch {
		// A linked directory is not listed by its own path among the changes, so it is not excused.
		case c.Unknown || (key != "" && !strings.HasPrefix(key, "node_modules/") && !strings.Contains(key, "/node_modules/")) || affected(key, differ) || c.same != nil && key != "" && !c.unchanged(key):
			reasons = append(reasons, f.String()+", and what it does after that was not seen")
		case changedCode:
			reasons = append(reasons, f.String()+" after opening code that changed, and what it does after that was not seen")
		case seen.rewritten:
			reasons = append(reasons, f.String()+" after opening a file another script wrote, and what it does after that was not seen")
		case seen.runs != runs:
			reasons = append(reasons, fmt.Sprintf("%s in %d of %d runs only", f, seen.runs, runs))
		default:
			warnings = append(warnings, f.String())
		}
	}
	slices.SortFunc(warnings, cmp.Compare)
	slices.Sort(reasons)
	return warnings, reasons
}

// unchangedTool reports whether only packages that did not change provide the command name. The trace
// shows a program run through node_modules/.bin by that name alone, so the lockfiles have to say.
func unchangedTool(name string, c Coverage) bool {
	return c.tools[name] == toolUnchanged
}
