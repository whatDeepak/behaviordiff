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
			write(t, filepath.Join(ro.OutDir, "meta.json"), `{"install_failed":[{"package":"`+p+`","event":"postinstall","exit":1}]}`)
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
		"changed package": func(string, string) string { return "node_modules/dep" },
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
