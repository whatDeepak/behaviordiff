# behaviordiff

Open-source Go CLI (Linux only, single binary). Runs a project's tests under the old and new lockfile
in a bubblewrap sandbox with strace, and reports only the behaviors the update added. How and why:
`docs/design.md`.

## Verify

- `gofmt -l .` (must print nothing), `go vet ./...`, `go test ./...`
- Sandboxed tests run only with `BDIFF_TOOL_ROOT` set to a directory holding `node_modules/.bin/{node,npm}`.

## Workflow

- Every change gets a branch and a pull request. Never commit to `main`. One logical commit each,
  conventional messages, stage files by name.
- Do not push or publish anything unless asked. The maintainer approves every merge.
- Each step ends with passing tests and an entry in `docs/progress.md`. If a check fails twice, stop
  and ask instead of changing the design.

## Safety rules

- Never run a real, untrusted package's install scripts or tests outside the sandbox. Real packages are
  installed only through `behaviordiff` inside bubblewrap, with a fake HOME.
- Never put real credentials, tokens or keys anywhere: fixtures, tests, logs, commits. Canary values are
  generated strings.
- Fixtures use only `*.invalid` hosts and `203.0.113.0/24`. No fixture contacts a real host.
- Network is allowed only for the prefetch phase (npm registry) and fixtures' dependencies. Ask before
  any other network call, including cloning sample repositories. Do not download or execute anything
  outside the npm registry without asking.
- Do not delete files outside the repository directory. Do not change system settings (sysctl, AppArmor,
  sudoers) without approval.
- No LLM calls and no telemetry in v1.
- Never change pass/fail thresholds after seeing results. Hand-check every delta.

## Gotchas

- Dependency-update pull requests must not run real package code with network on: prefetch uses
  `--ignore-scripts`, tests run offline.
- Ubuntu 24.04 may restrict unprivileged user namespaces; `behaviordiff doctor` says so.
