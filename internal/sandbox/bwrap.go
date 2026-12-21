package sandbox

import "sort"

const (
	// WorkDir and HomeDir are where the scratch workspace and fake HOME appear inside the sandbox.
	WorkDir = "/work"
	HomeDir = "/home/sandbox"
)

// Config describes one sandboxed command.
type Config struct {
	Workspace string            // host directory, mounted read-write at /work
	Home      string            // host directory (fake HOME), mounted read-write at /home/sandbox
	ToolDirs  []string          // host directories mounted read-only at the same path (node, npm)
	Subdir    string            // working directory below /work
	Env       map[string]string // the whole environment; nothing is inherited
	Command   []string
}

// Args returns the bwrap arguments. The root filesystem is a fresh tmpfs with only /usr, /etc and the
// tool directories mounted read-only, so the real HOME, /mnt (Windows drives) and every other host
// path are invisible. There is no network namespace access at all.
func Args(c Config) []string {
	a := []string{
		"--unshare-user", "--unshare-net", "--unshare-pid", "--unshare-ipc", "--unshare-uts",
		"--die-with-parent", "--new-session", "--clearenv",
		"--ro-bind", "/usr", "/usr",
		"--symlink", "usr/bin", "/bin",
		"--symlink", "usr/sbin", "/sbin",
		"--symlink", "usr/lib", "/lib",
		"--symlink", "usr/lib64", "/lib64",
		"--ro-bind", "/etc", "/etc",
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
	}
	for _, d := range c.ToolDirs {
		a = append(a, "--ro-bind", d, d)
	}
	a = append(a, "--bind", c.Workspace, WorkDir, "--bind", c.Home, HomeDir)
	keys := make([]string, 0, len(c.Env))
	for k := range c.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a = append(a, "--setenv", k, c.Env[k])
	}
	dir := WorkDir
	if c.Subdir != "" {
		dir += "/" + c.Subdir
	}
	a = append(a, "--chdir", dir, "--")
	return append(a, c.Command...)
}

// StraceArgs wraps the bwrap command in strace. Tracing from outside keeps the trace file out of the
// sandbox, so package code cannot touch it, and records failed network attempts too.
func StraceArgs(traceFile string, bwrapPath string, c Config) []string {
	a := []string{
		"-f", "-s", "512", "-o", traceFile,
		"-e", "trace=%process,%network,%file",
		"--", bwrapPath,
	}
	return append(a, Args(c)...)
}
