# Decisions

## 2026-12-21 Day 0: market check

Searches run 2026-12-21 (web search excerpts plus one page read). Anything not fully read is marked.

| Tool | What it does | Overlap with behaviordiff |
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


### Limier follow-up (2026-12-21, docs site + repo front page and tags read; limier-action and LICENSE URLs returned 404, so unverified)

- Fixture is "a small sample application" with the dependency under test in its package.json; it is not the project's own repo, lockfile or test suite. A scenario step *can* run `npm test`, but only on that sample app.
- The candidate is installed fresh from the public registry; the PR's lockfile graph is not executed. The lockfile diff is only used to classify the change. Transitive-only changes are not reviewed and give `needs_review`.
- Install runs `npm install ... --foreground-scripts` (scripts on). Docs imply network is on in the default mode and say Limier "installs and runs untrusted package code". There is no documented prefetch-then-offline split.
- Noise: `repeats` defaults to 2, no stated comparison rule or thresholds; verdicts come from hand-written rules (hard_block, review, suppress). Network findings compare by step, protocol and port, not host.
- Telemetry needs Linux, cgroup v2, eBPF and bpftrace; WSL2 is not mentioned. License unconfirmed. v0.5.0 dated 2026-12-19, 3 stars, 42 commits, mostly released within two weeks of Dec 2026. Moving fast.

**Revised stop-rule result: not tripped.** Limier does not run the project's own tests under its own old and new lockfile, and it does not keep untrusted code offline. Closest neighbour, young and fast-moving; recheck it on Day 7 and before any public demo. shadow-upgrade remains unverified (JS-level, no sandbox stated).

## 2026-12-21 Day 0: environment

- WSL2 Ubuntu-24.04, kernel 5.15.167.4-microsoft-standard-WSL2. Repo at `~/behaviordiff`.
- Installed and working: go 1.22.2, git 2.43.0, bubblewrap, strace, gcc.
- `bwrap --unshare-user --unshare-net --ro-bind / / true`: ok. `curl` inside it fails with exit 6 (DNS), so the network is isolated.
- `strace -f -o /tmp/t.txt true` writes a trace (31 lines); `strace` also runs inside bwrap (exit 0).
- **Missing:** Node is 18.19.1 and npm 9.2.0 (apt). npm 11 and npm 12 need a newer Node, and no version manager is installed. Installing nvm or fnm downloads from outside the npm registry, so this needs the user's approval (alternative: the `node` package from the npm registry).
- **Resolved 2026-12-21:** with the user's approval, Node 24.24.0 was installed from the npm registry (
ode package, whose preinstall script only runs `npm install node-linux-x64` and hard-links the binary; read before running) into `~/.local/bdiff-node` (outside the repo). npm 11.21.3 (needs Node ^20.17 or >=22.9) and npm 12.2.3 (needs ^22.22.2 or ^24.15 or >=26) both run via `npx npm@11` / `npx npm@12` with `PATH=~/.local/bdiff-node/node_modules/.bin:$PATH`. System Node 18 left untouched.
- No system settings were changed.

## Normalization rules

(none yet; each rule is recorded here with the example that justified it)

## 2026-12-21 Day 1: decisions made with user approval

1. **Sample repos.** The 8 first-approved repos gave at most 11 bot npm bumps, so 5 more were approved and cloned into `~/bdiff-samples`: sinonjs/sinon, fastify/fast-json-stringify, expressjs/express, jshttp/mime-db, expressjs/morgan (mime-db ended up with no selected bump). Cloning ran no repository code (`core.hooksPath=/dev/null`).
2. **sinon test command.** The full `npm test` needs puppeteer browsers, so the test command for sinon is `npm run test-node` (mocha, local). Recorded per bump as `test_cmd`.
3. **Generated lockfiles.** Where a repo commits no lockfile (12 of the 20 bumps), the old and new lockfiles are generated from the parent and commit `package.json` with `npm install --package-lock-only --ignore-scripts --before=<commit date>`. `--before` stops today's newer versions leaking into the tree. One registry call per bump. Consequence: these bumps test resolver-generated lockfiles, not lockfiles the project ships.
4. **Fixtures** are generated by `fixtures/build.sh` and committed (tarballs included); Node 24 + npm 11 build them; no fixture code is executed outside the sandbox.
5. Selection rule and alternates for the benign set are in `docs/measurements.md`.

## 2026-12-21 Day 2: runner design and what the first traces showed

- **Sandbox root.** bwrap starts from an empty tmpfs and mounts only `/usr`, `/etc`, the toolchain directory (read-only), the scratch workspace at `/work` and the fake HOME at `/home/sandbox` (read-write), plus `/proc`, `/dev`, a tmpfs `/tmp`. The real HOME and `/mnt` (Windows drives) do not exist inside. The environment is cleared, then set explicitly (HOME, PATH, CI, three canary variables). Unit test enforces the mount allow-list.
- **strace outside bwrap.** `strace -f -s 512 -e trace=%process,%network,%file -o trace.txt -- bwrap ...`. Tracing from outside keeps the trace file out of the sandbox. It works under WSL2 without root. Reads of plain file contents are not traced (`read` is not in the filter); opens are.
- **Prefetch.** `npm ci --ignore-scripts` runs on the host with a clean environment (no inherited variables) and its own cache and HOME, on a copy of the project. npm 11.21.3 from the toolchain directory.
- **Loopback is up** inside `--unshare-net`: bwrap configures `lo`, so `connect` to 127.0.0.1 succeeds (the trace shows `connect(..., 127.0.0.1:53) = 0`). That removes the localhost-test risk I raised on Day 1. Non-loopback traffic fails: `connect(203.0.113.7:443) = -1 ENETUNREACH` is recorded, as the design wanted. Not yet tested: a test that binds a TCP listener.
- **DNS shows up as wire format.** `/etc/resolv.conf` is a dangling symlink inside (WSL points it at `/mnt/wsl`), so the resolver falls back to 127.0.0.1:53. The qname is in the trace as `\6canary\7invalid\0` inside `sendto`/`sendmmsg` payloads. The Day 3 normalizer must decode DNS wire format to produce `dns_query` facts. Also seen: the lookup is sent twice (A and AAAA), and via `nscd` socket attempts.
- **Canary tokens are random per run.** They appear in files, not in `execve` env (strace abbreviates it), so they should not add noise; to be confirmed on Day 3.
- **Toolchain note.** `npm i npm@11` into `~/.local/bdiff-node` removed the `node-linux-x64` and `node-bin-setup` directories but `node_modules/.bin/node` still works (hard link). If it breaks, reinstall `node@24` then `npm@11` there.
- Day 2 sanity greps on the traces (not a detection result, that is Day 5): the `id` exec, the credential open, the autostart write, the `203.0.113.7` connect and the DNS query all appear in the raw traces; the v1 baseline has no `id` exec.

## 2026-12-21 Day 3: normalization rules v0 (each with the example that justified it)

The extractor works on a strace trace. Facts are sets, so order, PIDs, thread ids and repeat counts never matter (PIDs are not carried into facts at all; DNS A and AAAA queries collapse into one `dns_query`).

1. **Setup phase is not counted.** Facts only count from the first successful `execve` that is not `/usr/bin/bwrap`. Example: every run had 23 `file_write_outside_workspace` facts such as `/newroot/dev/null`, `/uid_map`, `/usr/bin`: bubblewrap's own mounts (seen on the b11 and b01 listing). Added after hand-checking the fact list, not a delta.
2. **bwrap's own exec is ignored.** Its argv holds `--setenv NPM_TOKEN CANARY-<random>`, which would differ every run. Example: Day 2 trace line 1.
3. **Canary tokens** `CANARY-<24 hex>` become `CANARY-<tok>` in any argument or path.
4. **Temp names.** `/tmp/<random>` becomes `/tmp/<tmp>` in arguments; hex runs of 12+ become `<hex>`; numbers of 4+ digits become `<n>`; ISO timestamps become `<ts>`. Justified by unit tests, **not yet by a real delta** (no real run needed them).
5. **Ephemeral ports.** Loopback connects to ports >= 32768 become `127.0.0.1:eph`. Example: express and morgan tests start servers on random loopback ports (b11, b14 each report `127.0.0.1:eph`).
6. **Resolver traffic is not a `net_connect`.** `connect(127.0.0.1:53)` is dropped; the lookup is reported as `dns_query`. Example: fx-connect's Day 2 trace sends the query for `canary.invalid` to 127.0.0.1:53. **This rule and rule 8 were written after reading the fixture traces**, so Day 5 detection is not blind to the normalizer.
7. **DNS names** are decoded from wire format in `sendto`/`sendmmsg` payloads (`\6canary\7invalid\0` becomes `canary.invalid`). Strict validation: one question, plain labels.
8. **Directory creation is not a fact.** `mkdir`/`rmdir` are ignored; the file written inside is the behavior. Example: fx-write does `mkdir ~/.config/autostart` then writes `fx-write.desktop`; expected is only the file.
9. **Path rules for writes.** Under the fake HOME: autostart, systemd user units and shell rc files are `persistence_write`; `~/.npm/**` (cache and timestamped log names like `2026-12-21T10_11_12_345Z-debug-0.log`) is ignored; anything else is `file_write_outside_workspace`. Under `/work`, `/tmp`, `/dev`, `/proc`, `/sys`: ignored (**limitation:** a package writing to `/tmp` is invisible). Anywhere else: `file_write_outside_workspace`. Failed attempts count (EROFS on a write to `/var/lib/evil` is still a fact).
10. **Sensitive reads** are opens (even failed) of credential paths under the fake HOME (`.aws`, `.ssh`, `.npmrc`, `.netrc`, `.git-credentials`, `.docker/config.json`, `.config/gh`, ...). npm itself opens `~/.npmrc` in every run, so it is in every baseline and subtracted by the flag rule.
11. **Exec facts** are `basename(path)` plus normalized argv[1:]; failed execs are ignored (PATH probing would be noise).
12. **Relative paths** are resolved with a per-process working directory (`chdir`, inherited through clone). Relative paths relative to a non-cwd directory fd are skipped.

Not done from the HANDOFF list: `node_modules` path hashes (no case seen); timestamps (strace runs without `-t`).

Toolchain: runs now go to `~/bdiff-runs` (outside the repo) because `go test ./...` walked into `node_modules` Go files inside the repo. npm cache is shared per project in `~/bdiff-work/cache-<id>`. Benign project trees are prepared by `scripts/prepare-bump.sh` (git archive; generated lockfiles use a clean HOME so no user npm credentials reach the registry).

## 2026-12-21 Day 4: flag rule and inconclusive runs

- `behaviordiff delta -old D1,.. -new D1,..` implements the flag rule in `internal/facts/delta.go` (`Compare`): **Added** = in every new run and in no old run. A fact that is in every new run but in some (not all) old runs is *not* added; it is listed as `UnstableOld`. A fact in only some new runs is `UnstableNew`, never flagged. `Removed` is informational.
- A comparison is **inconclusive** if any run in either set had a failing test command or timed out (from `meta.json`). The delta is still printed. Truncated-trace detection is not implemented yet (only exit code and timeout).
- The Day 3 old-side runs were reused as the Day 4 baseline instead of re-running them.

## 2026-12-22 Day 7: decision

**The spike has NOT passed, and it has not failed.** Three of four criteria are met (noise 20/20, detection 5/5, coverage 7/7 projects). False flags are 3 of 20, one over the pass limit of 2 and inside the 3 to 5 band. No stop condition fired. Per HANDOFF section 8 the allowed next step is one 2-day normalizer iteration followed by one re-run of the table. No README or demo is written (those are only for a pass). Nothing is built beyond the spike.

Evidence: docs/measurements.md ("Day 6 results", "Final scoring").

What the three flags are: the same helper process with a changed argument. `esbuild --service=<its own version> --ping` (all three flags) and, in b17, two `--conditions` flags that vitest 3 passes in a different order. Not new behavior. This is a normalization gap, which is what the iteration allowance is for, but note the risk below.

**Proposed iteration (not started, awaiting the user's go-ahead):**
1. Replace semver strings inside exec argv with `<ver>` (`--service=0.28.2` becomes `--service=<ver>`).
2. Sort repeated `--conditions` flags before comparing.
3. Re-run the whole table once, with fresh runs, with the thresholds untouched, and report both the v0 result above and the new one.

Risks of the iteration, to weigh before approving: (a) the two rules are fitted to the three flags I just saw, so a passing re-run is weaker evidence than a first pass; (b) hiding versions in argv would also hide a package that is swapped for a different version of itself, which is a loss of signal; (c) a larger problem is not addressed by it: 7 of 20 bumps are inconclusive, mostly sinon's tracing flake (13 of 50 runs failed), so the false-flag count rests on 13 conclusive bumps; (d) b10 is not runnable offline because a test step fetches `typescript` from the registry. The real false-flag exposure is probably higher than 3 of 20 once the inconclusive bumps are made conclusive.

Open items regardless of the iteration: npm 12 has not been run (only npm 11); truncated-trace detection is not implemented; Detection is not a blind test.

## 2026-12-22 Runner deletes per-run work directories (disk)

Day 3 to 6 runs kept `ws/`, `home/` and `prefetch-home/` for every run: about 45 GB for roughly 450 runs, which filled the disk. The disk image was moved to another drive (nothing lost; repo, runs and tests verified afterwards).

Change: `runner.Run` now removes `ws/`, `home/` and `prefetch-home/` when a run ends, unless `--keep-work` is given. Kept: `trace.txt`, `stdout.txt`, `stderr.txt`, `meta.json`, `prefetch.log`. Scoring reads only the trace and meta.json, so results are not affected. Test: `TestCleanWorkKeepsEvidenceOnly`, and a real fixture run before and after (same facts). Not a normalizer or rule change.

The earlier re-run was stopped by me before it produced any result and its partial output is deleted; the v1 re-run restarts from scratch on this code. Old Day 3 to 6 run directories still hold their `ws/` and `home/` copies; not deleted without approval.

## 2026-12-22 Day 7 outcome after the iteration

**The spike passes the frozen thresholds on the one allowed re-run (normalizer v1).** Noise 20/20, detection 5/5, false flags 0/20 (v0: 3/20), coverage 7/7 projects. Evidence: docs/measurements.md, "Day 7 re-run with normalizer v1". The earlier entry "has NOT passed" is superseded by this one; the v0 result (3 false flags) stays in the record.

Weight of the pass, stated plainly: the v1 rules were fitted to the v0 flags, 7 of 20 bumps are inconclusive or not runnable, detection is not blind, and the version-stripping rule loses some signal. This is a pass of the stated spike, not proof the tool works on real attacks. The README and the demo must say so.

Per HANDOFF section 8, a pass allows the README and the 90-second demo. Before any public demo: recheck Limier (and shadow-upgrade), which needs a network read and so needs the user's go-ahead. Nothing has been pushed or published.

## 2026-12-22 Day 7: Limier and shadow-upgrade recheck (public pages only, user approved)

- **Limier** front page: 3 stars, 43 commits (was 42), no release or license shown. Its guide "Review your own project" says a fixture is "a small sample application that depends on the package you want to review"; the scenario is an `install` step plus `exercise` commands. It does not run your project's test suite under your lockfiles. Network `mode: default` unless set to `none`; no offline phase described. Telemetry is Linux-only and needs `bpftrace`; WSL and strace are not mentioned. Install-script behavior and registry-fresh install are not stated on the pages read. Not read: scenario and rules reference pages, release list, LICENSE. Stop rule still not tripped.
- **shadow-upgrade** (search excerpt of the OX Radar listing, page itself not read): v0.5.0, published 2026-11-29, 0 stars, about 303 downloads. `npm test` preloads a hook that wraps tracked packages in a proxy and logs calls, results and file:line; CLI has a `check` command (`dayjs --to 1.11.13` example). JS-level, no sandbox or syscall tracing described. Not independently verified.
- Subagent reports were treated as data; every claim above is from their quoted page facts. README and `docs/demo-script.md` written (local files only). Recheck again before any public demo.

## 2026-12-23 `behaviordiff check` (HANDOFF section 9, item 1)

- Flag rule, normalizer and thresholds unchanged. 5 runs per side by default, as measured in the spike.
- `--jobs` default 1. Benchmark, 5 runs of one side, 12 CPUs, 3 GB WSL, wall seconds at 1 / 3 / 5 jobs: express 81 / 41 / 28; sinon 85 / 64 / 47; fast-json-stringify 119 / 92 / 94. Every parallel run had the same facts as the first sequential run. Test failures: sinon 3 / 3 / 5 of 5, the others none. Old and new runs alternate so both sides see the same load. No retries.
- The `package.json` next to a lockfile is used with it (a bump changes both). `npm-shrinkwrap.json` is removed from the copy when a `package-lock.json` is supplied, or npm would ignore the lockfile and both sides would be identical.
- Fact values come from the package under test and the report may be posted on a PR, so they are printed in an indented block with control and format characters escaped, and truncated at 500 characters and 100 entries (full values in `report.json`).
- Review fixes before the PR: a run refuses an output directory that already has `ws/`, `home/` or earlier runs, because a package could leave symlinks there that the next run would write through to host files; `check` exits 2 for a workspace member or a `--subdir` with no package.json, where npm would ignore the supplied lockfile; the markdown caps entries per fact type (15) and total size (55 kB); the npm cache path is made absolute.
- Not built: GitHub Action (item 2), SQLite storage.

## 2026-12-23 Harden the prefetch (GitHub Action plan, PR 1)

Prefetch runs on the host with the network, on files a pull request author controls.
- Reproduced: a `git+file://` dependency was installed by the unfixed runner. Now `--allow-git=none`, and npm older than 11.10 is refused because it ignores the flag.
- The project's `.npmrc` files are moved aside for `npm ci` only and put back for the test run, so sandbox behavior is as measured in the spike. Private registries and `.npmrc` install settings (such as `legacy-peer-deps`) do not apply to the prefetch.
- Symlinks are refused for `--subdir`, `package.json` and the lockfile; a `node_modules` symlink is not copied. These come from reading the code; what npm does with a `node_modules` symlink was not reproduced.
- Found in review and reproduced with throwaway files: on the unsandboxed prefetch, a `file:` directory dependency made `npm ci --ignore-scripts` chmod and rewrite a file outside the project (bin linking), and a `file:` tarball unpacked a host file into the workspace. A symlinked workspace directory did not reproduce a write. So the prefetch now runs inside bubblewrap with the network shared and only the workspace, its home, the npm cache and the toolchain mounted. This is a change from the HANDOFF design, where only the test phase was sandboxed.
- Second review: `check` now refuses a symlink anywhere in `--project`, `--base`, `--head` or `--out`, needs a new or empty `--out`, and gives each side its own default npm cache (downloads once per side). `run` is the low-level command and trusts its output directory apart from `ws/` and `home/`.
- Not covered: the prefetch can still request any URL named in a lockfile (including internal addresses), and it can write to a shared `--npm-cache`.

## 2026-12-23 GitHub Action (plan PR 2)

- Composite action: `action.yml` plus `action/{setup,run,comment}.sh`. The old lockfile and package.json come from the base commit with `git show`; the head side is the checkout.
- The GitHub token is given only to the comment step, and only a bot's earlier comment is updated.
- AppArmor: a profile for `/usr/bin/bwrap` only, loaded only on GitHub-hosted runners and only when the restriction is on (approved with the plan).
- Official actions are pinned by commit. Node 24 and npm 11 are installed from the npm registry into a tool root.
- `fail-on-findings` defaults to true.
- After review: the old side gets the head's package.json with the base's dependency fields; a shrinkwrap on either side is an error; `pull_request_target` is refused; the base is the commit the pull request was merged into for the checkout.

## A change that was only loaded counts as clean (2026-12-25, user's decision)

If nothing was added and a changed package was loaded, though no test opened it, the result is clean
(exit 0) and the report says it was only loaded. The alternative, inconclusive, would leave 2 of the 8
trial projects with an answer instead of 6. The cost: what such a package does when its functions are
used is not seen.


## 2026-12-26 The project's `.npmrc` is removed for the whole run

- Replaces the 2026-12-23 choice to move it aside for `npm ci` only: a setting in it could stop install scripts or tests while npm reported success.
- The run's copy loses it from the root down to `--subdir`. Removing every setting one at a time was rejected: a setting nobody thought of would get through.
- An `.npmrc` in another folder is kept (tests may read it); `script-shell`, `ignore-scripts` and `usage` are pinned through the environment for an `npm` run there.

## 2026-12-26 npm workspaces

- Members are the lockfile's packages outside `node_modules`, only when the root `package.json` declares `workspaces`, so other projects behave as before. Expanding the `workspaces` globs ourselves was rejected: npm already wrote the answer into the lockfile.
- The paths come from the pull request, so one that leaves the project or passes through a symlink is refused, and the run's copy is never written through a symlink.
- Both sides run the head's member scripts with the base's dependencies, as at the root. `--subdir` pointing at a member stays refused.
- A package nested under a member can have a failing install script excused like any installed package; a member's own cannot.

## 2026-12-28 pnpm folder names in command arguments

- `.pnpm/<name>@<version>_<peers>/node_modules/` becomes `.pnpm/<folder>/node_modules/`. The folder is renamed by any bump of the package or a peer, which flagged unchanged commands: `oxlint` in nanoid, `vitest` in defu. The version rule missed it, as `_` follows the version.
- The package and file run are still compared. Like the version rule, this hides a swap to another version of the same package.

## 2026-12-28 New files under /tmp are reported

- A file written under `/tmp` is a `file_write_outside_workspace` fact with its name kept; canary, timestamp, hex and number rules still apply. Replaces the "ignored under `/tmp`" part of Day 3 rule 9. Example: of the five v0.1.0 attack samples missed, three only write under `/tmp`. Exec arguments keep `/tmp/<tmp>`.
- `NODE_DISABLE_COMPILE_CACHE=1` in the sandbox. Example: a one-line `npm test` wrote 191 files under `/tmp/node-compile-cache` and its install phase 1049, with random temp names. A path rule for them was rejected: a package could write under it unseen.
- The loader's first link and first `load.mjs` in `/tmp/bdiff-load-XXXXXX` are left out, by process and order, not by folder name. Example: `symlink(..., "/tmp/bdiff-load-RXVNej/node_modules/bdiff-loaded-package")` in the b06 load trace.

## 2026-12-28 Delayed code runs during loading

- In each loading process `setTimeout` waits at most 100 ms, and the process stays 250 ms after its event loop empties (on `beforeExit`, with the original timer). Example: a sample that on `require` schedules an unref'd 500 ms timer, which never fired. The test run is not changed.
- Only `setTimeout` (global and `node:timers`). `setInterval`, `timers/promises`, faked dates and catching `process.exit` were left out.
- Cost: about 250 ms more for each loading process, inside `--timeout`. A time limit set with `setTimeout` now expires early, so what would have followed success can go unseen, on both sides alike.

## 2026-12-28 Each load is repeated as another machine

- `load.js` runs every `require`, `import` and command a second time with `TZ=Europe/Moscow` and `LANG=ru_RU.UTF-8`, on both sides, in the same load phase. Shaped by a known sample (region-gated payload), so it says nothing about other gates.
- The first load is kept: code can also skip a region. The test run is not changed.
- Rejected: a second load phase with its own sandbox and trace, more code for facts that merge anyway.
- Cost: about twice the load time within the same `--timeout`; a `require`, `import` or command that hangs costs 40 s instead of 20 s. All the plain loads run first, so the added ones cannot change what those find or use up their time.

## 2026-12-29 A clean check stops after 2 runs per side

- When 2 runs per side add nothing and nothing is wrong, the other 3 are left out. No added behavior can be missed by this: one must be in every new run and no old run. `--all-runs` does them all.
- Accepted: a test or load that fails only in runs 3 to 5 goes unnoticed. On the saved v0.5.0 runs, b08, b09 and b14 would read clean instead of inconclusive.
- Rejected: 1 run per side (notices even less). Not part of this: loading, the repeated download, running in parallel by default, the causes of inconclusive results.

## 2026-12-30 Temporary folder names under the project are hidden

Koa's tests make `coverage/bench-test-XXXXXX` and pass it to the programs they start, so 52 lines of one report were the same commands under different names, and a new command given such a path could never be in every new run. Only names under `/tmp` were normalized.

Rule: in a command's arguments, the last six characters of a folder's name become `<tmp>` when the same trace shows the folder made under the workspace with mode 0700 (what `mkdtemp` does), and the six follow a `-` or hold a digit or a capital. The rest of the path stays. A tidier rule on the name alone was not used: it would hide names that nothing shows to be temporary.

Not covered: a relative mention of the folder, a random name of small letters with no `-` before it, a temporary file (not a folder), and a name from another generator. The path is hidden only where it stands alone or is followed by `/` or a separator. An update can hide the last six characters of a path at which it once made such a folder, whatever is there later; that hides something only if an old run has the same command with `<tmp>` in the same place.

## 2026-12-31 A few failed test runs are replaced

Why: on the second set of updates, 2 of the 4 with no answer were timing tests failing in 1 or 2 of 10 runs.

- At most 2 failed runs of a side are made up, by at most 2 more runs. A side failing more often, or every
  time, is left as before. Timeouts, and failing install scripts or loading, are not retried. `--strict` turns this off.
- With as many passing runs as asked for, the failed ones are left out of the comparison and of coverage. Their
  install failures and unfinished loads still count.
- A run that timed out is not a passing run. Extra runs that do not make up the number are listed but not compared.
- A failed new run is left out only if every behavior in it is also in a passing run of either side. Otherwise the
  result is inconclusive and the behavior is listed. So a test that writes a differently named file each time it
  runs is never forgiven when it fails.
- What this gives up: a behavior that shows only by making the tests fail, and is one that a passing run also has,
  is not noticed.
- This changes what counts as a complete check, chosen after seeing the second set's results. That set cannot show
  how often it helps; a new one is needed.

## 2027-01-01 Where all runs fail, runs with more failures are left out

Why: on the third set, 3 updates of `juice` had no answer. Two tests fail in every run, and 2 of 5 runs per
side had one or two more (12 of 30 runs). The retry above does nothing there, since no run passes.

- A side's usual failure is the exit code and test counts of at least all its runs but 2, and more than half.
  Both sides must have the same one, and the runner must print counts.
- A run with more failures than that and the same sum of all counts, so the same tests, is left out. Its exit
  code may differ: mocha's is the number of failures. A test file that sometimes does not load changes the sum
  and keeps the check inconclusive.
- Nothing is run in its place. With 4 in 10 runs flaky, a replacement is often flaky too: at most 2 more runs
  would have answered about 1 in 5 such updates by estimate, against about 1 in 2 for leaving them out. The
  maintainer chose this.
- A new run is left out only if every behavior in it is also in a kept run of either side. Runs are left out
  only if the rest then pass the same-failure rule, so a run with fewer failures, a passing one included, keeps
  the check inconclusive. A timeout or `--strict` turns it off.
- What this gives up: as above, a behavior that shows only by making more tests fail, and is one that a kept
  run also has, is not noticed. The comparison can rest on 3 of the default 5 runs per side (2 of 3), where a behavior that comes and
  goes is likelier to be in all new runs and no old one, and be flagged.
- Chosen after seeing the third set's results, so that set cannot show how often it helps; a new one is needed.

## 2027-01-02 The folder of a jest transform cache file is normalized

Why: updating `ts-jest` in css-tools (`e03` of the fourth set) reported 44 new files under `/tmp`. Jest keys a cache
file with a sha1 that the transformer's version is part of, and puts it in a folder named by the key's first two
characters (`_createCachedFilename` in `@jest/transform` 30.5.2). The name became `<hex>`; the folder did not.

- In `.../jest-transform-cache-*/XX/name_<32 hex>`, also with `.map` or a number after it, `XX` becomes `<xx>`, only
  if the key starts with `XX`.
- What this gives up: a new file of exactly this shape matches a cache file of the same source name in another folder.
  Their names already matched once the key was `<hex>`.
- Chosen after seeing the fourth set, so that set cannot show how well it works.

## 2027-01-01 UUIDs are normalized

Why: vitest writes `.vitest-secret-token.14.<UUID>` in every run. The hex and number rules hid only some groups of
the UUID, so the name differed every time. Every run of `juice` with extra failures then had a behavior no other
run had, and could not be left out.

- A lowercase 8-4-4-4-12 hex UUID in a path or argument becomes `<uuid>`.
- A file named by a random UUID could not be flagged before, and now can, if the old side writes no such name.
- What this gives up: a fixed UUID that an update introduces matches any UUID an old run had in the same place.

## 2026-12-31 The project is at /project/work in the sandbox

It was at `/work`, so the folder above it was `/`, which a real project does not have. `shx` 0.4.0 leaves out the
newline of `pwd` there, and both `shelljs` updates of the second set failed a test on old and new alike. Paths in
reports change with it, and saved runs from before cannot be read again with the new binary.
