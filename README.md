# behaviordiff

Run a project's own tests under the old lockfile and the new lockfile, in a sandbox, and report only the behaviors the dependency bump **added**. Go, one binary, Linux only (developed on WSL2).

**Status: a spike that passed its own frozen thresholds. Not a finished tool, not a security product.** Read "What this does not show" before trusting anything here.

## What it does

1. **Prefetch** (network on): `npm ci --ignore-scripts` on the host with a clean environment, its own HOME and cache. No package code runs.
2. **Test** (network off): first the install scripts the prefetch skipped (`npm rebuild`), traced, then the project's test command runs inside bubblewrap with `--unshare-net`, an empty root with only `/usr`, `/etc`, the toolchain and the workspace mounted, and a fake HOME holding randomly generated canary credentials. `strace -f` wraps the whole sandbox from outside, so package code cannot touch the trace.
3. **Load** (network off): every new or changed package is then loaded through `require` and `import`, and its commands run with `--help`, in a second traced sandbox run. This reaches packages the tests never open. What loading did is compared separately and marked `(on load)`.
4. **Normalize** the traces into facts: `process_exec`, `net_connect`, `dns_query`, `file_read_sensitive`, `file_write_outside_workspace`, `persistence_write`. Temp names, timestamps, canary tokens, long hex or numbers, semver strings and the order of `--conditions` are normalized away.
5. **Flag rule:** a fact is reported only if it is in **every** new run and in **no** old run. Facts present in some old runs are "unstable", not reported. A run that times out makes the comparison inconclusive. So do failing tests, unless every run on both sides fails with the same exit code and test counts and still opens the same project files; then they are compared and the report says so.

No LLM calls, no telemetry.

## Use

```
go install github.com/whatDeepak/behaviordiff/cmd/behaviordiff@latest   # once the repository is public
behaviordiff doctor
behaviordiff check --base-ref main
```

`doctor` says what this machine is missing, with a fix for each, and changes nothing. `check --base-ref` reads the old `package-lock.json` and `package.json` from that commit or branch (not from where your branch forked) and compares them with the ones in the current directory. It prints a markdown report, usable as a PR comment:

```
behaviordiff check (--base-ref REF | --base OLD_LOCKFILE) [--head NEW_LOCKFILE] [--project DIR] [--subdir D] \
  [--tool-root DIR] [--runs 5] [--jobs 1] [--out DIR] [--npm-cache DIR] [--timeout 5m] [--no-load] [--strict] [--keep-work] [-- test command]
```

`--no-load` skips loading. `--strict` makes any failing test run inconclusive.

`node` and `npm` are the ones on `PATH`. Of an install outside `/usr`, only its `bin`, `lib` and `include` are mounted (not `etc`, where a global `npmrc` may hold tokens), and an install whose folders would show your home directory or `~/.local` is refused. Programs on `PATH` inside a `node_modules` folder are never used. `--base-ref` needs a repository with a `.git` folder, so worktrees of a bare repository and `--separate-git-dir` checkouts are refused. A submodule under `--project` cannot supply the base commit, but if you run the command inside a submodule, its history is the one read.

Exit codes: `0` nothing added, `1` something added, `2` usage or setup error, `3` inconclusive (an install script or test run failed or timed out, its trace left open which process started which or where a relative path was, neither the tests nor loading reached any new or changed package, or a lockfile is not version 2 or 3). The report says how many changed packages the tests opened and how many were only loaded; one is enough for a clean result, so read its list of the others. A `package.json` next to a lockfile is used with it, otherwise the project's own, so keep each lockfile beside the manifest it belongs to. Traces and `report.json` go to `--out` (a new temp directory by default), which must be outside the project and be new or empty. No symlink may appear in the `--project`, `--base`, `--head` or `--out` paths. npm workspaces are not supported.

During the test run, `io_uring` is unavailable (work done through it would not be traced), no new user namespace can be created (a mount could rename the fake home), and a child that asks not to be traced is refused. Test suites that need any of these, such as a browser with its own sandbox, may fail.

### What it can't promise

- Only what `strace` records is seen.
- Changes to the fake home are read from the home itself after the run, however the files were named. A change that is undone before the run ends is seen only if the trace shows it, and a change to a folder's permissions is not reported.
- A secret moved or linked to another name through a symlink or a `/proc` path, and then read there, is not reported.
- There may be ways around the trace that nobody has found yet. A clean result is not proof that a package is safe.

The prefetch refuses git dependencies (`--allow-git=none`, so npm 11.10 or later is required), runs inside bubblewrap (network on, only the run's workspace, npm cache and Node install visible), ignores the project's `.npmrc` (private registries do not work), and refuses a symlinked lockfile, `package.json` or `--subdir`. `file:` dependencies outside the project do not install. A lockfile can still name any URL, which the prefetch will request.

`--jobs` runs tests in parallel. It saved time (81 s to 28 s for 5 runs of express at 5 jobs, on a 12-CPU machine with 3 GB for WSL) but made every run of a time-sensitive suite (sinon) fail, so the default is 1.

The lower-level commands:

```
behaviordiff run --project DIR [--subdir D] --out DIR [--tool-root DIR] [--npm-cache DIR] [--timeout 5m] [--keep-work] [-- test command]
behaviordiff facts RUN_DIR
behaviordiff noise RUN_DIR...                      first run against each other run
behaviordiff delta -old D1,D2,... -new D1,D2,...   the flag rule, JSON
```

`--tool-root` uses another Node instead: a directory with `node_modules/.bin/{node,npm}`, mounted read-only. Run directories keep `trace.txt`, `stdout.txt`, `stderr.txt` and `meta.json`; the project copy and fake homes are deleted unless `--keep-work` is given.

`scripts/prepare-bump.sh` and `scripts/run-bump.sh` were used for the spike to build old and new trees from a git commit; see `docs/demo-script.md` for a worked run on the fixtures.

Requirements: Linux (or WSL2), Go 1.22, `bwrap` 0.8 or later, `strace`, git for `--base-ref`, Node and npm 11.10 or later. Check with `gofmt -l .`, `go vet ./...`, `go test ./...`.

## GitHub Action

```yaml
on:
  pull_request:
    paths: [package-lock.json, npm-shrinkwrap.json]
permissions:
  contents: read
  pull-requests: write
jobs:
  behaviordiff:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: whatDeepak/behaviordiff@main
```

It reads the old lockfile and `package.json` from the base commit, runs the pull request's scripts and tests against both sets of dependencies, writes the report to the job summary and one pull request comment, and fails the job when behavior was added or the result is inconclusive. One case only warns by default: the result is inconclusive solely because the tests opened none of the new or changed packages, which is common for development-only updates. So a change the tests never load does not block the pull request. Set `fail-on-not-exercised: "true"` to block it. Neither setting checks each package: if even one changed package is reached, the others are only listed in the report. Changed packages are also loaded (`load: "false"` turns that off), and `strict: "true"` is `--strict`. Dependencies' install scripts such as `postinstall` run in the sandbox before the tests, traced and offline, so a script that needs a download fails and makes the result inconclusive; `install-scripts: "false"` (`--no-install-scripts`) leaves them out. The run waits for processes a script leaves behind. What scripts did is compared separately from what the tests did and marked `(install script)` in the report; running a script does not count as opening the package. A script that finds the fake `.npmrc` through `npm_config_userconfig` is not seen. A script that changes `package.json` or `.npmrc` makes the result inconclusive; other files it rewrites, such as test files, are not checked. Inputs: `project`, `subdir`, `test-command`, `runs`, `jobs`, `comment`, `fail-on-findings` and others in `action.yml`. `.github/workflows/demo.yml` runs it on a fixture.

- Projects with an `npm-shrinkwrap.json` are refused.
- Use `pull_request`, never `pull_request_target`. Pull requests from forks get a read-only token, so only the job summary has the report.
- A pull request can edit the workflow that runs on it, so this informs a reviewer; it is not a gate a hostile author cannot change.
- On GitHub-hosted Ubuntu 24.04 the action adds an AppArmor profile that lets `/usr/bin/bwrap` create user namespaces. On a self-hosted runner it changes no system settings and stops with an error if they are restricted.
- While this repository is private, other repositories can use the action only if its Actions access setting allows it.

## The spike result

Thresholds were frozen before measuring (`docs/measurements.md`). Normalizer v0 missed one; one allowed iteration (v1) and one re-run followed.

| Criterion | Threshold | v0 | v1 |
| --- | --- | --- | --- |
| Noise (clean same-lockfile pairs) | at least 19 of 20 | 20 of 20 | 20 of 20 |
| Detection (injected behaviors, 5 fixtures) | at least 4 of 5 | 5 of 5 | 5 of 5 |
| False flags (20 real Dependabot-style bumps) | at most 2 of 20 | 3 of 20 | 0 of 20 |
| Coverage (projects whose tests run offline) | at least 50% | 7 of 7 | 7 of 7 |

The 20 bumps come from 7 open-source projects (sinon, fast-json-stringify, express, morgan, mime-types, cookie, content-type). The five fixtures inject: an exec at require time, a network connect to `*.invalid` and `203.0.113.7`, a read of `~/.aws/credentials`, a write to an autostart file, and an exec hidden inside a function.

## What this does not show

- **"Loaded" is much less than "tested".** Loading runs what a package does when imported and what its commands do with `--help`. A function nothing calls is not seen, and a clean result can rest on loading alone; the report says when it does.
- **A package can tell it is being loaded** and stay quiet, and it can print test counts of its own to make failing tests look the same on both sides. Use `--strict` or `--no-load` where that matters.
- **The v1 rules were fitted to the three v0 false flags** (an esbuild `--service=<version>` argument and vitest's `--conditions` order). 0 of 20 is therefore not a blind result.
- **7 of 20 bumps are not scored:** sinon's tests fail intermittently under tracing (13 of 50 runs on one pass, 21 of 50 on the re-run, always the same 2000 ms test), one fast-json-stringify bump had one flaky run, and one cannot run offline because a test step downloads `typescript`. The false-flag figure covers 13 conclusive bumps.
- **Stripping versions from exec arguments hides a package swapped for another version of the same executable.** No fixture tests that.
- **Detection is not blind.** The fixtures are mine, and two normalization rules were shaped by reading their traces. The conditional fixture has no negative control, and a trigger the tests never reach is invisible by construction.
- **"Opened" is not "executed".** A type checker or linter that only reads a changed package counts it as covered. A native binary or script run only through `node_modules/.bin` is not counted, so it can be reported as not opened although it ran; the Action only warns then. A change that only removes packages is reported as clean.
- **Blind spots by design:** writes under `/work`, `/tmp`, `/dev`, `/proc`, `/sys` and `~/.npm` are ignored; plain file reads are not traced (opens are); a truncated trace is detected only through the test exit code and timeout; npm 12 was never used for runs (npm 11 only).
- **12 of the 20 benign bumps use lockfiles generated by npm** (`--package-lock-only --ignore-scripts --before=<commit date>`) because those projects commit none. They test resolver output, not lockfiles the projects ship.
- **Small and local:** 20 bumps, 7 projects, 5 fixtures, one machine, one kernel.
- A package that behaves differently only when it detects a sandbox, or only on a date, a hostname or an environment this setup does not provide, is not caught. This is a behavior diff of what the tests exercise, not a malware detector.

## Safety rules the spike follows

Real packages are installed only through this tool, inside bubblewrap with a fake HOME. Prefetch runs with scripts off. Fixtures use only `*.invalid` hosts and `203.0.113.0/24`. Canary credentials are generated strings. Nothing was pushed or published.

## Related tools (checked 2026-12-22, from public pages only)

- **Limier** (room215/limier, Go): runs a small separate *fixture app* that depends on the package under review, with eBPF telemetry (Linux, `bpftrace`), and renders a verdict on PRs. By its own guide it does not run your project's test suite under your old and new lockfile. Young and moving fast (3 stars, 43 commits on its front page). Recheck before any public comparison.
- **shadow-upgrade** (npm, listed by OX Security, v0.5.0 on 2026-11-29, about 303 downloads): preloads a hook during `npm test` that wraps tracked packages and logs calls at the JavaScript level. No sandbox or syscall tracing is described.
- Others (kojuto, ossf/package-analysis, SafeDep, Socket, StepSecurity, bumpdiff, lockvet): see `docs/decisions.md`. Not re-read today.

The honest difference is the combination: your own tests, your own lockfiles, an offline sandbox, syscall facts and a subtraction rule. Whether that is worth building is the open question this spike does not answer.

## Layout

`cmd/behaviordiff` CLI · `internal/sandbox` bwrap and canary home · `internal/runner` one traced run · `internal/facts` parser, normalizer, extractor, flag rule · `internal/check` runs both lockfiles and writes the report · `fixtures/` injected-behavior fixtures (`build.sh` regenerates them) · `benign/` the 20 bumps · `scripts/` · `docs/` decisions, measurements, progress.
