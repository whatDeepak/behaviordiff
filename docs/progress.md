# Progress

## Day 0 (2026-12-21)

- Environment checked: bwrap, strace, strace-in-bwrap, network isolation all work. Go 1.22.2 ok.
- Market check done. Stop rule looked borderline (Limier, shadow-upgrade); user asked to check Limier first. Limier follow-up read: not tripped (see decisions.md).
- Node 24.24.0 installed from the npm registry (approved); npm 11.21.3 and 12.2.3 verified via npx.
- Go skeleton: `go.mod`, `cmd/behaviordiff` (`version` command) with tests, `.gitignore`.
- Correction: the Day 0 "gofmt clean" check was wrong (PowerShell expanded the command, so it printed nothing). The two Go files lacked a trailing newline; fixed on Day 1.

## Day 1 (2026-12-21) - NOT COMPLETE

Done:
- Pass/fail table written and committed (`efd95cf`) before any trace exists. Frozen.
- 5 malicious fixtures built by `fixtures/build.sh` (v1 and v2 tarballs, old/new host projects with lockfiles, `expected.json`). Nothing executed; no fixture code runs outside the sandbox.
- `fixtures/fixtures_test.go` checks layout, v1 inert, v2 differs, only `*.invalid` / `203.0.113.0/24` hosts, no credential-looking strings. `gofmt`, `go vet`, `go test` pass.
- 8 approved repos cloned to `~/bdiff-samples`.

Blocked: the 20 benign bumps. The 8 repos yield at most 11 bot npm bumps (4 projects), several of them lint plugins, and 5 repos commit no lockfile. Inventory in docs/measurements.md. Asked the user how to proceed; the day's "20 bumps" check is not met.
