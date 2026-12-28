package facts

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Looked returns what was looked up below dir, a folder that does not exist: the way the loader puts a
// note in the trace.
func Looked(events []Event, dir string) []string {
	var out []string
	for _, e := range events {
		for _, a := range pathArgs(e.Args) {
			if rest, ok := strings.CutPrefix(a.path, dir+"/"); ok {
				out = append(out, rest)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// The link load.js makes in its own temporary folder before it loads a package.
var loaderLink = regexp.MustCompile(`^(/tmp/bdiff-load-[A-Za-z0-9]{6})/node_modules/bdiff-loaded-package$`)

// WithoutSpawns returns events without what is this tool's doing. The loader is the process that ran
// script. Left out are the program each direct child of it started and, in a child that loads a
// package, the first link and the first open of load.mjs in its temporary folder, both made before the
// package's code runs. What those processes do otherwise is not, whatever it looks like.
func WithoutSpawns(events []Event, script string) []Event {
	loader := 0
	spawned := map[int]bool{}
	linking := map[int]bool{}    // children that are about to make their link
	loadFile := map[int]string{} // the load.mjs each may then write
	var out []Event
	for _, e := range events {
		switch e.Call {
		case "execve", "execveat":
			if e.Ret != "0" {
				break
			}
			if q := quoted(e.Args); loader == 0 && len(q) == 3 && q[2] == script {
				loader = e.PID
			} else if spawned[e.PID] {
				delete(spawned, e.PID)
				linking[e.PID] = slices.Contains(q, "--require") || slices.Contains(q, "--import")
				continue
			}
		case "symlink", "symlinkat":
			if a := pathArgs(e.Args); linking[e.PID] && len(a) == 2 {
				if m := loaderLink.FindStringSubmatch(a[1].path); m != nil {
					delete(linking, e.PID)
					loadFile[e.PID] = m[1] + "/load.mjs"
					continue
				}
			}
		case "open", "openat":
			if a := pathArgs(e.Args); len(a) > 0 && a[0].path != "" && a[0].path == loadFile[e.PID] {
				delete(loadFile, e.PID)
				continue
			}
		case "clone", "clone3", "fork", "vfork":
			if f := strings.Fields(e.Ret); loader != 0 && e.PID == loader && len(f) > 0 {
				if pid, err := strconv.Atoi(f[0]); err == nil && pid > 0 {
					spawned[pid] = true
				}
			}
		}
		out = append(out, e)
	}
	return out
}
