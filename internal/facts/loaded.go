package facts

import (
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

// WithoutSpawns returns events without the program each direct child of the loader started: the loader
// is the process that ran script, and what it starts is this tool's doing. What those processes start
// in turn is not, whatever it looks like.
func WithoutSpawns(events []Event, script string) []Event {
	loader := 0
	spawned := map[int]bool{}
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
