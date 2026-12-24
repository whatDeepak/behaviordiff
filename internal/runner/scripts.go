package runner

import (
	"cmp"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/whatDeepak/behaviordiff/internal/sandbox"
)

// scriptShell runs one lifecycle script for npm, notes a failure and reports success, so that npm goes
// on to the other packages' scripts: npm stops at the first failure, and one script that needs the
// network would hide all those after it. Scripts started by a script (`npm run x || y`) keep their
// own status. eval in a subshell starts no second shell, so the trace shows what npm asked for.
const scriptShell = `#!/bin/sh
[ -z "$BDIFF_SCRIPT" ] || exec /bin/sh "$@"
export BDIFF_SCRIPT=1
( eval "$2" )
rc=$?
[ "$rc" = 0 ] || printf '%s\t%s\t%s\n' "$npm_package_json" "$npm_lifecycle_event" "$rc" >> ` + sandbox.FailedScripts + `
exit 0
`

// InstallFailure is one install script that did not succeed.
type InstallFailure struct {
	// Package is the directory of the failing package relative to subdir, which for an installed one
	// is its lockfile key. It is empty for the project itself.
	Package string `json:"package"`
	Event   string `json:"event"`
	Exit    int    `json:"exit"`
}

// maxFailureLog bounds what is read of a file the scripts can write.
const maxFailureLog = 64 << 10

// readFailures reads the failures the script shell noted. ok is false if they cannot be trusted to be
// complete: the scripts can write the file, or put something else in its place.
func readFailures(name, subdir string) (out []InstallFailure, ok bool) {
	st, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return nil, true
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxFailureLog {
		return nil, false
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFailureLog))
	if err != nil {
		return nil, false
	}
	work := path.Join(sandbox.WorkDir, subdir) + "/"
	for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if line == "" {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) != 3 {
			return nil, false
		}
		code, err := strconv.Atoi(p[2])
		if err != nil {
			return nil, false
		}
		dir := path.Dir(p[0]) + "/"
		out = append(out, InstallFailure{Package: strings.TrimSuffix(strings.TrimPrefix(dir, work), "/"), Event: p[1], Exit: code})
	}
	slices.SortFunc(out, func(a, b InstallFailure) int {
		return cmp.Or(strings.Compare(a.Package, b.Package), strings.Compare(a.Event, b.Event), cmp.Compare(a.Exit, b.Exit))
	})
	return slices.Compact(out), true
}
