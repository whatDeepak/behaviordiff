package check

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/facts"
	"github.com/whatDeepak/behaviordiff/internal/runner"
)

// A package from an earlier run can leave symlinks behind; a second check must not write through them.
func TestRunRefusesAUsedOutDir(t *testing.T) {
	o, order := setup(t, 0)
	write(t, filepath.Join(o.OutDir, "old", "r1", "home", "leftover"), "x")
	if _, err := Run(context.Background(), o); err == nil || len(*order) != 0 {
		t.Fatalf("err=%v runs=%d", err, len(*order))
	}
}

// npm would install from another directory's lockfile, so both sides would be identical.
func TestRunRefusesTreesThatIgnoreTheLockfile(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, o *Options){
		"subdir without package.json": func(t *testing.T, o *Options) {
			o.Runner.Subdir = "docs"
			os.MkdirAll(filepath.Join(o.Runner.ProjectRoot, "docs"), 0o755)
		},
		"workspace member": func(t *testing.T, o *Options) {
			write(t, filepath.Join(o.Runner.ProjectRoot, "package.json"), `{"workspaces":["packages/*"]}`)
			write(t, filepath.Join(o.Runner.ProjectRoot, "packages", "app", "package.json"), `{}`)
			o.Runner.Subdir = "packages/app"
		},
		"subdir outside the project": func(t *testing.T, o *Options) { o.Runner.Subdir = "../base" },
	} {
		o, order := setup(t, 0)
		prepare(t, &o)
		if _, err := Run(context.Background(), o); err == nil || len(*order) != 0 {
			t.Errorf("%s: err=%v runs=%d", name, err, len(*order))
		}
	}
}

func TestMarkdownKeepsEveryTypeAndFitsAComment(t *testing.T) {
	var many []facts.Fact
	long := strings.Repeat("\u202e", 600)
	for _, ty := range []string{"dns_query", "file_read_sensitive", "file_write_outside_workspace", "net_connect", "persistence_write", "process_exec"} {
		for i := 0; i < 200; i++ {
			many = append(many, facts.Fact{Type: ty, Value: fmt.Sprintf("%s-%d %s", ty, i, long)})
		}
	}
	md := Markdown(Report{Result: facts.Result{Added: many, Removed: many, UnstableOld: many, UnstableNew: many}, Runs: 5, Jobs: 1})
	if len(md) > 65000 {
		t.Errorf("comment is %d bytes", len(md))
	}
	for _, want := range []string{"persistence_write-0", "process_exec-0", "see report.json", "Limits:"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestOverlayRefusesSymlinks(t *testing.T) {
	d := t.TempDir()
	real := write(t, filepath.Join(d, "host", "secret"), "{}")
	link := filepath.Join(d, "a", "package-lock.json")
	os.MkdirAll(filepath.Dir(link), 0o755)
	os.Symlink(real, link)
	if _, _, err := overlay("", link); err == nil {
		t.Error("symlinked lockfile accepted")
	}
	lock := write(t, filepath.Join(d, "b", "package-lock.json"), "{}")
	os.Symlink(real, filepath.Join(d, "b", "package.json"))
	if _, _, err := overlay("", lock); err == nil {
		t.Error("symlinked package.json accepted")
	}
}

func TestRunRefusesPathsThroughSymlinks(t *testing.T) {
	o, order := setup(t, 0)
	host := filepath.Dir(write(t, filepath.Join(t.TempDir(), "package-lock.json"), "{}"))
	os.Symlink(host, filepath.Join(o.Runner.ProjectRoot, "app"))
	o.Head = filepath.Join(o.Runner.ProjectRoot, "app", "package-lock.json")
	if _, err := Run(context.Background(), o); err == nil || !strings.Contains(err.Error(), "symlink") || len(*order) != 0 {
		t.Fatalf("err=%v runs=%d", err, len(*order))
	}
}

func TestRunRefusesSymlinkedProjectOutsideLockAndUsedOut(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, o *Options){
		"project through a symlink": func(t *testing.T, o *Options) {
			link := filepath.Join(t.TempDir(), "link")
			os.Symlink(filepath.Dir(o.Runner.ProjectRoot), link)
			o.Runner.ProjectRoot = filepath.Join(link, "project") + "/"
		},
		"lockfile outside the project through a symlink": func(t *testing.T, o *Options) {
			link := filepath.Join(t.TempDir(), "link")
			os.Symlink(filepath.Dir(o.Head), link)
			o.Head = filepath.Join(link, "package-lock.json")
		},
		"out holds a planted npm-cache": func(t *testing.T, o *Options) {
			os.MkdirAll(o.OutDir, 0o755)
			os.Symlink(t.TempDir(), filepath.Join(o.OutDir, "npm-cache"))
		},
	} {
		o, order := setup(t, 0)
		prepare(t, &o)
		if _, err := Run(context.Background(), o); err == nil || len(*order) != 0 {
			t.Errorf("%s: err=%v runs=%d", name, err, len(*order))
		}
	}
}

// A head-side prefetch must not be able to change what the base side installs from.
func TestDefaultCacheIsNotSharedBetweenSides(t *testing.T) {
	o, _ := setup(t, 0)
	inner := o.run
	var mu sync.Mutex
	caches := map[string]string{}
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		mu.Lock()
		caches[filepath.Base(filepath.Dir(ro.OutDir))] = ro.NpmCache
		mu.Unlock()
		return inner(ctx, ro)
	}
	if _, err := Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if caches["old"] == "" || caches["old"] == caches["new"] {
		t.Fatalf("caches %v", caches)
	}
}

// Both sides must run the head's scripts and config; only the dependencies come from the base.
func TestBothSidesRunTheHeadsTests(t *testing.T) {
	o, _ := setup(t, 0)
	write(t, filepath.Join(filepath.Dir(o.Base), "package.json"), `{"dependencies":{"a":"1"},"scripts":{"test":"old"}}`)
	write(t, filepath.Join(filepath.Dir(o.Head), "package.json"), `{"dependencies":{"a":"2"},"devDependencies":{"b":"1"},"scripts":{"test":"new"}}`)
	inner := o.run
	var mu sync.Mutex
	seen := map[string]string{}
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		b, _ := os.ReadFile(ro.Overlay["package.json"])
		mu.Lock()
		seen[filepath.Base(filepath.Dir(ro.OutDir))] = strings.Join(strings.Fields(string(b)), "")
		mu.Unlock()
		return inner(ctx, ro)
	}
	if _, err := Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if want := `{"dependencies":{"a":"1"},"scripts":{"test":"new"}}`; seen["old"] != want {
		t.Errorf("old side package.json %s, want %s", seen["old"], want)
	}
}
