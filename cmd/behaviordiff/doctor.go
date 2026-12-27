package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/check"
	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// runDoctor checks what a check needs on this machine. It changes nothing.
func runDoctor(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(errw)
	toolRoot := fs.String("tool-root", "", "directory holding node_modules/.bin/{node,npm}, and pnpm for pnpm projects (default: the Node on PATH)")
	if err := fs.Parse(args); err != nil {
		return check.ExitError
	}
	code := 0
	report := func(name, detail, fix string, ok bool) {
		if ok {
			fmt.Fprintf(out, "ok    %-16s %s\n", name, detail)
			return
		}
		code = check.ExitError
		fmt.Fprintf(out, "FAIL  %-16s %s\n      fix: %s\n", name, detail, fix)
	}
	first := func(cmd string, args ...string) (string, error) {
		b, err := exec.Command(cmd, args...).CombinedOutput()
		line, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if err != nil && line == "" {
			line = err.Error()
		}
		return line, err
	}

	report("linux", runtime.GOOS+"/"+runtime.GOARCH, "run it on Linux or WSL2", runtime.GOOS == "linux")

	bwrap, err := first("bwrap", "--version")
	good := err == nil && atLeast(bwrap, 0, 8)
	report("bwrap", bwrap, "install bubblewrap 0.8 or later (Ubuntu: sudo apt-get install bubblewrap)", good)
	if good {
		msg, err := first("bwrap", "--unshare-user", "--unshare-net", "--ro-bind", "/", "/", "true")
		if err == nil {
			msg = "allowed"
		}
		report("user namespaces", msg, "allow unprivileged user namespaces for bwrap; on Ubuntu 24.04 this needs an AppArmor profile", err == nil)
	}

	trace, err := first("strace", "-f", "-o", "/dev/null", "true")
	if err == nil {
		trace = "can trace"
	}
	report("strace", trace, "install strace (Ubuntu: sudo apt-get install strace) and allow it to trace", err == nil)

	const nodeFix = "install Node with its npm, or pass --tool-root"
	tools, err := runner.FindTools(*toolRoot)
	if err != nil {
		report("node", err.Error(), nodeFix, false)
		report("npm", "not checked", nodeFix, false)
	} else {
		node, err := first(filepath.Join(tools.Bin, "node"), "--version")
		report("node", node+" in "+tools.Bin, nodeFix, err == nil)
		v, err := runner.NpmVersion(context.Background(), tools, "/nonexistent")
		if err != nil {
			v = err.Error()
		}
		report("npm", v, "install npm 11.10 or later into the same Node (npm install -g npm@11)", err == nil)
		// pnpm is needed only for pnpm projects, so without one it is a note elsewhere.
		major, err := runner.PnpmVersion(context.Background(), tools, "/nonexistent")
		_, noLock := os.Stat("pnpm-lock.yaml")
		switch {
		case err == nil:
			report("pnpm", fmt.Sprintf("major version %d", major), "", true)
		case noLock == nil:
			report("pnpm", err.Error(), "install pnpm 10.34 or later, or 12.31 or later, into the same Node", false)
		default:
			fmt.Fprintf(out, "--    %-16s %s (needed only for pnpm projects)\n", "pnpm", err.Error())
		}
	}

	git, err := first("git", "--version")
	report("git", git, "install git; check --base-ref needs it", err == nil)
	return code
}

// atLeast reads the last word of a version line such as "bubblewrap 0.9.0".
func atLeast(line string, major, minor int) bool {
	words := strings.Fields(line)
	if len(words) == 0 {
		return false
	}
	parts := strings.Split(words[len(words)-1], ".")
	if len(parts) < 2 {
		return false
	}
	a, err1 := strconv.Atoi(parts[0])
	b, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (a > major || a == major && b >= minor)
}
