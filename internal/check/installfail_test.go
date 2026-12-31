package check

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// failing is setup with install scripts that fail; which names the package for a side and run.
func failing(t *testing.T, which func(side, run string) string) Report {
	t.Helper()
	o, _ := setup(t, 0)
	fake := o.run
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		m, err := fake(ctx, ro)
		if p := which(filepath.Base(filepath.Dir(ro.OutDir)), filepath.Base(ro.OutDir)); p != "" {
			pkg, opens, _ := strings.Cut(p, " ")
			trace := `5 execve("/bdiff/sh", ["/bdiff/sh"], 0x1 /* 1 var */) = 0` + "\n"
			verb := "openat"
			if o, ok := strings.CutPrefix(opens, "exec:"); ok {
				verb, opens = "execve", o
			}
			if o, ok := strings.CutPrefix(opens, "written:"); ok {
				wrote, read, two := strings.Cut(o, ":")
				opens, o = wrote, wrote
				if two {
					opens = read
				}
				trace = `4 execve("/bdiff/sh", ["/bdiff/sh"], 0x1 /* 1 var */) = 0` + "\n" +
					`4 openat(AT_FDCWD, "/project/work/` + o + `", O_WRONLY|O_APPEND) = 3` + "\n" + trace
			}
			if verb == "execve" {
				trace += `5 clone(child_stack=NULL, flags=SIGCHLD) = 6` + "\n"
				trace += `6 execve("/project/work/` + opens + `", ["x"], 0x1 /* 1 var */) = 0` + "\n"
			} else if opens != "" {
				trace += `5 clone(child_stack=NULL, flags=SIGCHLD) = 6` + "\n"
				trace += `6 openat(AT_FDCWD, "/project/work/` + opens + `", O_RDONLY) = 3` + "\n"
			}
			trace += `5 newfstatat(AT_FDCWD, "/bdiff-failed/postinstall/1/project/work/` + pkg + `/package.json", 0x1, 0) = -1 ENOENT (No such file or directory)` + "\n"
			write(t, filepath.Join(ro.OutDir, "trace-install.txt"), trace)
		}
		return m, err
	}
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestSameFailureInAnUnchangedPackageOnlyWarns(t *testing.T) {
	rep := failing(t, func(string, string) string { return "node_modules/other" })
	if rep.Inconclusive || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "node_modules/other") {
		t.Errorf("inconclusive=%v reasons=%v warnings=%v", rep.Inconclusive, rep.Reasons, rep.Warnings)
	}
	if md := Markdown(rep); !strings.Contains(md, "node_modules/other") {
		t.Errorf("report does not say so:\n%s", md)
	}
}

func TestFailuresThatMakeACheckInconclusive(t *testing.T) {
	for name, which := range map[string]func(side, run string) string{
		"changed package":             func(string, string) string { return "node_modules/dep" },
		"nested in a changed package": func(string, string) string { return "node_modules/dep/node_modules/inner" },
		"unchanged running changed":   func(string, string) string { return "node_modules/other node_modules/dep/index.js" },
		"running a changed tool":      func(string, string) string { return "node_modules/other exec:node_modules/.bin/tool" },
		"running an unknown tool":     func(string, string) string { return "node_modules/other exec:node_modules/.bin/who" },
		"reading changed data":        func(string, string) string { return "node_modules/other node_modules/dep/package.json" },
		"code another script wrote":   func(string, string) string { return "node_modules/other written:node_modules/other/install.js" },
		"inside a moved folder": func(string, string) string {
			return "node_modules/other written:node_modules/other/lib:node_modules/other/lib/x.js"
		},
		"the project running changed": func(string, string) string { return ". node_modules/dep/index.js" },
		"new side only": func(side, _ string) string {
			if side == "new" {
				return "node_modules/other"
			}
			return ""
		},
		"some runs only": func(_, run string) string {
			if run == "r1" {
				return "node_modules/other"
			}
			return ""
		},
	} {
		rep := failing(t, which)
		if !rep.Inconclusive || len(rep.Warnings) != 0 || len(rep.Reasons) == 0 {
			t.Errorf("%s: inconclusive=%v reasons=%v warnings=%v", name, rep.Inconclusive, rep.Reasons, rep.Warnings)
		}
	}
}
