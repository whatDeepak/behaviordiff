package runner

import "github.com/whatDeepak/behaviordiff/internal/sandbox"

// scriptShell runs one lifecycle script for npm and reports success, so that npm goes on to the other
// packages' scripts: npm stops at the first failure, and one script that needs the network would hide
// all those after it. A failure is noted by asking for a path that does not exist, which only the
// trace records, so no script can erase it. Scripts started by a script (`npm run x || y`) get plain
// /bin/sh and keep their own status.
const scriptShell = `#!/bin/sh
export npm_config_script_shell=/bin/sh
/bin/sh "$@"
rc=$?
[ "$rc" = 0 ] || [ -e "` + sandbox.FailedScripts + `/$npm_lifecycle_event/$rc$npm_package_json" ]
exit 0
`
