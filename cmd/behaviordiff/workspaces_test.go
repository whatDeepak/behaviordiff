package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// One member moves to the planted version while the other stays, read from a base commit.
func TestCheckAWorkspaceAgainstABaseRef(t *testing.T) {
	prefix := nodeInstall(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fx, _ := filepath.Abs("../../fixtures/fx-workspace")
	sh(t, dir, `cp -r `+fx+`/tarballs . && cp -r `+fx+`/old app
git init -q -b main . && git add . && git -c user.name=t -c user.email=t@t.invalid commit -qm old
cp -r `+fx+`/new/. app/
mkdir -p app/packages/app/node_modules/stale && echo stale > app/packages/app/node_modules/stale/index.js`)
	t.Setenv("PATH", prefix+"/bin:/usr/bin:/bin")
	var out, errw bytes.Buffer
	code := run([]string{"check", "--project", dir, "--subdir", "app", "--base-ref", "main", "--runs", "1", "--out", t.TempDir()}, &out, &errw)
	if code != 1 || !strings.Contains(out.String(), "process_exec") {
		t.Errorf("code=%d\n%s\n%s", code, out.String(), errw.String())
	}
}
