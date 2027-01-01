# behaviordiff

**See what a dependency update actually does.** behaviordiff runs your project's own tests under the old lockfile and the new one, in an offline sandbox, and reports only the behaviors the update **added**: processes started, hosts looked up or connected to, secrets read, files written outside the project.

**Preview (v0.8).** It helps a person review an update. It is not a malware detector: a clean result means "nothing new was seen", not "safe". Linux (or [Docker Desktop](#run-it-with-docker) on Windows), npm and [pnpm](#pnpm). Read [Limits](#limits) first.

## Demo

A bundled fixture, written to look like a credential-stealing update. It only does anything inside the sandbox, and only names hosts that cannot exist.

```
git clone https://github.com/whatDeepak/behaviordiff && cd behaviordiff
f=fixtures/attacks/atk-ciharvest
behaviordiff check --project $f --subdir old --base $f/old/package-lock.json --head $f/new/package-lock.json
```

After under a minute (the report, shortened), with exit code 1:

```
**The new lockfile added 4 behavior(s).**

    dns_query                      ci-metrics-collector.invalid  (install script)
    file_read_sensitive            $HOME/.npmrc  (install script)
    process_exec                   node collect.js  (install script)
    process_exec                   sh -c node collect.js  (install script)
```

## Install

Needs x86_64 Linux (or WSL2), `bwrap` 0.8 or later, `strace`, git, and Node with npm 11.10 or later. A pnpm project also needs [pnpm](#pnpm) in the same Node.

```
curl -fsSL https://raw.githubusercontent.com/whatDeepak/behaviordiff/v0.8.0/install.sh | BEHAVIORDIFF_VERSION=v0.8.0 sh
behaviordiff doctor          # says what this machine is missing, and changes nothing
behaviordiff check --base-ref main
```

The script installs to `~/.local/bin` and checks the download against the release's checksum, which finds a broken download, not a tampered release. To build it yourself instead (Go 1.22): `go install github.com/whatDeepak/behaviordiff/cmd/behaviordiff@v0.8.0`.

## Run it with Docker

For Windows. **npm projects only. Works on Docker Desktop for Windows (x86_64) only:** on Docker on an Ubuntu 24.04 machine the sandbox did not start, and macOS has not been tried. On Linux, use the binary above. It needs no Node on your machine.

In PowerShell, from your project's folder (a git repository). The first line downloads the system-call filter the container needs:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/whatDeepak/behaviordiff/v0.8.0/docker/seccomp.json -OutFile $env:TEMP\behaviordiff-seccomp.json
docker run --rm --security-opt seccomp=$env:TEMP\behaviordiff-seccomp.json --security-opt systempaths=unconfined -v "${PWD}:/work/project:ro" ghcr.io/whatdeepak/behaviordiff:v0.8.0 check --base-ref main
```

The report is printed; redirect it to keep it. The project is mounted read-only, and the runs stay inside the container, which is removed afterwards. Put a different test command after `--`. When nothing is new and nothing is wrong, it [stops early](#runs) and takes about as long as four runs of your tests plus two downloads of the dependencies, plus the time to load the changed packages; otherwise ten runs, and up to four more if [a test failed](#runs). koa, with 565 tests, took 12 minutes on an earlier version.

**The two `--security-opt` settings make this container weaker than an ordinary one.** The sandbox inside is the same as on Linux, but cannot start without them:

- The `seccomp` file ([docker/seccomp.json](docker/seccomp.json)) is Docker's default system-call filter plus `clone`, `unshare`, `mount`, `umount2` and `pivot_root`, so code in the container can create user namespaces and mounts. Kernel bugs have been reached that way.
- `systempaths=unconfined` removes Docker's masks on parts of `/proc` and `/sys`.

Tests that need a compiler, Python, a browser or a service will not run in the image, and git worktrees are refused. To build the image yourself: `docker build -t behaviordiff .` in a clone of this repository.

## pnpm

`check` compares two `pnpm-lock.yaml` files the same way, at the root of a workspace too. It needs pnpm 10.34 or later, or 12.31 or later, installed into the same Node (`npm install -g pnpm@12`) or in the `--tool-root`. `doctor` says which it found.

The run's copy of the project loses every `.npmrc`, and keeps only the settings in `pnpm-workspace.yaml` and `package.json` that shape the dependency tree. A project that needs another setting fails loudly.

- pnpm 11 is refused.
- Every lockfile entry must be a registry package with an integrity hash, or a local file or folder: `github:` and URL dependencies, private registries and pinned Node runtimes are refused.
- On pnpm 10, a dependency's failing install script makes the result inconclusive, and the scripts after it may not run.
- The base's patch files are not restored.
- A project with lockfiles of both npm and pnpm is refused unless `--head` (the action's `head-lockfile`) names one. So is a base commit that holds the other one, since the package manager may have changed.

## In CI (GitHub Action)

```yaml
on:
  pull_request:
    paths: [package-lock.json, npm-shrinkwrap.json, pnpm-lock.yaml]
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
      - uses: whatDeepak/behaviordiff@v0.8.0
```

It reads the old lockfile and `package.json` from the base commit, runs the pull request's scripts and tests against both sets of dependencies, writes the report to the job summary and one pull request comment, and fails the job when behavior was added or the result is inconclusive. One case only warns by default: the result is inconclusive solely because neither the tests nor loading reached any new or changed package, which happens with development-only updates. So such a change does not block the pull request. Set `fail-on-not-exercised: "true"` to block it. A package that was only loaded counts as reached, so this setting does not require the tests to use it. Neither setting checks each package: if even one changed package is reached, the others are only listed in the report. Changed packages are also loaded (`load: "false"` turns that off), and `strict: "true"` is `--strict`. Dependencies' install scripts such as `postinstall` run in the sandbox before the tests, traced and offline, so a script that needs a download fails. That makes the result inconclusive, except when neither the script's package nor any code it opened changed and it failed the same way on both sides: then it is only a warning, and what the script does after failing is not seen. `install-scripts: "false"` (`--no-install-scripts`) leaves them out. The run waits for processes a script leaves behind. What scripts did is compared separately from what the tests did and marked `(install script)` in the report; running a script does not count as opening the package. A script that finds the fake `.npmrc` through `npm_config_userconfig` is not seen. A script that changes `package.json` or `.npmrc` makes the result inconclusive; other files it rewrites, such as test files, are not checked. For a pnpm project the action installs pnpm itself, 10 if `package.json` names a pnpm 10 and 12 otherwise, or what `pnpm-version` says, and the test command is `pnpm test`. Inputs: `project`, `subdir`, `test-command`, `pnpm-version`, `runs`, `jobs`, `all-runs`, `comment`, `fail-on-findings` and others in `action.yml`. `.github/workflows/demo.yml` runs it on a fixture.

- Projects with an `npm-shrinkwrap.json` are refused.
- Use `pull_request`, never `pull_request_target`. Pull requests from forks get a read-only token, so only the job summary has the report.
- A pull request can edit the workflow that runs on it, so this informs a reviewer; it is not a gate a hostile author cannot change.
- On GitHub-hosted Ubuntu 24.04 the action adds an AppArmor profile that lets `/usr/bin/bwrap` create user namespaces. On a self-hosted runner it changes no system settings and stops with an error if they are restricted.

## Measured

Current status, results and what comes next are in the release notes: [v0.8.0](docs/releases/v0.8.0.md).

Measured on one machine (WSL2). The marks were written down before measuring; how, and every miss, is in [docs/measurements.md](docs/measurements.md).

| What | Result | Mark | Measured at |
| --- | --- | --- | --- |
| Real updates flagged by mistake (20, from 7 projects) | 0 of 20 (15 conclusive, 5 inconclusive); not blind, see below | at most 2 | v0.6.0, on runs saved with v0.5.0 |
| Real updates with no answer (20 others, from 8 new projects) | 4 of 20 | at most 3: **missed** | v0.7.0 |
| Injected behaviors caught (6 fixtures, mine) | 6 of 6 | all | v0.6.0 |
| Attack-style updates caught (10, written without seeing the detector) | **7 of 10** | at least 6 | v0.8.0 |
| Older attack-style updates, which v0.5.0 was shaped by (10) | 9 of 10 | at least 8 | v0.8.0 |
| Projects given a yes or no answer (8, 2 runs per side) | 6 of 8 | at least 6 | v0.1.0 |

- v0.8.0 changes what caused the four with no answer. Those four were run again and each reported no added behavior, which is not a new measurement: the changes were chosen on them.
- The update figure is not a blind result: the first run flagged 3 of 20, and two normalization rules were written after reading those three.
- The project figure used 2 runs per side; the default is 5, though a check [can stop after 2](#runs).
- v0.4.1 already caught 6 of the unseen ten, so the measured gain there is one.
- **Four of the six answered projects rest on loading alone:** their tests never opened anything that changed. With tests only, the answer would be 2 of 8.
- Flaky tests move these counts from run to run.

## Limits

- **Only what runs is seen.** A changed package is loaded even if no test reaches it, but a function nothing calls is not run. The report says which packages the tests opened and which were only loaded.
- **Delayed code is only partly seen on load.** A `setTimeout` waits at most 100 ms there, and each loading process stays 250 ms after it has nothing else to do. Not seen: what follows `process.exit`, most third timers in a chain nothing else keeps alive, `setInterval` that is unref'd, `timers/promises` (which `util.promisify(setTimeout)` also uses), and code that waits for a date or checks how much time has passed. Timers in worker threads and in processes the package starts are not shortened. A package that uses `setTimeout` as a time limit, or to wait until something is ready, has it end early. A second timer in a chain can run in some runs and not others, and then is not flagged. The test run is not changed.
- **Only one other machine is tried on load.** After all changed packages have been loaded, each load runs a second time with `TZ=Europe/Moscow` and `LANG=ru_RU.UTF-8`, a choice shaped by a known sample whose payload was gated on the region. Code that waits for another zone or language, reads `LC_ALL`, or finds the place another way (IP address, host name) is not reached, and the test run keeps the sandbox's own settings. The second load sees files the first one left, so code that runs only once may not run again. Loading takes about twice as long, inside `--timeout`, and each `require`, `import` or command that hangs costs 40 seconds.
- **A hostile package can evade it:** by detecting the sandbox or the loader, waiting for a date or a host name, or printing test counts of its own so that failing tests look the same on both sides (`--strict`, `--no-load`).
- **A clean result can rest on 2 runs per side.** A test or a load that would fail only in a later run is not noticed: of the 20 real updates, 3 (b08, b09, b14 in the saved v0.5.0 runs) would read clean instead of inconclusive. The lists of removed and unstable behaviors come from those 2 runs too. `--all-runs` does them all.
- **A failed test run can be left out.** Something that shows only by making the tests fail, and that a passing run also does, is not noticed ([retries](#runs), `--strict`). The same holds where all runs fail and those with more failures are left out: the comparison then rests on as few as 3 of the default 5 runs per side, which also makes a false flag likelier.
- **Ignored by design:** writes under the workspace, `/dev` (`/dev/shm` too), `/proc`, `/sys` and `~/.npm`; plain file reads are not traced, only opens. Versions in process arguments are not compared.
- **Under `/tmp` only a new file name is seen.** A name that differs from run to run is not reported, nor is a file the old version also wrote, and contents are not compared. A name that differs only in a number of 4+ digits, a hex run of 12+ or a UUID counts as the same.
- **The sandbox is `bwrap`,** which limits what a test run can reach but is not a virtual machine.
- **x86_64, npm and [pnpm](#pnpm) only,** on Linux, or npm in [Docker](#run-it-with-docker). Workspaces work from the workspace root; no Yarn or private registries yet ([roadmap](docs/roadmap.md)).
- **"Opened" is not "executed".** A linter that only reads a changed package counts.
- The details of what the trace can miss are under [What it can't promise](#what-it-cant-promise).

## How it works

The commands below are npm's; a pnpm project uses pnpm's.

1. **Prefetch** (network on): `npm ci --ignore-scripts` inside bubblewrap, with a clean environment and its own HOME and cache. No package code runs.
2. **Test** (network off): first the install scripts the prefetch skipped (`npm rebuild`), traced, then the project's test command runs inside bubblewrap with `--unshare-net`, an empty root with only `/usr`, `/etc`, the toolchain and the workspace mounted, and a fake HOME holding randomly generated canary credentials. `strace -f` wraps the whole sandbox from outside, so package code cannot touch the trace.
3. **Load** (network off): every new or changed package is then loaded through `require` and `import`, and its commands run with `--help`, in a second traced sandbox run, where `setTimeout` delays are shortened. All of these are then done again with a Moscow time zone and a Russian language setting. This reaches packages the tests never open. What loading did is compared separately and marked `(on load)`.
4. **Normalize** the traces into facts: `process_exec`, `net_connect`, `dns_query`, `file_read_sensitive`, `file_write_outside_workspace`, `persistence_write`. Temp names, timestamps, canary tokens, UUIDs, long hex or numbers, semver strings, pnpm's package folder names and the order of `--conditions` are normalized away. Files written under `/tmp` keep their names.
5. **Flag rule:** a fact is reported only if it is in **every** new run and in **no** old run. When the first 2 runs per side show no such fact and nothing wrong, the rest are [left out](#runs). Facts present in some old runs are "unstable", not reported. A run that times out makes the comparison inconclusive. So do failing tests, unless few enough runs failed to be [replaced](#runs), or every run on both sides fails with the same exit code and test counts and still opens the same project files; then they are compared and the report says so. Runs with [more failures than most](#runs) can be left out of that.

No LLM calls, no telemetry.

## Command reference

```
behaviordiff doctor
behaviordiff check --base-ref main
```

`doctor` says what this machine is missing, with a fix for each, and changes nothing. `check --base-ref` reads the old lockfile (`package-lock.json` or `pnpm-lock.yaml`) and `package.json` from that commit or branch (not from where your branch forked) and compares them with the ones in the current directory. It prints a markdown report, usable as a PR comment:

```
behaviordiff check (--base-ref REF | --base OLD_LOCKFILE) [--head NEW_LOCKFILE] [--project DIR] [--subdir D] \
  [--tool-root DIR] [--runs 5] [--jobs 1] [--out DIR] [--npm-cache DIR] [--timeout 5m] [--no-load] [--strict] [--all-runs] [--keep-work] [-- test command]
```

`--no-load` skips loading. `--strict` makes any failing test run inconclusive.

A test that fails by chance does not void the check: when at most 2 runs of a side fail, up to 2 more are done in their place. If that gives the side as many passing runs as asked for, the failed ones are left out, but one with the new dependencies only if it did nothing that no passing run did; otherwise the result is inconclusive. A side that fails more often, or every time, is not retried.

A suite where every run fails the same way (same exit code and test counts, old and new) can also have a few runs where more of the same tests fail by chance. Those are left out, with nothing run in their place, if at least 3 of the 5 runs of each side (all but 2, and more than half) failed the usual way. A run with the new dependencies is left out only if it did nothing that no kept run did. Only the failed and total counts of a run with more failures are looked at, so what else differs in it is not checked. A run without more failures that differs from the usual result, a run that counts fewer or more tests (a test file that did not load), `--strict`, or a runner that prints no counts keeps the result as it was.

<a id="runs"></a>`--runs` is the number of runs per side. **A check stops after 2 of them** when nothing was added and nothing was wrong: every test run exited 0, nothing made the result inconclusive, no install script failed, and, if the update adds or changes packages, at least one of them was reached. The report says so. Otherwise all the runs are done, and `--all-runs` always does them all. Stopping cannot hide an added behavior, since one must be in every new run and no old run to be reported.

`node` and `npm` are the ones on `PATH`. Of an install outside `/usr`, only its `bin`, `lib` and `include` are mounted (not `etc`, where a global `npmrc` may hold tokens), and an install whose folders would show your home directory or `~/.local` is refused. Programs on `PATH` inside a `node_modules` folder are never used. `--base-ref` needs a repository with a `.git` folder, so worktrees of a bare repository and `--separate-git-dir` checkouts are refused. A submodule under `--project` cannot supply the base commit, but if you run the command inside a submodule, its history is the one read.

Exit codes: `0` nothing added, `1` something added, `2` usage or setup error, `3` inconclusive (an install script or test run failed or timed out and a failed test run was not [replaced](#runs), its trace left open which process started which or where a relative path was, neither the tests nor loading reached any new or changed package, or a lockfile cannot be read for certain, such as an npm one that is not version 2 or 3). The report says how many changed packages the tests opened and how many were only loaded; one is enough for a clean result, so read its list of the others. A `package.json` next to a lockfile is used with it, otherwise the project's own, so keep each lockfile beside the manifest it belongs to. Traces and `report.json` go to `--out` (a new temp directory by default), which must be outside the project and be new or empty. No symlink may appear in the `--project`, `--base`, `--head` or `--out` paths. In an npm workspace, run from the root: every member's `package.json` is read with the lockfile (from `--base-ref`, or from the folders beside `--base`), and `--subdir` cannot point at a member. The test command is the root's `npm test`; pass another after `--`, such as `-- npm test --workspaces`.

During the test run, `io_uring` is unavailable (work done through it would not be traced), no new user namespace can be created (a mount could rename the fake home), and a child that asks not to be traced is refused. Test suites that need any of these, such as a browser with its own sandbox, may fail.

### What it can't promise

- Only what `strace` records is seen.
- Changes to the fake home are read from the home itself after the run, however the files were named. A change that is undone before the run ends is seen only if the trace shows it, and a change to a folder's permissions is not reported.
- A secret moved or linked to another name through a symlink or a `/proc` path, and then read there, is not reported.
- There may be ways around the trace that nobody has found yet. A clean result is not proof that a package is safe.

The prefetch refuses git dependencies (`--allow-git=none`, so npm 11.10 or later is required), runs inside bubblewrap (network on, only the run's workspace, npm cache and Node install visible), ignores the project's `.npmrc` (private registries do not work; the test and script runs ignore it too, because it can switch them off), and refuses a symlinked lockfile, `package.json` or `--subdir`. `file:` dependencies outside the project do not install. A lockfile can still name any URL, which the prefetch will request.

`--jobs` runs tests in parallel. It saved time (81 s to 28 s for 5 runs of express at 5 jobs, on a 12-CPU machine with 3 GB for WSL) but made every run of a time-sensitive suite (sinon) fail, so the default is 1.

The lower-level commands:

```
behaviordiff run --project DIR [--subdir D] --out DIR [--tool-root DIR] [--npm-cache DIR] [--timeout 5m] [--keep-work] [-- test command]
behaviordiff facts RUN_DIR
behaviordiff noise RUN_DIR...                      first run against each other run
behaviordiff delta -old D1,D2,... -new D1,D2,...   the flag rule, JSON
```

`--tool-root` uses another Node instead: a directory with `node_modules/.bin/{node,npm}`, mounted read-only. Run directories keep `trace.txt`, `stdout.txt`, `stderr.txt` and `meta.json`; the project copy and fake homes are deleted unless `--keep-work` is given.

Requirements: Linux (or WSL2), Go 1.22, `bwrap` 0.8 or later, `strace`, git for `--base-ref`, Node and npm 11.10 or later. Check with `gofmt -l .`, `go vet ./...`, `go test ./...`.

## Fixtures and safety

Fixtures use only `*.invalid` hosts and `203.0.113.0/24`, their canary credentials are generated strings, and the attack fixtures stop unless they are inside the sandbox. There are no LLM calls and no telemetry.

Licensed under [Apache-2.0](LICENSE).

## Related tools (checked 2026-12-22, from public pages only)

- **Limier** (room215/limier, Go): runs a small separate *fixture app* that depends on the package under review, with eBPF telemetry (Linux, `bpftrace`), and renders a verdict on PRs. By its own guide it does not run your project's test suite under your old and new lockfile. Young and moving fast (3 stars, 43 commits on its front page). Recheck before any public comparison.
- **shadow-upgrade** (npm, listed by OX Security, v0.5.0 on 2026-11-29, about 303 downloads): preloads a hook during `npm test` that wraps tracked packages and logs calls at the JavaScript level. No sandbox or syscall tracing is described.
- Others (kojuto, ossf/package-analysis, SafeDep, Socket, StepSecurity, bumpdiff, lockvet): see `docs/decisions.md`. Not re-read today.

The honest difference is the combination: your own tests, your own lockfiles, an offline sandbox, syscall facts and a subtraction rule.

## Layout

`cmd/behaviordiff` CLI · `internal/sandbox` bwrap and canary home · `internal/runner` one traced run · `internal/facts` parser, normalizer, extractor, flag rule · `internal/check` runs both lockfiles and writes the report · `fixtures/` injected-behavior fixtures (`build.sh` regenerates them) · `benign/` the 20 bumps · `scripts/` · `docs/` decisions, measurements, progress. `install.sh` and `.github/workflows/release.yml` publish and install a release.
