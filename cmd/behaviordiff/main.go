// Command behaviordiff reports the behaviors a dependency bump added when a project's tests run.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"behaviordiff/internal/check"
	"behaviordiff/internal/facts"
	"behaviordiff/internal/runner"
)

const version = "0.0.0-spike"

const usage = `usage:
  behaviordiff version
  behaviordiff run --project DIR [--subdir D] --out DIR --tool-root DIR [--npm-cache DIR] [-- test command]
  behaviordiff facts RUN_DIR            print the normalized facts of one run
  behaviordiff noise RUN_DIR...         compare the first run against each other run
  behaviordiff delta -old D1,D2,... -new D1,D2,...   flag rule: in every new run, in no old run (JSON)
  behaviordiff check --project DIR --base LOCKFILE --head LOCKFILE --tool-root DIR [--subdir D]
               [--runs 5] [--jobs 1] [--out DIR] [--npm-cache DIR] [--timeout 5m] [--no-install-scripts] [-- test command]
               markdown report; exit 0 nothing added, 1 added, 2 error, 3 inconclusive`

func loadFacts(runDir string) ([]facts.Fact, error) {
	fs, _, err := check.LoadRun(runDir)
	return fs, err
}

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(out, version)
		return 0
	case "facts":
		if len(args) != 2 {
			fmt.Fprintln(errw, usage)
			return 2
		}
		fs, err := loadFacts(args[1])
		if err != nil {
			fmt.Fprintln(errw, "facts:", err)
			return 1
		}
		b, _ := json.MarshalIndent(fs, "", "  ")
		fmt.Fprintln(out, string(b))
		return 0
	case "noise":
		if len(args) < 3 {
			fmt.Fprintln(errw, usage)
			return 2
		}
		base, err := loadFacts(args[1])
		if err != nil {
			fmt.Fprintln(errw, "noise:", err)
			return 1
		}
		clean := 0
		for _, d := range args[2:] {
			other, err := loadFacts(d)
			if err != nil {
				fmt.Fprintln(errw, "noise:", err)
				return 1
			}
			onlyBase, onlyOther := facts.Diff(base, other)
			if len(onlyBase)+len(onlyOther) == 0 {
				clean++
				fmt.Fprintf(out, "CLEAN   %s vs %s (%d facts)\n", args[1], d, len(base))
				continue
			}
			fmt.Fprintf(out, "DELTA   %s vs %s\n", args[1], d)
			for _, f := range onlyBase {
				fmt.Fprintf(out, "   only in %s: %s\n", args[1], f)
			}
			for _, f := range onlyOther {
				fmt.Fprintf(out, "   only in %s: %s\n", d, f)
			}
		}
		fmt.Fprintf(out, "clean pairs: %d/%d\n", clean, len(args)-2)
		return 0
	case "delta":
		fs := flag.NewFlagSet("delta", flag.ContinueOnError)
		fs.SetOutput(errw)
		oldRuns := fs.String("old", "", "comma-separated run directories of the old lockfile")
		newRuns := fs.String("new", "", "comma-separated run directories of the new lockfile")
		if err := fs.Parse(args[1:]); err != nil || *oldRuns == "" || *newRuns == "" {
			fmt.Fprintln(errw, usage)
			return 2
		}
		load := func(list string) ([][]facts.Fact, []string, error) {
			var all [][]facts.Fact
			var reasons []string
			for _, d := range strings.Split(list, ",") {
				f, reason, err := check.LoadRun(d)
				if err != nil {
					return nil, nil, err
				}
				all = append(all, f)
				if reason != "" {
					reasons = append(reasons, reason)
				}
			}
			return all, reasons, nil
		}
		o, r1, err := load(*oldRuns)
		if err != nil {
			fmt.Fprintln(errw, "delta:", err)
			return 1
		}
		n, r2, err := load(*newRuns)
		if err != nil {
			fmt.Fprintln(errw, "delta:", err)
			return 1
		}
		res := facts.Compare(o, n)
		res.Reasons = append(r1, r2...)
		res.Inconclusive = len(res.Reasons) > 0
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Fprintln(out, string(b))
		return 0
	case "run":
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		fs.SetOutput(errw)
		project := fs.String("project", "", "project directory to copy and test")
		subdir := fs.String("subdir", "", "directory below the project that holds package.json")
		outDir := fs.String("out", "", "output directory for the trace and metadata")
		tool := fs.String("tool-root", "", "directory holding node_modules/.bin/{node,npm}")
		cache := fs.String("npm-cache", "", "npm cache directory for the prefetch (default: inside --out)")
		timeout := fs.Duration("timeout", 5*time.Minute, "limit for the sandboxed test run")
		keep := fs.Bool("keep-work", false, "keep the per-run project copy and fake homes (large)")
		skip := fs.Bool("no-install-scripts", false, "do not run the dependencies' install scripts")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if *project == "" || *outDir == "" || *tool == "" {
			fmt.Fprintln(errw, "run: --project, --out and --tool-root are required")
			return 2
		}
		m, err := runner.Run(context.Background(), runner.Options{
			ProjectRoot: *project, Subdir: *subdir, OutDir: *outDir, ToolRoot: *tool, NpmCache: *cache,
			TestCmd: fs.Args(), Timeout: *timeout, KeepWork: *keep, SkipInstallScripts: *skip,
		})
		if err != nil {
			fmt.Fprintln(errw, "run:", err)
			return 1
		}
		fmt.Fprintf(out, "exit=%d trace_bytes=%d duration_ms=%d timed_out=%v out=%s\n", m.ExitCode, m.TraceBytes, m.DurationMs, m.TimedOut, *outDir)
		return 0
	case "check":
		return runCheck(args[1:], out, errw)
	}
	fmt.Fprintln(errw, "unknown command:", args[0])
	return 2
}

func runCheck(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(errw)
	var o check.Options
	r := &o.Runner
	fs.StringVar(&r.ProjectRoot, "project", "", "project directory to copy and test")
	fs.StringVar(&r.Subdir, "subdir", "", "directory below the project that holds package.json")
	fs.StringVar(&r.ToolRoot, "tool-root", "", "directory holding node_modules/.bin/{node,npm}")
	fs.StringVar(&r.NpmCache, "npm-cache", "", "npm cache directory for the prefetch (default: inside --out)")
	fs.DurationVar(&r.Timeout, "timeout", 5*time.Minute, "limit for each sandboxed test run")
	fs.BoolVar(&r.SkipInstallScripts, "no-install-scripts", false, "do not run the dependencies' install scripts")
	fs.BoolVar(&r.KeepWork, "keep-work", false, "keep the per-run project copies and fake homes (large)")
	fs.StringVar(&o.Base, "base", "", "lockfile before the bump; a package.json next to it is used too")
	fs.StringVar(&o.Head, "head", "", "lockfile after the bump; a package.json next to it is used too")
	fs.StringVar(&o.OutDir, "out", "", "directory for traces and report.json (default: a new temp directory)")
	fs.IntVar(&o.Runs, "runs", 5, "runs per side")
	fs.IntVar(&o.Jobs, "jobs", 1, "runs in parallel; can make time-sensitive tests fail")
	if err := fs.Parse(args); err != nil {
		return check.ExitError
	}
	r.TestCmd = fs.Args()
	if r.ProjectRoot == "" || r.ToolRoot == "" || o.Base == "" || o.Head == "" {
		fmt.Fprintln(errw, "check: --project, --base, --head and --tool-root are required")
		return check.ExitError
	}
	fail := func(err error) int {
		fmt.Fprintln(errw, "check:", err)
		return check.ExitError
	}
	if o.OutDir == "" {
		d, err := os.MkdirTemp("", "behaviordiff-")
		if err != nil {
			return fail(err)
		}
		o.OutDir = d
	}
	fmt.Fprintln(errw, "check: writing runs to", o.OutDir)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep, err := check.Run(ctx, o)
	if err != nil {
		return fail(err)
	}
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(o.OutDir, "report.json"), append(b, '\n'), 0o644); err != nil {
		return fail(err)
	}
	fmt.Fprint(out, check.Markdown(rep))
	return rep.ExitCode()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
