# behaviordiff

Behaviordiff-RT: open-source Go CLI (Linux only, single binary). Runs a project's tests under the old and new lockfile in a bubblewrap sandbox with strace, and reports only the behaviors the bump added. Currently a 7-day spike; see `HANDOFF.md` (source of truth, in `D:\DeCODES\bdiff` on Windows) and `docs/`.

## Verify

- `gofmt -l .` (must print nothing), `go vet ./...`, `go test ./...` (Go files only exist from Day 2 on)
- Nothing else runs in CI yet; there is no remote.

## Workflow

- Every change gets a branch. Never commit to `main`. Spike work lives on `spike/behaviordiff-rt`. One logical commit each, conventional messages, stage files by name.
- Do not push or publish anything unless asked. The user approves every merge.
- Each spike day ends with passing tests, a commit and an entry in `docs/progress.md`. If a day's check fails twice, stop and ask instead of changing the design.
- The repo lives in the WSL Linux filesystem (`~/behaviordiff`), never under `/mnt/c` or `/mnt/d`. Work only inside WSL.

## Safety rules (from HANDOFF section 11)

- Never run a real, untrusted package's install scripts or tests outside the sandbox. Real packages are installed only through `behaviordiff` inside bubblewrap, with a fake HOME.
- Never put real credentials, tokens or keys anywhere: fixtures, tests, logs, commits. Canary values are generated strings.
- Fixtures use only `*.invalid` hosts and `203.0.113.0/24`. No fixture contacts a real host.
- Network is allowed only for the prefetch phase (npm registry) and fixtures' dependencies. Ask before any other network call, including cloning sample repositories. Do not download or execute anything outside the npm registry without asking.
- Do not delete files outside the repository directory. Do not change system settings (sysctl, AppArmor, sudoers) without approval.
- No LLM calls and no telemetry in v1.
- Never change the pass/fail thresholds after seeing results. Hand-check every delta.

## Gotchas

- Dependency-bump PRs must not run real package code with network on: prefetch uses `--ignore-scripts`, tests run offline.
- Ubuntu 24.04 may restrict unprivileged user namespaces; `bwrap` was verified working on 2026-12-21.
- kojuto source may be read for strace-parsing ideas; do not copy or vendor it without asking.

## Decisions not in the repo

- Build only if the spike passes all four thresholds (HANDOFF section 8). Thresholds are written on Day 1 and frozen.
- Reply style and global git rules come from `~/.claude/CLAUDE.md` (claude-northstar); this file only adds project specifics.
