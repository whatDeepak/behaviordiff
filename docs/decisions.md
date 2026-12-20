# Decisions

## 2026-12-21 Day 0: market check

Searches run 2026-12-21 (web search excerpts plus one page read). Anything not fully read is marked.

| Tool | What it does | Overlap with Behaviordiff-RT |
| --- | --- | --- |
| kojuto (RalianENG/kojuto, Go, MIT, v0.5.0, 2026-04-05) | Scans one npm/PyPI package in a Docker sandbox; probes: eBPF or strace | No paired old/new, no project tests (excerpt only) |
| ossf/package-analysis, SafeDep, Socket, StepSecurity | As in HANDOFF section 3 | Not re-verified today. Socket (static capability alerts on updates) and StepSecurity (PR checks: compromised updates, cooldown) show no differential execution in today's excerpts |
| bumpdiff / lockvet | Static lockfile/capability diffs | Runs nothing |
| **Limier** (room215/limier, Go; action room215/limier-action@v2). Page fully read | Runs a *fixture app* with a baseline and a candidate version of a dependency (default 2 repeats per side) in a Docker container. eBPF/bpftrace telemetry scoped to the cgroup: `process.exec`, `network.connect`, `file.access`. Compares baseline vs candidate. GitHub Action on `pull_request` renders a verdict comment | **High.** A scenario can add `run: test` with `command: npm test`, but only via a custom fixture and scenario. Default is a generic sample app (`npm-require`, `npm-ci`). Not verified: whether the fixture can be the project itself, whether the default network mode is `none`, license, release date. Its docs say the Docker-socket CI setup "is not a sandbox for untrusted pull request code" |
| **shadow-upgrade** (npm, OX Security radar page, published 2026-11-29 per search excerpt, 0 stars, 303 downloads). **Page not readable (HTTP 410); excerpts only** | `npx shadow-upgrade record -- npm test` records how the packages your code uses behave during tests; the GitHub Action records on the base branch, replays against the upgrade, and posts one PR comment | **Medium-high, unverified.** Runs the project's own tests and posts on the PR. Appears to be JS-level interaction recording, not syscall tracing. No sandbox mentioned in excerpts |

### Stop-rule evaluation

Stop rule: a tool that runs a project's own tests against the old and new dependency version in a sandbox and diffs the behavior on the PR.

Result: **borderline, not cleanly clear.** No single tool was confirmed to do all of it out of the box. Limier covers sandbox + old/new + behavior diff + PR, and can run `npm test` with custom config. shadow-upgrade covers project tests + old/new + PR, but at the JS level and with no stated sandbox. Surfaced to the user for a decision before any code is written.

Differences that would remain if the user proceeds: offline-by-construction two-phase run (prefetch with scripts off, tests with no network), fake HOME with canary credentials, strace (no root/eBPF, works in WSL2), noise floor from old-lockfile reruns and the set-subtraction flag rule.

## 2026-12-21 Day 0: environment

- WSL2 Ubuntu-24.04, kernel 5.15.167.4-microsoft-standard-WSL2. Repo at `~/behaviordiff`.
- Installed and working: go 1.22.2, git 2.43.0, bubblewrap, strace, gcc.
- `bwrap --unshare-user --unshare-net --ro-bind / / true`: ok. `curl` inside it fails with exit 6 (DNS), so the network is isolated.
- `strace -f -o /tmp/t.txt true` writes a trace (31 lines); `strace` also runs inside bwrap (exit 0).
- **Missing:** Node is 18.19.1 and npm 9.2.0 (apt). npm 11 and npm 12 need a newer Node, and no version manager is installed. Installing nvm or fnm downloads from outside the npm registry, so this needs the user's approval (alternative: the `node` package from the npm registry).
- No system settings were changed.

## Normalization rules

(none yet; each rule is recorded here with the example that justified it)
