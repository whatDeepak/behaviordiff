package facts

import (
	"path"
	"slices"
	"strconv"
	"strings"
)

// cwds follows each process's working directory, which relative paths in a trace depend on.
type cwds map[int]string

func (c cwds) follow(e Event) {
	switch e.Call {
	case "clone", "clone3", "fork", "vfork":
		if n, err := strconv.Atoi(e.Ret); err == nil && n > 0 {
			c[n] = c[e.PID]
		}
	case "chdir":
		if q := quoted(e.Args); len(q) > 0 && e.Errno == "" {
			if p, ok := c.resolve(e.PID, q[0]); ok {
				c[e.PID] = p
			}
		}
	}
}

func (c cwds) resolve(pid int, p string) (string, bool) {
	if strings.HasPrefix(p, "/") {
		return path.Clean(p), true
	}
	if d := c[pid]; d != "" && p != "" {
		return path.Join(d, p), true
	}
	return "", false
}

// Opened returns the files under work that were opened or executed, sorted. Directory listings and
// failed calls do not count.
func Opened(events []Event, work string) []string {
	cwd, seen := cwds{}, map[string]bool{}
	for _, e := range events {
		cwd.follow(e)
		switch e.Call {
		case "open", "openat", "openat2":
			if e.Errno != "" || slices.Contains(flagRe.FindAllString(e.Args, -1), "O_DIRECTORY") {
				continue
			}
		case "execve", "execveat":
			if e.Ret != "0" {
				continue
			}
		default:
			continue
		}
		q := quoted(e.Args)
		// A relative path after a directory descriptor is not relative to the working directory.
		dirfd := e.Call == "openat" || e.Call == "openat2" || e.Call == "execveat"
		if len(q) > 0 && (!dirfd || strings.HasPrefix(q[0], "/") || strings.HasPrefix(e.Args, "AT_FDCWD")) {
			if p, ok := cwd.resolve(e.PID, q[0]); ok && strings.HasPrefix(p, work+"/") {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}
