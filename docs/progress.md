# Progress

## Day 0 (2026-12-21)

- Environment checked: bwrap, strace, strace-in-bwrap, network isolation all work. Go 1.22.2 ok. Node 18 / npm 9: npm 11 and 12 not yet available (needs approval, see decisions.md).
- Market check done. Stop rule looked borderline (Limier, shadow-upgrade); user asked to check Limier first. Limier follow-up read: not tripped (see decisions.md).
- Node 24.24.0 installed from the npm registry (approved); npm 11.21.3 and 12.2.3 verified via npx.
- Go skeleton: `go.mod`, `cmd/behaviordiff` (`version` command) with tests, `.gitignore`.
