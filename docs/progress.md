# Progress

## Day 0 (2026-12-21)

- Environment checked: bwrap, strace, strace-in-bwrap, network isolation all work. Go 1.22.2 ok.
- Market check done. Stop rule looked borderline (Limier, shadow-upgrade); user asked to check Limier first. Limier follow-up read: not tripped (see decisions.md).
- Node 24.24.0 installed from the npm registry (approved); npm 11.21.3 and 12.2.3 verified via npx.
- Go skeleton: `go.mod`, `cmd/behaviordiff` (`version` command) with tests, `.gitignore`.
- Correction: the Day 0 "gofmt clean" check was wrong (PowerShell expanded the command, so it printed nothing). The two Go files lacked a trailing newline; fixed on Day 1.

## Day 1 (2026-12-21)

- Pass/fail table written and committed (`efd95cf`) before any trace exists. Frozen.
- 5 malicious fixtures built by `fixtures/build.sh` (v1 and v2 tarballs, old/new host projects with lockfiles, `expected.json`). Nothing executed; no fixture code runs outside the sandbox.
- The 8 first-approved repos gave at most 11 bot npm bumps. User approved 5 more repos (sinon, fast-json-stringify, express, mime-db, morgan), the `test-node` command for sinon, and generated lockfiles with `--before`. All recorded in decisions.md.
- 20 benign bumps selected from 7 projects by a written rule, before any trace: `benign/bumps.json`, table in docs/measurements.md. Each entry was checked against the cloned git history.
- Tests: `fixtures/fixtures_test.go` (layout, v1 inert, only `*.invalid` / `203.0.113.0/24`, no credential-looking strings) and `benign/benign_test.go` (20 unique bumps, 5 to 10 projects). `gofmt`, `go vet`, `go test` pass.
- Not checked yet: that any sample project runs offline, that `bwrap --unshare-net` leaves loopback usable, and that generated lockfiles resolve. Day 2 and 3 cover these.
## Day 2 (2026-12-21)

- Runner built: `internal/sandbox` (bwrap args, canary HOME), `internal/runner` (copy, prefetch with scripts off, strace + bwrap run, `meta.json`), and `behaviordiff run --project --subdir --out --tool-root`.
- Check met: one traced run per fixture completed (5 new-lockfile runs + 1 old baseline, all exit 0, 250 to 263 KB traces, 1.3 to 1.8 s each). Output is under `runs/` (gitignored).
- Tests: unit tests for the sandbox mount allow-list, env ordering, canary generation and file copy; gated integration test `BDIFF_TOOL_ROOT=$HOME/.local/bdiff-node go test ./internal/runner` runs real traced runs of fx-exec old and new (passes, 3.3 s). `gofmt`, `go vet`, `go test` pass.
- Findings that shape Day 3 (details in decisions.md): loopback is up in the sandbox; DNS names are in wire format inside sendto/sendmmsg; failed non-loopback connects are recorded.
- Not done: any npm 12 run (only npm 11 so far), real sample projects (only fixtures were run), TCP-listener tests.

## Day 3 (2026-12-21)

- Normalizer v0 (`internal/facts`): strace parser that joins unfinished/resumed calls, 6 fact types, DNS wire-format decoding, path/port/temp rules. Rules and examples in decisions.md. `behaviordiff facts` and `behaviordiff noise` commands.
- Prepared 5 benign projects (old side of b01, b06, b11, b14, b15) with `scripts/prepare-bump.sh`; 4 needed generated lockfiles (`--before`), sinon used its own.
- Check met: noise measurement recorded. **20/20 pairs clean** (threshold >= 19). All 5 projects ran their tests offline in the sandbox. Details and caveats in measurements.md.
- Caveats worth reading: sinon failed 2 of 5 runs (a 2000 ms mocha timeout, likely strace overhead); one extra rule (setup phase) was added after hand-checking the fact list, and the pairs were recomputed on the same traces with the same result; rules 6 and 8 were shaped by the fixture traces.
- Answered a Day 2 open question: tests that start loopback servers (express, morgan) run fine in the sandbox.
- Not done: npm 12 runs; the other two projects (cookie, content-type); paired old/new runs (Day 4).

## Day 4 (2026-12-21)

- `behaviordiff delta` (flag rule, inconclusive on failing or timed-out runs) with unit tests.
- Prepared the new side of b01, b06, b11, b14, b15 (4 generated lockfiles, one registry call each) and ran 5 sandboxed traced runs each (25 runs, all exit 0).
- Check met: every delta classified. There were none: 0 added, 0 removed, 0 unstable on all five. Hand check confirmed the new versions were installed and, for four of five bumps, that the tests loaded the bumped package. b01 (js-yaml) is never loaded by the tests, and is inconclusive because of the old-side sinon flake. 0 false flags of 5.
- Honest limit: this day could only show false flags. No bump here added behavior, so it says nothing about detection (Day 5).
- Still open: truncated-trace detection; npm 12; cookie and content-type.

## Day 5 (2026-12-21)

- Ran the 5 malicious fixtures through the pipeline: 5 old + 5 new traced sandbox runs each (50 runs, all exit 0), then the flag rule. Code unchanged from Day 4 (`b45a193`).
- Check met: detections recorded. **5/5 fixtures surface exactly the injected facts** (threshold >= 4/5). No extras, no misses, no inconclusive.
- Caveat in measurements.md: not a blind test, because two normalizer rules were shaped by reading these fixtures' traces.
- Not done: a negative control (host tests that never call the conditional function), npm 12, truncated-trace detection.

## Day 6 and Day 7 (2026-12-22)

- Day 6: ran the 15 remaining benign bumps (150 runs, scoring rules committed first in `d6b3b40`, no code change during the run). All 20 scored; table in measurements.md. 3 flagged (b05, b16, b17), 7 inconclusive, 1 not runnable offline (b10).
- Hand-checked every flag: all three are the same helper process with a version string or flag order that changed with the bump (esbuild `--service=<version>`, vitest `--conditions` order). None is new behavior.
- Day 7: scored against the frozen thresholds. Noise 20/20 pass, detection 5/5 pass, coverage 7/7 projects pass, false flags 3/20 (limit 2) not met. In the 3 to 5 band: one normalizer iteration is allowed, then one table re-run. Decision written in decisions.md. No README or demo (spike not passed).
- Waiting on the user: whether to spend the iteration.

## Day 7 continued: iteration and re-run (2026-12-22)

- Normalizer v1 (`2495b69`): semver strings in exec argv become `<ver>`, repeated `--conditions` flags are sorted. Tests added.
- Disk was filling; moved the disk image to another drive (nothing lost). The runner now deletes `ws/`, `home/`, `prefetch-home/` after a run (`8c77411`, `--keep-work` keeps them).
- Re-run, all fresh (250 runs): noise 20/20, detection 5/5, false flags 0/20, coverage 7/7 projects. All four thresholds met; none changed.
- Caveats are in measurements.md and decisions.md. Open: README and demo (only after the user agrees), Limier recheck (network read, ask first), the 45 GB of old `ws/` and `home/` copies under `~/bdiff-runs` (not deleted).

## Day 7 finished: README and demo script (2026-12-22)

- Rechecked Limier (guide page read) and shadow-upgrade (search excerpts only); stop rule still not tripped. Recorded in decisions.md.
- Wrote README.md (status, what it does, spike result v0 vs v1, a long "what this does not show") and docs/demo-script.md (90 seconds, fixtures only). Nothing pushed or published.

## `behaviordiff check` (2026-12-23)

- New `internal/check` and `check` command; runner gained a file overlay.
- Acceptance: the 5 fixtures exit 1 with exactly the injected facts; the same lockfile twice exits 0; fx-connect with `--jobs 3` gives the same facts; morgan b14 exits 0. `gofmt`, `go vet`, `go test ./...` pass.
- Untested: `npm-shrinkwrap.json` projects end to end, Ctrl-C during a run, npm 12.

## Two bugs fixed before the preview (2026-12-25)

- `check` keeps the head `package.json` as written and swaps only the dependency fields.
- DNS: domains with changing names are reported; no byte in a name hides a lookup; domains are listed first in the report.
- Each fix had a failing test first; `gofmt`, `go vet`, `go test ./...`, both fixture sets and b17 run.

## Answer more often (2026-12-25)

- Changed packages are loaded in the sandbox and compared separately; tests that fail the same way
  before and after are compared with a warning. `--no-load` and `--strict` turn these off.
- A review found seven ways this could give a clean result it should not; six have failing tests and
  fixes. The seventh, a package that detects the loader, is documented as a limit.
- Two more reviews found the loader could run a different file from the one users get; Node now
  resolves it. Seven loader gaps fixed in all, each with a failing test first.
- Measured on the final code: 6 of 8 trial projects conclusive (from 2), 4 of them on loading alone.
  20 updates: 0 flagged, 5 inconclusive. Attack fixtures unchanged at 5 of 10. Flaky tests move these
  counts from run to run.

## v0.1.0 preview prepared (2026-12-25)

- `--help` and `--version`, Apache-2.0 license, release build and workflow, `install.sh` (tested against
  a local build, including a tampered download), README rewritten around a demo and measured results.
- Not yet run: the release workflow (first runs on the tag), `install.sh` against a real release, the
  README's commands after the repository is public.

## v0.1.0 release notes (2026-12-25)

- `docs/releases/v0.1.0.md` holds status and results; the release workflow publishes it as the release text.
- Next: v0.2, the Docker test.

## Project .npmrc could give a false clean result (2026-12-26)

- Found while testing the Docker image, then by review; each setting had a failing test first.
- Every run now removes the project's `.npmrc` from its copy. `gofmt`, `go vet`, `go test ./...` pass.
- Affects v0.1.0; needs a patch release.

## Docker image (2026-12-26)

- `Dockerfile`, a test script and a workflow; README "Run it with Docker". Not published.
- Works on Docker Desktop for Windows. Failed on Linux Docker (GitHub's Ubuntu runner), so it is
  documented for Windows only; the workflow only builds it.

## v0.1.1 prepared (2026-12-26)

- Release notes and README pins. Fixtures re-run on the release build; the trial projects and the
  20 updates were not.

## v0.2.0 prepared (2026-12-26)

- The release workflow also pushes the Docker image to ghcr.io; not yet run.
- The Action was tried from a second repository at v0.1.1: a harmless update passed, the planted one
  failed with a comment.

## v0.3.0: npm workspaces (2026-12-26)

- `check` works at a workspace root: members read from the base, their installed packages not copied.
- Fixture `fx-workspace`. Results in `docs/releases/v0.3.0.md`.
- Real repositories: 0 of 3 answered at first, 2 of 3 after changing test commands; socket.io has a git dependency.

## v0.4 step 1: pnpm spike (2026-12-26)

- pnpm 10, 11 and 12 look supportable if behaviordiff edits the copy's settings and refuses non-registry dependencies itself (not built). `docs/spikes/pnpm.md`.
- No product code changed. Real public projects not tried.

## v0.4 PR 1: a pnpm project runs sandboxed (2026-12-26)

- `behaviordiff run` installs a `pnpm-lock.yaml` project with pnpm 10.34+ or 12.31+. `check` not yet.
- pnpm 10 does not use the script wrapper for dependencies' scripts: a failing one fails the rebuild, and later scripts may not run.
- New dependency `go.yaml.in/yaml/v3`.
- Planted-settings tests pass on 10.34.10 and 12.31.0.

## v0.4 PR 2: `check` compares two pnpm lockfiles (2026-12-27)

- `check` picks pnpm or npm by lockfile name, including workspaces and `--base-ref`.
- Fixtures as pnpm projects: 6/6 flagged on 10.34.10 and 12.31.0. Attack fixtures: 5/10, the same five as npm.
- Harmless updates converted to pnpm: 15 of 20 (`pnpm import` fails on b06-b10). Nothing added on any run.
  With `shamefullyHoist`, 5 answer and 10 are inconclusive on 10; 6 and 9 on 12. npm on the same 15: 10 and 5.
- Some failures come from the conversion: b19 and b20 run `prettier` over the pnpm files.
- Not repeated on the final code: the attack fixtures and the harmless updates. The changed-package
  lists were recomputed from the kept lockfiles: only b15 differs (12 to 14, both real moves).
- Limits: the base's patch files are not restored; a failed script that depends on `.bin` names stays inconclusive.

## v0.4: three real pnpm projects (2026-12-28)

- nanoid, defu and ni, one dependency update each. All three were flagged at first: pnpm's folder names made unchanged commands look new (see decisions). Fixed.
- After the fix: nanoid and defu add nothing. ni adds three real behaviors (vitest 4 to 5) and is inconclusive: its tests fail on old and new.
- The last tightening of the pattern was rerun on nanoid and defu, not ni.

## v0.4 PR 3: Action, doctor and docs (2026-12-28)

- The Action picks the package manager from the lockfile and installs pnpm into its tool root. The plan
  said "pnpm must already be on the runner": that pnpm sits in the home folder, under `node_modules`,
  which the sandbox cannot see and the action's scripts ignore.
- `doctor` reports pnpm. README, roadmap and `docs/releases/v0.4.0.md`. Not tagged; README pins stay at v0.3.0.

## v0.4.0 prepared (2026-12-28)

- README pins and release notes. Not tagged.
- Docker test on the built image (Docker Desktop 27.4.0): 6 of 6 npm fixtures flagged, the same lockfile
  adds nothing.

## Claude Code project setup (2026-12-28)

- `.claude/` hooks and checks, a PR template and `dependabot.yml`, from the North Star template.
- The repo sits in WSL and Claude Code runs on Windows. There the template's Stop hook skipped silently
  (git refused the path), so `.claude/hooks/wsl.mjs` runs both hooks inside the distro.
- The Stop hook runs gofmt, vet and `go test ./...` without the sandboxed tests; run those by hand.

## Action allows node's and pnpm's install scripts (2026-12-28)

- npm 12 skips install scripts that `allowScripts` does not cover (npm 11 runs them and warns). Tried with
  npm 12.2.3: `node` was missing and `pnpm` 12.31.0 failed with "exec format error", as its placeholder has no
  shebang. pnpm 10 has no install script. `setup.sh` now allows `node` and `pnpm` in the tool root's
  `package.json`, by name. The new test passes with npm 11.21.3 and 12.2.3.

## v0.4.1 prepared (2026-12-28)

- README pins and release notes, for the Action's install-script fix. Not tagged.
- PR 37's demo run used the fixed Action on a GitHub runner with npm 11.19.1. No runner with npm 12 was tried.

## Release titles (2026-12-28)

- The releases had no title, so GitHub showed the merge commit's message. All six are now named by
  their tag, and the release workflow sets `--title`. The workflow change is untried until the next tag.
- v0.4.1: before tagging, the Docker test passed on the image built from `38aa5f5` (6 of 6 fixtures
  flagged, the same lockfile adds nothing, the project `.npmrc` case passes).

## v0.5 step 0: new blind samples and frozen marks (2026-12-28)

- `fixtures/blind2/` (10 samples by a separate agent), both safety tests cover it, `scripts/measure.sh`.
- Marks and the v0.4.1 baseline in `measurements.md`. No detector code changed.

## v0.5: new files under /tmp are reported (2026-12-28)

- Writes under `/tmp` are facts with their names kept. npm's compile cache is off in the sandbox, and the loader's own link and `load.mjs` are left out.
- Saved traces of the 20 harmless updates, replayed: no added fact. Those traces predate the compile cache setting, so their noise with it on was not measured.
- Not measured: detection on the blind samples.

## v0.5: delayed code runs during loading (2026-12-28)

- `load.js` shortens `setTimeout` while loading and waits 250 ms before a loading process ends.
- A new test (unref'd timers through `require`, a named import of `node:timers` and a command; a 60 s timer) failed before and passes after.
- Not measured: the effect on the harmless updates (added facts, run-to-run noise, load time) and on the blind samples.

## v0.5: each load is repeated in another time zone and language (2026-12-28)

- `load.js` loads everything twice, the second time as a Moscow, Russian-language machine.
- A new test (gated code through `require`, `import` and a command) failed before and passes after, so the zone and locale take effect in the sandbox.
- Not measured: the effect on the harmless updates (added facts, noise, load time) and on the blind samples.

## v0.5.0 release notes (2026-12-29)

- PRs 40 to 43 merged. On the merged tree `gofmt -l .` printed nothing, `go vet ./...` and `go test ./...` passed with the npm and pnpm tool roots.
- Release notes, README version pins and measured table. Not done yet: the Docker test on an image built from this code, the tag, and an install test of the published files.


## Stopping early when an update is clean (2026-12-29)

- A check stops after 2 runs per side when nothing was added and nothing was wrong; `--all-runs` (the action's `all-runs`) does them all. The report says when it stopped.
- New tests in `internal/check` failed before and pass after. One in `internal/facts` guards the rule the stop rests on, and passed from the start.
- Marks written first, all met: the same samples flagged as v0.5.0, unchanged lockfiles stop at 2. Replaying the 20 updates: same added behaviors, 11 stop, b08, b09 and b14 turn from inconclusive to clean.
- Four updates timed live: 2.5 times faster. Misses and limits are in `measurements.md`.
- `gofmt -l .`, `go vet ./...` and `go test ./...` passed, with `BDIFF_TOOL_ROOT` and `BDIFF_PNPM_ROOTS` set.
- Not done: the time over all 20, the action's `all-runs` input in a real workflow, a release.

## v0.6.0 release notes (2026-12-29)

- Notes in `releases/v0.6.0.md`, README pins and measured table, roadmap. No code change.
- Not done: the tag, and the install and Docker tests of the published release.

## The released v0.6.0 Action and `go install` (2026-12-29)

In the private test repository, on GitHub-hosted `ubuntu-24.04`, with the Action at `v0.6.0` and its planted fixtures:

| Case | Result |
| --- | --- |
| Clean npm update (`ms`) | passed, stopped after 2 of 5 runs |
| Planted `fx-exec` update, npm | job failed (exit 1), comment names `process_exec id` |
| Planted `fx-connect` update, `pnpm-version: "10"` | job failed (exit 1), comment names the host and address |
| npm 12.2.3 on the runner before the Action, clean and planted | passed and failed as above; the check itself uses the npm 11 the Action installs |
| `all-runs: "true"`, clean update | passed after 5 runs per side |

`go install .../cmd/behaviordiff@v0.6.0` in WSL built a binary that reports `v0.6.0` and flagged `fx-exec`.

- New test: the Action's `all-runs` input reaches `check` as `--all-runs`. It failed with that line of `run.sh` removed.
- A real update on a real project: `koajs/koa`'s Dependabot bump of `koa-compose` 4.1.0 to 4.3.1, in a private copy, with the README's workflow pasted unchanged. Passed: nothing added, stopped after 2 of 5 runs, job 293 s. No setting was needed.
- Bug: the report listed 26 old-only and 26 new-only processes that differ only in a temporary folder name under the project (`/work/coverage/bench-test-XXXXXX`). Only names under `/tmp` are normalized (`internal/facts/normalize.go`), so these fill the report, and a new process given such a path could never be flagged. Not fixed.
- Seen once: GitHub registered no workflow in the brand-new copy until the pull request was closed and reopened.

## Temporary folder names under the project (2026-12-30)

- Fixed the noise from the `koa` trial: in command arguments, the random end of a folder the trace shows being made with mode 0700 under the project reads `<tmp>`. Rule and limits in `decisions.md`.
- Tests failed before and pass after. A review found a crash on a folder name that is not UTF-8, nested folders not hidden and matching that was too loose; all three fixed, each with a test.
- `koa` update again: no "only in some runs" lines, where the released v0.6.0 had 52. Attack samples flagged as before: 9 of 10 old, 7 of 10 blind.
- `gofmt -l .`, `go vet ./...` and `go test ./...` passed with `BDIFF_TOOL_ROOT` and `BDIFF_PNPM_ROOTS` set; after one last small edit to the matching loop, only `vet` and the `facts` and `check` tests (without the sandbox) were run again.
- Not done: a release. A change to the normalizer needs a minor version.

## v0.7.0 release notes (2026-12-30)

- Notes in `releases/v0.7.0.md`, README pins and measured table, roadmap. No code change.
- The attack-sample rows now read v0.7.0; the harmless-update and injected-behavior rows were not measured again and keep v0.6.0.
- `gofmt -l .`, `go vet ./...` and `go test ./...` passed, with `BDIFF_TOOL_ROOT` and `BDIFF_PNPM_ROOTS` set.
- Not done: the tag, and the install script, Docker image and `go install` tests of the published release.

## The published v0.7.0 files (2026-12-30)

After the tag, the release run succeeded. Each published way of running it was tried on one machine
(WSL2, Docker Desktop 27.4.0), with the repository's inert fixtures:

- `install.sh` from the tag, into a temporary folder, and `go install ...@v0.7.0`: both report `v0.7.0`,
  flag the `fx-exec` update (exit 1) and pass the unchanged lockfile after 2 runs (exit 0). Run with
  `--tool-root`, because the system npm there is 9.2.0, which `doctor` rejects.
- The image `ghcr.io/whatdeepak/behaviordiff:v0.7.0` with the tag's `seccomp.json`: the README command,
  run from PowerShell, flags `fx-exec`. The checks of `scripts/docker-test.sh`, split over three
  containers with no network, all gave the expected exit codes.
- `docker-test.sh` was not run before tagging, as `release.yml` asks; this was after.
- Not tried: a pnpm project, the Action at `v0.7.0`, and the folder name fix itself on the published files.

## Second set of updates (2026-12-31)

- 8 new projects cloned with the maintainer's OK; 20 updates and their marks committed before any run.
- v0.7.0: 4 with no answer (mark 3, missed), 1 flagged (mark 2, met). Causes in `measurements.md`.
- Next: the maintainer picks what to fix.

## Retrying failed test runs (2026-12-31)

- A few failed test runs are now replaced (rule in `decisions.md`). The maintainer chose this.
- New tests failed to compile before and pass after. One old case, a single failing run, is now forgiven, so it uses three.
- Review found three problems (a timed-out run counted as passing, leftover extra runs could turn a flag into no
  answer, one report line overstated the check); all fixed, with tests for the first two.
- Replay: the three saved failed `async` runs did nothing that no passing run did. Rerun with the change (before
  the review fixes): c06 had 1 failed run, replaced, clean; c04 had no failure and stopped after 2 runs, so it
  says nothing about retries. This is the set the rule was chosen on, not proof.

## Project folder in the sandbox (2026-12-31)

- Cause of the `shelljs` failures confirmed: in a throwaway build one folder deeper, all 620 tests passed on both
  sides of c17 (1 run each). Moved to `/project/work`; a new test failed before and passes after.
- With the final code c17 and c18 both report no added behavior (5 runs per side; `sleep`'s install script fails on
  both sides). Attack samples flagged as before: 9 of 10 old, 7 of 10 blind. `gofmt`, `go vet` and the full tests
  passed. This is the set the cause was found on, so it is not proof for others.

## v0.8.0 prepared (2026-12-31)

- Release notes and version pins, stacked on the two changes. Docs only.
- Not tagged or published. To check after the tag: the published install script, Docker image, `go install`, and
  the Action.
- Review found README lines that did not mention retries and two statements that said too much; fixed.
- c04 and c06 rerun on the released code: both no added behavior after 2 runs per side, no failing test, so no
  retry was exercised. c17 and c18 exit 0 with the `sleep` install warning.

## v0.8.0 published (2026-12-31)

Tag on the merge of the release notes; the release workflow passed.

- Install script into a new folder: v0.8.0; every attack fixture flagged with npm, pnpm 10 and pnpm 12.
- `go install ...@v0.8.0`: v0.8.0, flags `fx-exec`.
- Docker image from ghcr: `scripts/docker-test.sh` passed. It also passed on a local build before the tag.
- Action at v0.8.0, private test repository: the clean update passed (default, npm 12.2.3 on the runner, and
  `all-runs`; the number of runs of the `all-runs` job was not checked). The planted npm change failed all three
  jobs and the pnpm 10 one failed its job, each naming what was planted.
- Not tried: a real project outside the fixtures and these test pull requests.

## Third set of updates on v0.8.0 (2026-12-31)

- 20 updates from 8 new projects, marks committed before the runs. No answer 6 of 20 (mark 3, missed),
  flagged 2 of 20 (mark 2, met), one of them false. Causes are in `measurements.md`. No tool code changed.

## Runs with more failures left out, UUIDs normalized (2027-01-01)

- For the 3 `juice` updates with no answer in the third set. The maintainer chose both rules (`decisions.md`).
- New tests failed before and passed after. Review found that a test file that did not load would count as more
  failures; fixed by also requiring the same total count. That then showed that vitest's per-file lines inflate the
  counts, which the first tests did not print.
- The retry rule alone left all 3 inconclusive: vitest's token file has a random UUID name in every run.
- Replay of the 20 saved updates of the third set: `d04` to `d06` go from exit 3 to 0 with 4 runs left out each, and
  the other 17 keep their exit code; the added behaviors are the same for all 20. This is the set the rules were
  chosen on, not proof.
- The second set was not replayed: its traces predate the move to `/project/work`.
- Not run: any new update, and no package code with these rules.

## Fourth set of updates on main (2027-01-02)

- 20 updates from 8 new projects on `main` at `49b81f8`, marks committed before the runs (`benign/set4.json`).
- No answer 4 of 20 (mark 3, missed), flagged 1 of 20 (mark 2, met), and that flag is false. Causes are in
  `measurements.md`. No tool code changed. No run was retried or left out.
- The run was cut off twice (app quit, WSL out of memory); swap was raised from 1 GB to 4 GB partway.

## Folder of jest's transform cache normalized (2027-01-02)

- For the one false flag of the fourth set (`e03`). New test failed before and passed after.
- Replay of the saved `e03` runs: 44 added and 44 removed become 0 and 0. This is the run the rule was made for.
- Not run: any new update, and no package code with this rule.
