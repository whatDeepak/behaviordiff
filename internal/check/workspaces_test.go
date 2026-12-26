package check

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/whatDeepak/behaviordiff/internal/runner"
)

const (
	wsRoot = `{"name":"w","workspaces":["packages/*"]}`
	wsLock = `{"lockfileVersion":3,"packages":{"":{},"packages/app":{},%s"node_modules/dep":{"version":"1"}}}`
)

func workspaceLock(members ...string) string {
	extra := ""
	for _, m := range members {
		extra += `"` + m + `":{},`
	}
	return strings.Replace(wsLock, "%s", extra, 1)
}

// workspaceSetup is setup with a workspace: the project holds the head's manifests, and the base ones
// sit beside the base lockfile, as --base-ref writes them.
func workspaceSetup(t *testing.T) (Options, *map[string]map[string]string, *[]string) {
	t.Helper()
	o, _ := setup(t, 0)
	project, base := o.Runner.ProjectRoot, filepath.Dir(o.Base)
	write(t, o.Base, workspaceLock("packages/gone"))
	o.Head = write(t, filepath.Join(project, "package-lock.json"), workspaceLock("packages/added"))
	write(t, filepath.Join(base, "package.json"), wsRoot)
	write(t, filepath.Join(project, "package.json"), wsRoot)
	write(t, filepath.Join(base, "packages/app/package.json"), `{"dependencies":{"dep":"1"},"scripts":{"t":"old"}}`)
	write(t, filepath.Join(project, "packages/app/package.json"), `{"dependencies":{"dep":"2"},"scripts":{"t":"new"}}`)
	write(t, filepath.Join(base, "packages/gone/package.json"), `{"name":"gone"}`)
	write(t, filepath.Join(project, "packages/added/package.json"), `{"name":"added"}`)
	inner := o.run
	var mu sync.Mutex
	seen, members := map[string]map[string]string{}, []string{}
	o.run = func(ctx context.Context, ro runner.Options) (runner.Meta, error) {
		side := filepath.Base(filepath.Dir(ro.OutDir))
		files := map[string]string{}
		for rel, src := range ro.Overlay {
			if src == "" {
				files[rel] = "removed"
				continue
			}
			b, _ := os.ReadFile(src)
			files[rel] = strings.Join(strings.Fields(string(b)), "")
		}
		mu.Lock()
		seen[side], members = files, ro.Members
		mu.Unlock()
		return inner(ctx, ro)
	}
	return o, &seen, &members
}

func TestWorkspaceMembersGetTheBaseDependencies(t *testing.T) {
	o, seen, members := workspaceSetup(t)
	if _, err := Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	old := (*seen)["old"]
	for rel, want := range map[string]string{
		"packages/app/package.json":   `{"dependencies":{"dep":"1"},"scripts":{"t":"new"}}`,
		"packages/added/package.json": "removed",
		"packages/gone/package.json":  `{"name":"gone"}`,
	} {
		if old[rel] != want {
			t.Errorf("old %s = %q, want %q", rel, old[rel], want)
		}
	}
	if !slices.Equal(*members, []string{"packages/added", "packages/app", "packages/gone"}) {
		t.Errorf("members %v", *members)
	}
}

// Without "workspaces", a local directory in the lockfile is handled as before.
func TestLocalDirectoriesAreNotMembersWithoutWorkspaces(t *testing.T) {
	o, seen, members := workspaceSetup(t)
	write(t, filepath.Join(filepath.Dir(o.Base), "package.json"), `{}`)
	write(t, filepath.Join(o.Runner.ProjectRoot, "package.json"), `{}`)
	if _, err := Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if _, ok := (*seen)["old"]["packages/app/package.json"]; ok || len(*members) != 0 {
		t.Errorf("old %v members %v", (*seen)["old"], *members)
	}
}

// Member paths come from a lockfile the pull request's author wrote.
func TestWorkspaceMemberPathsThatLeaveTheProjectAreRefused(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, Options){
		"parent":   func(t *testing.T, o Options) { write(t, o.Head, workspaceLock("../out")) },
		"absolute": func(t *testing.T, o Options) { write(t, o.Base, workspaceLock("/etc")) },
		"unclean":  func(t *testing.T, o Options) { write(t, o.Head, workspaceLock("packages/../../x")) },
		"linked folder": func(t *testing.T, o Options) {
			write(t, o.Head, workspaceLock("packages/link"))
			other := t.TempDir()
			write(t, filepath.Join(other, "package.json"), `{}`)
			os.Symlink(other, filepath.Join(o.Runner.ProjectRoot, "packages/link"))
		},
		"linked manifest": func(t *testing.T, o Options) {
			p := filepath.Join(o.Runner.ProjectRoot, "packages/app/package.json")
			os.Remove(p)
			os.Symlink("/etc/hostname", p)
		},
	} {
		o, seen, _ := workspaceSetup(t)
		prepare(t, o)
		if _, err := Run(context.Background(), o); err == nil || len(*seen) != 0 {
			t.Errorf("%s: err=%v, ran %v", name, err, *seen)
		}
	}
}

// A package nested under a member is an installed package like any other.
func TestAFailureNestedUnderAMemberCanBeExcused(t *testing.T) {
	f := installFailure{pkg: "packages/app/node_modules/x", event: "postinstall", exit: 1}
	w, r := judgeFailures(map[installFailure]*seenFailure{f: {runs: 2}}, Coverage{}, "", 2)
	if len(w) != 1 || len(r) != 0 {
		t.Errorf("warnings %v reasons %v", w, r)
	}
	own := installFailure{pkg: "packages/app", event: "prepare", exit: 1}
	if w, r := judgeFailures(map[installFailure]*seenFailure{own: {runs: 2}}, Coverage{}, "", 2); len(w) != 0 || len(r) != 1 {
		t.Errorf("a member's own script: warnings %v reasons %v", w, r)
	}
}

// npm accepts a byte order mark; encoding/json does not.
func TestAByteOrderMarkInAManifestIsAccepted(t *testing.T) {
	const bom = "\ufeff"
	if m, err := Members([]byte(bom+wsRoot), []byte(workspaceLock())); err != nil || len(m) != 1 {
		t.Errorf("members %v err %v", m, err)
	}
	if _, err := Members([]byte(bom+"{}"), []byte(`{}`)); err != nil {
		t.Errorf("no workspaces: %v", err)
	}
	b, err := baseManifest([]byte(bom+`{"dependencies":{"a":"1"}}`), []byte(bom+`{"dependencies":{"a":"2"}}`))
	if err != nil || !strings.Contains(string(b), `"a":"1"`) {
		t.Errorf("merged %s err %v", b, err)
	}
}
