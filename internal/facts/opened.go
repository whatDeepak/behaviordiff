package facts

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// cwds follows each process's working directory, which relative paths in a trace depend on. Threads
// share one directory, so they point at the same string.
type cwds map[int]*string

func (c cwds) of(pid int) *string {
	if c[pid] == nil {
		c[pid] = new(string)
	}
	return c[pid]
}

// own gives pid its own copy of the directory of from.
func (c cwds) own(pid, from int) {
	d := *c.of(from)
	c[pid] = &d
}

func (c cwds) follow(e Event) {
	switch e.Call {
	case "clone", "clone3", "fork", "vfork":
		if n, err := strconv.Atoi(e.Ret); err == nil && n > 0 {
			if strings.Contains(bare(e.Args), "CLONE_FS") && !e.Guessed {
				c[n] = c.of(e.PID)
			} else {
				c.own(n, e.PID)
			}
		}
	case supersededCall:
		// An unknown directory must not erase the one the threads shared.
		if thread, err := strconv.Atoi(e.Ret); err == nil {
			if *c.of(thread) != "" {
				c.own(e.PID, thread)
			}
			delete(c, thread) // its number can be given to a new process
		}
	case "unshare": // the caller stops sharing its directory
		if f := bare(e.Args); e.Ret == "0" && (strings.Contains(f, "CLONE_FS") || strings.Contains(f, "CLONE_NEWNS") || strings.Contains(f, "CLONE_NEWUSER")) {
			c.own(e.PID, e.PID)
		}
	case "execve", "execveat": // a new program no longer shares its directory
		if e.Ret == "0" {
			c.own(e.PID, e.PID)
		}
	case "chdir":
		if a := pathArgs(e.Args); len(a) > 0 && e.Errno == "" {
			if p, ok := c.resolve(e.PID, a[0]); ok {
				*c.of(e.PID) = p
			}
		}
	case "fchdir":
		if m := tokenRe.FindStringSubmatch(e.Args); m != nil && e.Errno == "" && strings.HasPrefix(m[3], "/") {
			*c.of(e.PID) = unescape(m[3])
		}
	}
}

// resolve makes a path argument absolute. A relative path is relative to the directory the call named,
// or to the working directory when it named none. It is never guessed for an unknown descriptor.
func (c cwds) resolve(pid int, a pathArg) (string, bool) {
	if strings.HasPrefix(a.path, "/") {
		return c.clean(pid, a.path)
	}
	dir := a.dir
	if dir == "" && (a.fd == "" || a.fd == "AT_FDCWD") {
		dir = *c.of(pid)
	}
	if a.path == "" || !strings.HasPrefix(dir, "/") {
		return "", false
	}
	return c.clean(pid, dir+"/"+a.path)
}

// Other names for the root and for the caller's own folder. In the sandbox every process has the
// same root, since none can mount or make a user namespace.
var (
	rootAlias = regexp.MustCompile(`^/proc/(self|thread-self|\d+)(/task/\d+)?/root$`)
	cwdAlias  = regexp.MustCompile(`^/proc/(self|thread-self)(/task/\d+)?/cwd$`)
)

// clean is path.Clean for an absolute path that follows those names, one component at a time, so
// that ".." after one of them goes where the kernel would take it.
func (c cwds) clean(pid int, p string) (string, bool) {
	out := "/"
	for _, part := range strings.Split(p, "/") {
		out = path.Join(out, part)
		if rootAlias.MatchString(out) {
			out = "/"
		} else if cwdAlias.MatchString(out) {
			if out = *c.of(pid); !strings.HasPrefix(out, "/") {
				return "", false
			}
		}
	}
	return out, true
}

// Opened returns the files under work that were opened or executed, sorted. Directory listings and
// failed calls do not count.
func Opened(events []Event, work string) []string {
	cwd, seen := cwds{}, map[string]bool{}
	for _, e := range events {
		cwd.follow(e)
		if a := pathArgs(e.Args); len(a) > 0 {
			if p, ok := opened(cwd, e, a[0], work); ok {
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

// opened returns the file under work that e opened or executed.
func opened(cwd cwds, e Event, a pathArg, work string) (string, bool) {
	switch e.Call {
	case "open", "openat", "openat2":
		if e.Errno != "" || slices.Contains(flagRe.FindAllString(bare(e.Args), -1), "O_DIRECTORY") {
			return "", false
		}
	case "execve", "execveat":
		if e.Ret != "0" {
			return "", false
		}
	default:
		return "", false
	}
	p, ok := cwd.resolve(e.PID, a)
	return p, ok && strings.HasPrefix(p, work+"/")
}
