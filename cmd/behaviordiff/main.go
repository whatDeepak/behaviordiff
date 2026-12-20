// Command behaviordiff reports the behaviors a dependency bump added when a project's tests run.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"behaviordiff/internal/runner"
)

const version = "0.0.0-spike"

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "usage: behaviordiff version | run --project DIR [--subdir D] --out DIR --tool-root DIR")
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(out, version)
		return 0
	case "run":
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		fs.SetOutput(errw)
		project := fs.String("project", "", "project directory to copy and test")
		subdir := fs.String("subdir", "", "directory below the project that holds package.json")
		outDir := fs.String("out", "", "output directory for the trace and metadata")
		tool := fs.String("tool-root", "", "directory holding node_modules/.bin/{node,npm}")
		timeout := fs.Duration("timeout", 5*time.Minute, "limit for the sandboxed test run")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		if *project == "" || *outDir == "" || *tool == "" {
			fmt.Fprintln(errw, "run: --project, --out and --tool-root are required")
			return 2
		}
		m, err := runner.Run(context.Background(), runner.Options{
			ProjectRoot: *project, Subdir: *subdir, OutDir: *outDir, ToolRoot: *tool,
			TestCmd: fs.Args(), Timeout: *timeout,
		})
		if err != nil {
			fmt.Fprintln(errw, "run:", err)
			return 1
		}
		fmt.Fprintf(out, "exit=%d trace_bytes=%d duration_ms=%d timed_out=%v out=%s\n", m.ExitCode, m.TraceBytes, m.DurationMs, m.TimedOut, *outDir)
		return 0
	}
	fmt.Fprintln(errw, "unknown command:", args[0])
	return 2
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
