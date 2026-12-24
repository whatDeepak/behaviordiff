package facts

import (
	"slices"
	"strconv"
	"strings"
)

// Script is one lifecycle script, seen with everything it started.
type Script struct {
	Failed []string // the paths below the failure folder that were asked for, without that folder
	Opened []string // files under work that it opened or executed, sorted
	Wrote  []string // files under work that it opened for writing or moved into place
}

// Scripts splits a trace into the trees started by running shell.
func Scripts(events []Event, shell, failed, work string) []Script {
	cwd, tree := cwds{}, map[int]int{} // pid to the script it belongs to
	var out []Script
	for _, e := range events {
		cwd.follow(e)
		i, in := tree[e.PID]
		switch e.Call {
		case "clone", "clone3", "fork", "vfork":
			if n, err := strconv.Atoi(e.Ret); err == nil && n > 0 {
				delete(tree, n) // the number may have been used before
				if in {
					tree[n] = i
				}
			}
			continue
		case supersededCall:
			if thread, err := strconv.Atoi(e.Ret); err == nil {
				if j, ok := tree[thread]; ok {
					tree[e.PID] = j
				}
			}
			continue
		}
		a := pathArgs(e.Args)
		if len(a) == 0 {
			continue
		}
		if !in {
			if (e.Call == "execve" || e.Call == "execveat") && e.Ret == "0" && a[0].path == shell {
				tree[e.PID] = len(out)
				out = append(out, Script{})
			}
			continue
		}
		if rest, ok := strings.CutPrefix(a[0].path, failed+"/"); ok {
			out[i].Failed = append(out[i].Failed, rest)
			continue
		}
		if w := wrote(cwd, e, a, work); len(w) > 0 {
			out[i].Wrote = append(out[i].Wrote, w...)
		} else if p, ok := opened(cwd, e, a[0], work); ok {
			out[i].Opened = append(out[i].Opened, p)
			// Where a link led, as -y shows it.
			if strings.HasPrefix(e.RetPath, work+"/") {
				out[i].Opened = append(out[i].Opened, e.RetPath)
			}
		}
	}
	for i := range out {
		slices.Sort(out[i].Opened)
		out[i].Opened = slices.Compact(out[i].Opened)
	}
	return out
}

// wrote returns the files and folders under work that e opened for writing, gave another name or put
// there. A link can lead there from anywhere, so where an open ended up counts as well.
func wrote(cwd cwds, e Event, a []pathArg, work string) []string {
	if e.Errno != "" {
		return nil
	}
	var paths []pathArg
	real := ""
	switch e.Call {
	case "open", "openat", "openat2":
		flags := flagRe.FindAllString(bare(e.Args), -1)
		if !slices.ContainsFunc(flags, func(f string) bool { return f == "O_WRONLY" || f == "O_RDWR" }) {
			return nil
		}
		paths, real = a[:1], e.RetPath
	case "rename", "renameat", "renameat2":
		paths = a[len(a)-1:]
	case "link", "linkat": // the old name can now be written to under the new one
		paths = a
	case "symlink", "symlinkat":
		paths = a[len(a)-1:]
	default:
		return nil
	}
	var out []string
	for _, arg := range paths {
		if p, ok := cwd.resolve(e.PID, arg); ok && strings.HasPrefix(p, work+"/") {
			out = append(out, p)
		}
	}
	if strings.HasPrefix(real, work+"/") {
		out = append(out, real)
	}
	return out
}
