package sandbox

import "sort"

const (
	// WorkDir and HomeDir are where the scratch workspace and fake HOME appear inside the sandbox.
	WorkDir = "/project/work"
	HomeDir = "/home/sandbox"
)

// ScriptShell is where Config.Shell appears inside the sandbox. Nothing exists below FailedScripts:
// the shell asks for paths there to note a failed script in the trace.
const (
	Loader        = "/bdiff/load" // where Config.Loader appears
	ScriptShell   = "/bdiff/sh"
	FailedScripts = "/bdiff-failed"
)

// CacheDir is where Config.Cache appears inside the sandbox.
const CacheDir = "/npm-cache"

// Config describes one sandboxed command.
type Config struct {
	Workspace string            // host directory, mounted read-write at WorkDir
	Home      string            // host directory (fake HOME), mounted read-write at /home/sandbox
	ToolDirs  []string          // host directories mounted read-only at the same path (node, npm)
	Subdir    string            // working directory below WorkDir
	Env       map[string]string // the whole environment; nothing is inherited
	Command   []string
	Shell     string   // optional host file, mounted read-only and executable at ScriptShell
	Loader    string   // optional host directory, mounted read-only at Loader
	Network   bool     // keep the host network: only for the prefetch, which runs no package code
	Cache     string   // optional host directory, mounted read-write at CacheDir
	ROFiles   []string // extra host files mounted read-only at the same path
	// Untrusted closes ways around the trace: no new user namespaces (so no mounts that rename the
	// fake home), and the caller must pass Filter's program as file descriptor 3.
	Untrusted bool
}

// Args returns the bwrap arguments. The root filesystem is a fresh tmpfs with only /usr, /etc and the
// tool directories mounted read-only, so the real HOME, /mnt (Windows drives) and every other host
// path are invisible. Unless Network is set, there is no network access at all.
func Args(c Config) []string {
	a := []string{
		"--unshare-user", "--unshare-pid", "--unshare-ipc", "--unshare-uts",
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
	if c.Untrusted {
		// Writable as before the root was made read-only below. Ahead of the tool folders, which may
		// sit under one of these.
		a = append(a, "--tmpfs", "/var", "--dir", "/var/tmp", "--tmpfs", "/run", "--tmpfs", "/opt", "--tmpfs", "/srv")
	}
	if c.Untrusted {
		a = append(a, "--disable-userns", "--seccomp", "3")
	}
	if !c.Network {
		a = append(a, "--unshare-net")
	}
	for _, f := range c.ROFiles {
		a = append(a, "--ro-bind", f, f)
	}
	for _, d := range c.ToolDirs {
		a = append(a, "--ro-bind", d, d)
	}
	a = append(a, "--bind", c.Workspace, WorkDir, "--bind", c.Home, HomeDir)
	if c.Shell != "" {
		a = append(a, "--ro-bind", c.Shell, ScriptShell)
	}
	if c.Loader != "" {
		a = append(a, "--ro-bind", c.Loader, Loader)
	}
	if c.Cache != "" {
		a = append(a, "--bind", c.Cache, CacheDir)
	}
	// The root is a fresh tmpfs. Left writable, a folder holding a mount point could be renamed and
	// replaced, the script shell's among them.
	if c.Untrusted {
		a = append(a, "--remount-ro", "/")
	}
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
		// -y shows the paths behind descriptors. --decode-pids=pidns adds the outer pid to each pid the
		// sandbox's own namespace returns.
		"-f", "-y", "--decode-pids=pidns", "-s", "512", "-o", traceFile,
		"-e", "trace=%process,%network,%file,fchdir,unshare",
		"--", bwrapPath,
	}
	return append(a, Args(c)...)
}
