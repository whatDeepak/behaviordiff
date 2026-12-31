package check

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/runner"
)

func lockfile(entries string) string {
	return `{"lockfileVersion":3,"packages":{"":{"name":"p"}` + entries + `}}`
}

const (
	depV1 = `,"node_modules/dep":{"version":"1.0.0","integrity":"a"}`
	depV2 = `,"node_modules/dep":{"version":"2.0.0","integrity":"b"}`
)

// covered runs a check in which every run of both sides opens the given files.
func covered(t *testing.T, subdir, base, head string, opens ...string) (Report, string) {
	o, _ := setup(t, 0)
	o.Runner.Subdir = subdir
	write(t, filepath.Join(o.Runner.ProjectRoot, subdir, "package.json"), "{}")
	write(t, o.Base, base)
	write(t, o.Head, head)
	trace := `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
	for _, p := range opens {
		trace += `1 openat(AT_FDCWD, "` + p + `", O_RDONLY) = 3` + "\n"
	}
	o.run = func(_ context.Context, ro runner.Options) (runner.Meta, error) {
		write(t, filepath.Join(ro.OutDir, "trace.txt"), trace)
		return runner.Meta{}, nil
	}
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return rep, Markdown(rep)
}

func TestCoverageVerdicts(t *testing.T) {
	other := `,"node_modules/other":{"version":"1.0.0"}`
	nested := `,"node_modules/dep/node_modules/in":{"version":"1.0.0"}`
	for _, c := range []struct {
		name, subdir, base, head string
		opens                    []string
		exit                     int
		say                      []string
	}{
		{"never opened", "", depV1, depV2, []string{"/project/work/index.js"}, ExitInconclusive,
			[]string{"never opened a file in any of the 1 changed"}},
		{"only package.json", "", depV1, depV2, []string{"/project/work/node_modules/dep/package.json"}, ExitInconclusive,
			[]string{"never opened"}},
		{"nested package is not its parent", "", depV1 + nested, depV2 + nested,
			[]string{"/project/work/node_modules/dep/node_modules/in/i.js"}, ExitInconclusive, []string{"never opened"}},
		{"some opened", "", depV1, depV2 + other, []string{"/project/work/node_modules/dep/index.js"}, ExitClean,
			[]string{"opened files in 1 of 2 changed", "node_modules/other"}},
		{"scoped, in a subdir", "app", "", `,"node_modules/@s/n":{"version":"1.0.0"}`,
			[]string{"/project/work/app/node_modules/@s/n/i.js"}, ExitClean, []string{"opened files in 1 of 1 changed"}},
		{"same version, new integrity", "", depV1, `,"node_modules/dep":{"version":"1.0.0","integrity":"z"}`,
			nil, ExitInconclusive, []string{"never opened"}},
		{"only removals", "", depV1, "", nil, ExitClean, []string{"only removes packages"}},
		{"nothing differs", "", depV1, depV1, nil, ExitClean, []string{"No package changed"}},
	} {
		rep, md := covered(t, c.subdir, lockfile(c.base), lockfile(c.head), c.opens...)
		if rep.ExitCode() != c.exit {
			t.Errorf("%s: exit %d, want %d", c.name, rep.ExitCode(), c.exit)
		}
		for _, s := range c.say {
			if !strings.Contains(md, s) {
				t.Errorf("%s: report lacks %q:\n%s", c.name, s, md)
			}
		}
		if strings.Contains(md, "could not be fully checked") {
			t.Errorf("%s: report claims runs failed", c.name)
		}
	}
}

func TestCoverageUnknownWithoutPackagesMap(t *testing.T) {
	rep, md := covered(t, "", `{"lockfileVersion":1,"dependencies":{}}`, `{"lockfileVersion":1,"dependencies":{}}`)
	if rep.ExitCode() != ExitInconclusive || !strings.Contains(md, "ould not tell which packages changed") {
		t.Errorf("exit %d:\n%s", rep.ExitCode(), md)
	}
}

// The lockfile comes from the pull request, and npm reads its keys case-sensitively.
func TestCoverageIsNotFooledByTheLockfile(t *testing.T) {
	evil := `,"node_modules/dep":{"version":"2.0.0","integrity":"b"`
	for name, head := range map[string]string{
		"other-case entry keys":   lockfile(evil + `,"Version":"1.0.0","Integrity":"a"}`),
		"other-case packages map": `{"lockfileVersion":3,"packages":{"":{}` + depV2 + `},"Packages":{"":{}` + depV1 + `}}`,
		"other-case link":         lockfile(evil + `,"Link":true}`),
		"turned into a link":      lockfile(`,"node_modules/dep":{"resolved":"evil","link":true}`),
	} {
		if rep, md := covered(t, "", lockfile(depV1), head); rep.ExitCode() != ExitInconclusive {
			t.Errorf("%s: exit %d:\n%s", name, rep.ExitCode(), md)
		}
	}
	a := `,"node_modules/dep":{"version":"1.0.0","resolved":"a"}`
	b := `,"node_modules/dep":{"version":"1.0.0","resolved":"b"}`
	if rep, md := covered(t, "", lockfile(a), lockfile(b)); rep.ExitCode() != ExitInconclusive {
		t.Errorf("new resolved: exit %d:\n%s", rep.ExitCode(), md)
	}
}

func TestCoverageComparesWhatNpmReads(t *testing.T) {
	a := `,"node_modules/dep":{"version":"1.0.0"}`
	// Re-escaping a value changes nothing npm installs, so it must not count as a change.
	same := `,"node_modules/dep":{"version":"1\u002e0.0"}`
	if rep, md := covered(t, "", lockfile(a), lockfile(same)); !strings.Contains(md, "No package changed") {
		t.Errorf("re-escaped: exit %d:\n%s", rep.ExitCode(), md)
	}
	for _, field := range []string{`"name":"other"`, `"inBundle":true`, `"bin":{"x":"x.js"}`} {
		head := `,"node_modules/dep":{"version":"1.0.0",` + field + `}`
		if rep, md := covered(t, "", lockfile(a), lockfile(head)); rep.ExitCode() != ExitInconclusive {
			t.Errorf("%s: exit %d:\n%s", field, rep.ExitCode(), md)
		}
	}
	v1 := `{"lockfileVersion":1,"packages":{"":{}` + a + `}}`
	if rep, md := covered(t, "", v1, v1); rep.ExitCode() != ExitInconclusive {
		t.Errorf("lockfileVersion 1: exit %d:\n%s", rep.ExitCode(), md)
	}
}

func TestAnUnresolvedPathIsInconclusive(t *testing.T) {
	o, _ := setup(t, 0)
	inner := o.run
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		m, err := inner(ctx, ro)
		f, ferr := os.OpenFile(filepath.Join(ro.OutDir, "trace.txt"), os.O_APPEND|os.O_WRONLY, 0o644)
		if ferr != nil {
			t.Fatal(ferr)
		}
		defer f.Close()
		f.WriteString(`1 unlink(".bashrc") = 0` + "\n")
		return m, err
	}
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	md := Markdown(rep)
	if !rep.Inconclusive || !strings.Contains(md, "could not be resolved") || strings.Contains(md, "test run succeeded") {
		t.Errorf("exit %d:\n%s", rep.ExitCode(), md)
	}
}
