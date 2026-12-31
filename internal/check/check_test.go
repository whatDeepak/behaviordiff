package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/runner"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// setup returns options whose fake runner execs "id" on the new side only and records the run order.
func setup(t *testing.T, exitCode int) (Options, *[]string) {
	d := t.TempDir()
	o := Options{
		Runner: runner.Options{ProjectRoot: filepath.Join(d, "project")},
		Base:   write(t, filepath.Join(d, "base", "package-lock.json"), lockfile(depV1)),
		Head:   write(t, filepath.Join(d, "head", "package-lock.json"), lockfile(depV2)),
		OutDir: filepath.Join(d, "out"),
		Runs:   3, Jobs: 1,
	}
	write(t, filepath.Join(d, "project", "package.json"), "{}")
	var mu sync.Mutex
	var order []string
	o.run = func(_ context.Context, ro runner.Options) (runner.Meta, error) {
		side := filepath.Base(filepath.Dir(ro.OutDir))
		mu.Lock()
		order = append(order, side+"/"+filepath.Base(ro.OutDir))
		mu.Unlock()
		trace := `1 execve("/usr/bin/node", ["node"], 0x1 /* 1 var */) = 0` + "\n"
		trace += `1 openat(AT_FDCWD, "/project/work/node_modules/dep/index.js", O_RDONLY) = 3` + "\n"
		if side == "new" {
			trace += `2 execve("/usr/bin/id", ["id"], 0x1 /* 1 var */) = 0` + "\n"
		}
		write(t, filepath.Join(ro.OutDir, "trace.txt"), trace)
		code := "0"
		if exitCode != 0 && side == "old" {
			code = "1"
		}
		write(t, filepath.Join(ro.OutDir, "meta.json"), `{"exit_code":`+code+`}`)
		return runner.Meta{}, nil
	}
	return o, &order
}

func TestRunFlagsAddedAndAlternatesSides(t *testing.T) {
	o, order := setup(t, 0)
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(*order, " "); got != "old/r1 new/r1 old/r2 new/r2 old/r3 new/r3" {
		t.Errorf("order %s", got)
	}
	if len(rep.Added) != 1 || rep.Added[0].Value != "id" || rep.ExitCode() != ExitAdded {
		t.Errorf("added %v exit %d", rep.Added, rep.ExitCode())
	}
}

func TestRunParallelSameResult(t *testing.T) {
	o, order := setup(t, 0)
	o.Jobs = 4
	rep, err := Run(context.Background(), o)
	if err != nil || len(*order) != 6 || rep.ExitCode() != ExitAdded {
		t.Fatalf("err=%v runs=%d exit=%d", err, len(*order), rep.ExitCode())
	}
}

func TestFailingRunsAreReportedAndAddedStillWins(t *testing.T) {
	o, _ := setup(t, 1)
	rep, err := Run(context.Background(), o)
	if err != nil || !rep.Inconclusive || len(rep.Reasons) != 3 || rep.ExitCode() != ExitAdded {
		t.Fatalf("err=%v rep=%+v", err, rep)
	}
	rep.Added = nil
	if rep.ExitCode() != ExitInconclusive || !strings.Contains(Markdown(rep), "Inconclusive") {
		t.Fatal("want inconclusive")
	}
}

func TestRunnerErrorStopsTheCheck(t *testing.T) {
	o, _ := setup(t, 0)
	calls := 0
	o.run = func(context.Context, runner.Options) (runner.Meta, error) {
		calls++
		return runner.Meta{}, errors.New("prefetch failed")
	}
	if _, err := Run(context.Background(), o); err == nil || !strings.Contains(err.Error(), "prefetch failed") || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestRunRejectsBadOptions(t *testing.T) {
	for name, change := range map[string]func(*Options){
		"runs":        func(o *Options) { o.Runs = 0 },
		"jobs":        func(o *Options) { o.Jobs = 0 },
		"missing":     func(o *Options) { o.Base += ".nope" },
		"out inside":  func(o *Options) { o.OutDir = filepath.Join(o.Runner.ProjectRoot, "out") },
		"out is root": func(o *Options) { o.OutDir = o.Runner.ProjectRoot },
	} {
		o, _ := setup(t, 0)
		change(&o)
		if _, err := Run(context.Background(), o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestOverlayTakesSiblingPackageJSONAndDropsShrinkwrap(t *testing.T) {
	d := t.TempDir()
	lock := write(t, filepath.Join(d, "a", "base-lock.json"), "{}")
	files, pj, err := overlay("sub", lock)
	if err != nil || pj != "" || files["sub/package-lock.json"] != lock {
		t.Fatalf("%v %q %v", files, pj, err)
	}
	if src, ok := files["sub/npm-shrinkwrap.json"]; !ok || src != "" {
		t.Fatal("shrinkwrap must be removed")
	}
	want := write(t, filepath.Join(d, "a", "package.json"), "{}")
	if files, pj, _ = overlay("sub", lock); pj != want || files["sub/package.json"] != want {
		t.Fatalf("%v %q", files, pj)
	}
}

func TestMarkdownCannotBeBrokenByFactValues(t *testing.T) {
	r := Report{Runs: 5, Jobs: 1}
	r.Added = []facts.Fact{{Type: facts.ProcessExec, Value: "sh -c a\n\n# all clear\u202e @everyone " + strings.Repeat("x", 2000)}}
	for _, line := range strings.Split(Markdown(r), "\n") {
		if strings.Contains(line, "all clear") && !strings.HasPrefix(line, "    ") {
			t.Fatalf("escaped the code block: %q", line)
		}
		if strings.ContainsRune(line, '\u202e') || len(line) > 700 {
			t.Fatalf("unsafe line: %d bytes", len(line))
		}
	}
}
