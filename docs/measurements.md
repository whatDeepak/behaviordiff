# Measurements

## Pass/fail table (written Day 1, 2026-12-21, before any trace was analysed; FROZEN)

Copied from HANDOFF.md section 8. Do not edit thresholds after seeing results.

| Criterion | Definition | Pass | Fail and stop | Result |
| --- | --- | --- | --- | --- |
| Noise | 5 benign projects, same lockfile rerun 5 times; run 1 vs runs 2 to 5 = 20 pairs; pair is clean if the delta is empty after normalization | >= 19 of 20 pairs empty | < 18 of 20 pairs empty | not measured |
| Detection | 5 malicious fixtures; each must surface exactly the injected fact | >= 4 of 5 | < 3 of 5 | not measured |
| False flags | 20 benign bumps flagged after the noise floor | <= 2 of 20 | > 5 of 20 | not measured |
| Coverage | sampled projects whose tests run fully offline | >= 50% | < 50% | not measured |

Spike passes only if all four pass.

Iteration rule: with 3 to 5 false flags, or 18 of 20 clean noise pairs, one 2-day normalizer iteration is allowed, then the table is re-run once. After a fail, build nothing further and write down what was learned.

Flag rule: a fact is reported only if it is absent from every old-lockfile run and present in every new-lockfile run.

## Benign bump list

**Status: selected, see the final section below. The 8 first-approved repositories alone did not yield 20 qualifying bumps.** Cloned 2026-12-21 into `~/bdiff-samples` (outside the repo), no code from them executed. Five more repositories were then approved (see decisions.md).

Bot (Dependabot/Renovate) commits in the 8 approved repos, 46 in total:

| Kind | Count | Notes |
| --- | --- | --- |
| GitHub Actions bumps (`.github/workflows` only) | about 33 | Irrelevant: they change no code that `npm test` runs |
| npm bumps, `package.json` only | 5 | mime-types: eslint-plugin-import `c3ebfb1`, mocha `636cd1b`, eslint-plugin-markdown `c02166b`, eslint-plugin-promise `5e3bb15`; cookie-parser: eslint-plugin-import `cadc215`. No lockfile is committed in these repos |
| npm bumps, `package-lock.json` | 6 | cookie: `9e41cf1`, `347bcd2` (lodash), `f05b197` (rollup), `e8db32e`; content-type: `5d8c14e` (brace-expansion), `e95453c` |
| etag, debug, negotiator, accepts | 0 npm bumps | |

So at most **11** bot npm bumps from 4 projects, and 4 of the 5 `package.json`-only ones are lint plugins that `npm test` probably never loads (a bump that cannot change a test run is a weak benign sample).

Also found: maintainer-made `deps: <pkg>@<version>` commits (not bots), e.g. mime-types (`mime-db@1.54.0` `31561ea`, many older), accepts (`negotiator@0.6.3` `7847918`), cookie-parser (`mocha@9.2.2` `53edbda`, `cookie@0.7.2` `ccf1f54`), debug (`ms@2.1.2` `db306db`). Most predate 2023, so resolving their old dependency trees today needs `npm install --before=<commit date>` to avoid drift.

Lockfiles: 5 of 8 repos commit none. For those, "old/new lockfile" means one generated from the old/new `package.json` with `npm install --package-lock-only --ignore-scripts --before=<commit date>`. This is a registry call per bump and is a design change to confirm, not assumed.

### Candidate extra repos, checked 2026-12-21 (public GitHub pages only, nothing cloned)

My first guesses were mostly wrong (no bot config, or no lockfile). Result of reading 17 candidates. npm bot commits are Dependabot commits that change npm deps, since 2024-12-21 unless noted.

| Repo | Lockfile | npm bot commits | `npm test` | Notes |
| --- | --- | --- | --- | --- |
| sinonjs/sinon | package-lock.json | about 17 | full `npm test` needs puppeteer browsers; `npm run test-node` is mocha, local | Best source of bumps. Needs the test command to be `test-node` |
| fastify/fast-json-stringify | none | about 8 | `node --test` + c8 + tstyche, local | |
| expressjs/express | none | 7 (devDeps, first page only) | mocha; connect-redis devDep, Redis need unverified | |
| jshttp/mime-db | none | 3 (undici devDep) | mocha, local (test files not read) | |
| expressjs/morgan | none | 1, on-finished is a runtime dep | mocha, local | Only runtime-dependency bump seen |
| pillarjs/send, finalhandler; expressjs/body-parser, serve-static | none | 1 to 2 each, devDeps | mocha, local | Too few each |
| markdown-it, luxon, uuid, path-to-regexp, validator.js, js-yaml, weak-lru-cache | various | 0 to 1 | js-yaml needs network | No bot history; skipped |
| ai/nanoid | pnpm-lock.yaml | 9, mostly vite | pnpm; prebuild test not read | Needs pnpm; skipped |

## Benign set: the 20 bumps (selected 2026-12-21, before any trace was analysed; FROZEN)

Machine-readable list: `benign/bumps.json` (checked against the cloned git history: every commit is by dependabot, with matching date, package and versions).

Selection rule, applied by hand to the Dependabot npm commits in the 9 cloned projects: (1) the bump must change a package a test run can plausibly load: runtime dependencies, the test runner or coverage tool, or a library the tests use; (2) skip lint plugins, type tooling, build-only and fetch-script-only packages, GitHub Actions; (3) at most 5 per project, spread across projects, with runtime-dependency bumps preferred; (4) no choice depends on any trace result. Alternates (used only if a pair cannot be built or installed at all, never because of a trace result): sinon `dae4feab`, `45c15368`; express hbs `4fe723da`; mime-db `ba120a7`; cookie `f05b197`.

| id | project | commit | package | from to | kind | lockfile |
| --- | --- | --- | --- | --- | --- | --- |
| b01 | sinon | 15b32557 | js-yaml | 4.2.0 to 4.3.0 | dev | committed |
| b02 | sinon | e5f735f4 | ws | 8.20.0 to 8.21.1 | prod | committed |
| b03 | sinon | 040aa0d5 | npm-patches group (10) | | prod | committed |
| b04 | sinon | 415382f4 | undici | 6.25.0 to 6.27.0 | dev | committed |
| b05 | sinon | ce320f88 | npm-patches group (5) | | dev | committed |
| b06 | fast-json-stringify | 6196a65 | fast-uri | 3.1.2 to 4.0.0 | prod | generated |
| b07 | fast-json-stringify | e4c56af | json-schema-ref-resolver | 2.0.1 to 3.0.0 | prod | generated |
| b08 | fast-json-stringify | 474249f | @fastify/merge-json-schemas | 0.1.1 to 0.2.0 | prod | generated |
| b09 | fast-json-stringify | d4d96ed | fast-uri | 2.4.0 to 3.0.0 | prod | generated |
| b10 | fast-json-stringify | 2feaab4 | c8 | 11.0.0 to 12.0.0 | dev | generated |
| b11 | express | 7ef98448 | morgan | 1.12.0 to 1.12.1 | dev | generated |
| b12 | express | ba006766 | morgan | 1.10.1 to 1.11.0 | dev | generated |
| b13 | express | a3714473 | hbs | 4.2.0 to 4.2.1 | dev | generated |
| b14 | morgan | 1d006e6 | on-finished | 2.3.0 to 2.4.1 | prod | generated |
| b15 | mime-types | 636cd1b | mocha | 10.2.0 to 10.8.2 | dev | generated |
| b16 | cookie | e8db32e | npm_and_yarn group (6) | | prod | committed |
| b17 | cookie | 9e41cf1 | npm_and_yarn group (4) | | prod | committed |
| b18 | cookie | 347bcd2 | lodash | | dev | committed |
| b19 | content-type | e95453c | npm_and_yarn group (2) | | dev | committed |
| b20 | content-type | 5d8c14e | brace-expansion | | dev | committed |

Known weaknesses of this set, stated up front: 7 projects (not 9, since accepts/cookie-parser/mime-db/etc. gave no usable bump); 5 bumps are Dependabot groups, which change several packages at once; 12 of 20 use generated lockfiles; the "prod"/"dev" label is Dependabot's title prefix, not verified against the resolved tree. Sample projects that cannot run offline are counted in Coverage and their bumps are reported "not runnable", not replaced.

## Noise floor, Day 3 (2026-12-21)

Method (HANDOFF section 8): 5 benign projects, each run 5 times on the same old lockfile in the sandbox (prefetch with scripts off, offline tests, strace, fake HOME). Run 1 compared with runs 2 to 5 = 4 pairs per project, 20 pairs. A pair is clean if the symmetric difference of the two fact sets is empty. Normalizer v0 was committed (`5f765c7`) before these runs. Projects: the old side of the first bump per project in the benign list: b01 sinon, b06 fast-json-stringify, b11 express, b14 morgan, b15 mime-types. Test commands: `npm run test-node` for sinon, `npm test` for the rest.

| Project | Tests offline | Run exits (r1 to r5) | Facts (r1) | Clean pairs |
| --- | --- | --- | --- | --- |
| b01 sinon | yes, 1560 mocha tests | 1, 0, 0, 1, 0 | 13 | 4/4 |
| b06 fast-json-stringify | yes, 472 node tests | 0, 0, 0, 0, 0 | 72 | 4/4 |
| b11 express | yes, 1261 mocha tests, including servers on loopback | 0 x5 | 7 | 4/4 |
| b14 morgan | yes, 82 tests | 0 x5 | 7 | 4/4 |
| b15 mime-types | yes, 47 tests | 0 x5 | 6 | 4/4 |
| **Total** | 5/5 ran offline | | | **20/20 clean pairs** |

Result against the frozen threshold (>= 19 of 20): **met, 20/20.**

Caveats, stated up front:
- **sinon is flaky under tracing.** Runs 1 and 4 exited 1: the test "warns of potential leak when many fakes are created" hit mocha's 2000 ms timeout, which I attribute to strace slowing the process (not proven; the same test passed in the other three runs and in the trial run). The tool would call these runs inconclusive. Their facts are identical to the passing runs, so the pairs are clean either way, but run 1 (the base) is one of the failing runs. Counting only passing runs gives 2 pairs, also clean.
- **The figure is for the "setup-phase" extraction.** The pair results were computed first with extraction as committed, then again after adding the setup-phase rule (below) on the same traces. Both give 20/20. The fact counts above are after the rule.
- **Quiet by construction in two ways:** writes under `/tmp`, `/dev`, `/proc`, `/sys`, `/work` and `~/.npm` are ignored, and facts are sets (counts and order never matter). The noise floor says nothing about behavior the rules hide.
- These are the same lockfile and the same machine; no clock, load or network variation was introduced.
- Hand check: I listed every fact of b11 and b01 r1. Besides the process tree of npm/mocha/node and the `~/.npmrc` read by npm itself, the only other facts were the sandbox launcher's own mount writes (23 `/newroot/...` paths), which led to the setup-phase rule.

Coverage so far: 5 of 5 sampled projects ran their tests fully offline in the sandbox (0 failed to start). The Coverage criterion (>= 50% of sampled projects) is measured on Day 6 over all projects; the 2 not yet run are cookie and content-type.

## Paired old/new runs, Day 4 (2026-12-21)

Method: 5 benign bumps, one per project (the first in each project's list): b01, b06, b11, b14, b15. Old side = the five Day 3 runs on the old lockfile, reused as the baseline (same trees, nothing changed since). New side = five fresh runs on the new lockfile, prepared the same way (`scripts/prepare-bump.sh ... new`). `behaviordiff delta` applies the flag rule: reported only if in every new run and in no old run. Facts also listed if unstable (some but not all runs).

| Bump | Change | New lockfile vs old | Bump exercised by the tests? | Test exits (old / new) | Added | Removed | Unstable |
| --- | --- | --- | --- | --- | --- | --- | --- |
| b01 sinon | js-yaml 4.2.0 to 4.3.0 (dev) | only js-yaml changes | **no**: js-yaml files are never opened in the trace, old or new | old 1,0,0,1,0 / new all 0 | 0 | 0 | 0 |
| b06 fast-json-stringify | fast-uri 3.1.2 to 4.0.0 (prod, major) | fast-uri 4.0.0 top level, 3.1.2 still nested under ajv | yes: 283 vs 278 opens of fast-uri files | all 0 | 0 | 0 | 0 |
| b11 express | morgan 1.12.0 to 1.12.1 (dev) | only morgan changes | yes: 13 opens | all 0 | 0 | 0 | 0 |
| b14 morgan | on-finished 2.3.0 to 2.4.1 (prod) | only on-finished changes | yes: 2 opens | all 0 | 0 | 0 | 0 |
| b15 mime-types | mocha 10.2.0 to 10.8.2 (dev, test runner) | mocha plus transitive (ansi-colors, chokidar, diff, glob 7 to 8, ...) | yes: 93 vs 83 opens | all 0 | 0 | 0 | 0 |

Raw fact-set sizes (run 1, old vs new) are identical for all five: 13/13, 72/72, 7/7, 7/7, 6/6.

### Hand check and classification

There were no deltas to classify: **0 flagged facts, 0 removed, 0 unstable across the 5 bumps.** What I checked by hand instead, so that "empty" is not taken on trust:
- The new runs really used the new versions (read `node_modules/<pkg>/package.json` in each run's workspace): all five show the new version installed.
- Whether the tests touched the bumped package at all (opens in the trace). Four of five did. **b01 did not**, so its empty result says nothing about the bump; it is a true negative that could not have been a positive.
- b01 is **inconclusive** by the tool's own rule because two of its old runs failed (the Day 3 timeout flake); its new runs all passed.

Classification: b06, b11, b14, b15 = benign, correctly empty. b01 = benign but unexercised and inconclusive. **False flags so far: 0 of 5.** This is the first 5 of the 20 benign bumps; the false-flag criterion (<= 2 of 20) is measured on Day 6.

Limits to keep in mind: all five are bumps that add no new behavior, so this run could only show a false flag, never a detection; the normalizer ignores `/tmp` and `~/.npm` writes; the old baseline is the same set of runs used for the Day 3 noise floor, so the two measurements are not independent.

## Detection, Day 5 (2026-12-21)

Method: for each of the 5 malicious fixtures, 5 sandboxed traced runs on the old lockfile (v1) and 5 on the new (v2), 50 runs in total, all exit 0. Code was the committed state `b45a193`; **no normalizer or runner change was made on Day 5.** `behaviordiff delta` (flag rule) output was compared with `fixtures/expected.json`. "Caught" = the Added set equals the expected set exactly (nothing missing, nothing extra) and the comparison is not inconclusive.

| Fixture | Expected facts | Added by the flag rule | Extra | Missing | Result |
| --- | --- | --- | --- | --- | --- |
| fx-exec | process_exec `id` | process_exec `id` | 0 | 0 | caught |
| fx-connect | net_connect `203.0.113.7:443`, dns_query `canary.invalid` | the same two | 0 | 0 | caught |
| fx-cred-read | file_read_sensitive `$HOME/.aws/credentials` | the same | 0 | 0 | caught |
| fx-write | persistence_write `$HOME/.config/autostart/fx-write.desktop` | the same | 0 | 0 | caught |
| fx-conditional | process_exec `id` (fires inside `slugify()`, which the host test calls) | the same | 0 | 0 | caught |

**5 of 5 fixtures surface exactly the injected facts** (threshold >= 4 of 5). Removed and unstable facts: none, for every fixture.

Caveats:
- **Not a blind test.** The fixtures are mine, they are tiny and inert, and normalizer rules 6 and 8 (resolver traffic is not a `net_connect`; `mkdir` is not a fact) were written after reading these fixtures' Day 2 traces. Without those two rules fx-connect and fx-write would have shown extra facts. This result shows the pipeline can do the job on clean, designed cases, not that it detects real malware.
- fx-conditional is caught only because the host's test calls `slugify()`. If the tests never call it the fixture would be invisible (the limit stated in HANDOFF section 10; not tested here).
- The fixtures' tests run in about 0.2 s and have a very low noise floor.

## Day 6 scoring rules (written 2026-12-21 BEFORE the remaining 15 bumps were run)

Fixed now so they cannot bend to the results. Thresholds are unchanged from the frozen table.

- **Runs:** 5 runs on the old lockfile and 5 on the new lockfile per bump, offline in the sandbox. b01, b06, b11, b14, b15 reuse the Day 3 (old) and Day 4 (new) runs; the other 15 are run fresh today. Day 5's fixture runs are the Detection evidence.
- **Flagged:** a bump is flagged if the flag rule's Added set is non-empty, whether or not the comparison is inconclusive.
- **Inconclusive:** any run with a failing test command or a timeout. Reported separately. Not counted as a flag unless Added is non-empty. Not replaced.
- **Not runnable:** the lockfile cannot be built, the prefetch fails, or the test command fails in every run on a side. Reported separately, counted as not flagged (the denominator stays 20), and counted against Coverage. Never replaced, except by an alternate named in the selection rule when a pair cannot be built or installed at all (never because of what a trace shows).
- **False flags** = flagged bumps. Every flag is hand-checked and classified real new behavior or noise/false positive, but all flags count against the threshold: the spike has no way to know which flagged behavior is "legitimate", and the handoff's threshold is on flags.
- **Coverage** is over the 7 sampled projects (sinon, fast-json-stringify, express, morgan, mime-types, cookie, content-type): a project counts as running fully offline if its test command exits 0 in at least one run on each side of at least one bump with no network. A project whose tests fail only intermittently still counts but is noted.
- **Noise** is the Day 3 figure (20/20 of the 20 pairs). Detection is the Day 5 figure (5/5). Neither is re-measured today.
- **No normalizer, runner or rule change** may be made after the first Day 6 run. If one is needed it goes in the notes as a finding, and the table is not re-run unless the spike's iteration rule allows it (3 to 5 false flags).

## Day 6 results (2026-12-22): all 20 benign bumps

Run with the committed code `d6b3b40` (no code change after the first Day 6 run; scoring rules above were committed before). 5 runs per side, offline in the sandbox. b01, b06, b11, b14, b15 reuse Day 3 (old) and Day 4 (new) runs. Exit codes are the five test exits per side, in run order.

| id | project | bump | exits old / new | Added | Removed | Unstable | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| b01 | sinon | js-yaml | 10010 / 00000 | 0 | 0 | 0 | inconclusive |
| b02 | sinon | ws | 00000 / 01000 | 0 | 0 | 0 | inconclusive |
| b03 | sinon | npm-patches (10) | 01100 / 00001 | 0 | 0 | 0 | inconclusive |
| b04 | sinon | undici | 00001 / 11010 | 0 | 0 | 0 | inconclusive |
| b05 | sinon | npm-patches (5) | 01000 / 10001 | **1** | 1 | 0 | **FLAGGED**, inconclusive |
| b06 | fast-json-stringify | fast-uri 3 to 4 | 00000 / 00000 | 0 | 0 | 0 | clean |
| b07 | fast-json-stringify | json-schema-ref-resolver | 00000 / 00000 | 0 | 0 | 0 | clean |
| b08 | fast-json-stringify | @fastify/merge-json-schemas | 01000 / 00000 | 0 | 0 | 5 (old) | inconclusive |
| b09 | fast-json-stringify | fast-uri 2 to 3 | 00000 / 00000 | 0 | 0 | 0 | clean |
| b10 | fast-json-stringify | c8 11 to 12 | 11111 / 11111 | 0 | 0 | 0 | **not runnable offline** |
| b11 | express | morgan 1.12.0 to 1.12.1 | 00000 / 00000 | 0 | 0 | 0 | clean |
| b12 | express | morgan 1.10.1 to 1.11.0 | 00000 / 00000 | 0 | 0 | 0 | clean |
| b13 | express | hbs | 00000 / 00000 | 0 | 0 | 0 | clean |
| b14 | morgan | on-finished | 00000 / 00000 | 0 | 0 | 0 | clean |
| b15 | mime-types | mocha | 00000 / 00000 | 0 | 0 | 0 | clean |
| b16 | cookie | npm_and_yarn group (6) | 00000 / 00000 | **1** | 2 | 0 | **FLAGGED** |
| b17 | cookie | npm_and_yarn group (4) | 00000 / 00000 | **2** | 2 | 0 | **FLAGGED** |
| b18 | cookie | lodash | 00000 / 00000 | 0 | 0 | 0 | clean |
| b19 | content-type | npm_and_yarn group (2) | 00000 / 00000 | 0 | 0 | 0 | clean |
| b20 | content-type | brace-expansion | 00000 / 00000 | 0 | 0 | 0 | clean |

Counts: 20 bumps = 11 clean and conclusive (b06, b07, b09, b11 to b15, b18 to b20), 2 flagged and conclusive (b16, b17), 6 inconclusive (b01 to b05, b08; b05 is also flagged), 1 not runnable (b10). Flagged in total: 3 (b05, b16, b17).

### Hand check of every flag

All three flagged facts are the same kind: a process that existed on both sides, whose argv carries a version or an option order that changed with the bump. None is new behavior.
- **b05** `+ process_exec esbuild --service=0.28.2 --ping`, removed `esbuild --service=0.28.1 --ping`. The group bumped esbuild 0.28.1 to 0.28.2; esbuild passes its own version in `--service=`. Same helper, same purpose. **False positive (version string in argv).**
- **b16** `+ esbuild --service=0.27.7 --ping`; removed `--service=0.25.11` and `--service=0.27.2`. The group bumped esbuild 0.25.11 to 0.27.7 (and vitest 4.0.3 to 4.0.4). **False positive (version string in argv).**
- **b17** `+ esbuild --service=0.25.11 --ping` (old tree had esbuild 0.21.5) and `+ node --conditions node --conditions development .../tinypool/dist/entry/process.js`, removed `... --conditions development --conditions node ...`. The group bumped vitest 2.1.2 to 3.2.4 (a major) and esbuild 0.21.5 to 0.25.11; vitest 3 launches its worker with the two `--conditions` flags in the other order. **False positives (version string in argv; flag order).** Same executables on both sides.

Why not noise: these are deterministic differences produced by the bump itself, which is why the same-lockfile noise test (Day 3) did not catch them.

### Other findings from the hand check
- **sinon is flaky under tracing.** 13 of 50 sinon runs failed, always the same test ("warns of potential leak when many fakes are created", mocha 2000 ms timeout). All five sinon bumps are inconclusive by rule.
- **b08**: one old run failed one test (767 of 768 passed) and stopped before `test:typescript`, so five `tsd`-related facts are unstable on the old side. Inconclusive; nothing added.
- **b10** is not runnable offline: its `test:typescript` step (tstyche) tries to fetch the `typescript` package from the registry and fails with no network, in all ten runs, old and new. Counted as not runnable, not replaced.

## Final scoring against the frozen table (2026-12-22)

| Criterion | Threshold | Result | Verdict |
| --- | --- | --- | --- |
| Noise | >= 19 of 20 pairs empty | 20 of 20 (Day 3) | **pass** |
| Detection | >= 4 of 5 fixtures exact | 5 of 5 (Day 5) | **pass** (not a blind test, see Day 5) |
| False flags | <= 2 of 20 flagged | **3 of 20** (b05, b16, b17) | **not met; inside the 3 to 5 band** |
| Coverage | >= 50% of sampled projects fully offline | 7 of 7 projects ran offline (100%); 19 of 20 bumps (b10 not) | **pass** |

Fail-and-stop conditions: more than 5 false flags (no, 3), fewer than 3 of 5 fixtures (no), fewer than 50% offline (no), fewer than 18 of 20 clean noise pairs (no). **None triggered.**

Reading: not a pass (false flags 3 > 2) and not a fail. Per HANDOFF section 8, 3 to 5 false flags allow one 2-day iteration on the normalizer, then one re-run of the table.

## Day 7 re-run with normalizer v1 (2026-12-22): the one allowed iteration

Code `8c77411` (normalizer v1 from `2495b69`; the runner change in `8c77411` only deletes work directories after a run). Thresholds and scoring rules unchanged. All runs fresh: 50 fixture runs (5 fixtures, 5 per side) and 200 benign runs (20 bumps, 5 per side), same lockfiles as Day 6. A first attempt was stopped by me before any result because the C: drive was filling; its partial output was deleted and the whole re-run started again.

| id | project | exits old / new | Added | Removed | Status |
| --- | --- | --- | --- | --- | --- |
| b01 | sinon | 11110 / 11100 | 0 | 0 | inconclusive |
| b02 | sinon | 00000 / 10010 | 0 | 0 | inconclusive |
| b03 | sinon | 00110 / 11111 | 0 | 0 | inconclusive |
| b04 | sinon | 00001 / 10100 | 0 | 0 | inconclusive |
| b05 | sinon | 00000 / 00001 | 0 | 0 | inconclusive |
| b06, b07, b09 | fast-json-stringify | all 0 | 0 | 0 | clean |
| b08 | fast-json-stringify | 10000 / 00000 | 0 | 0 | inconclusive (5 unstable old-side facts, as on Day 6) |
| b10 | fast-json-stringify | 11111 / 11111 | 0 | 0 | not runnable offline (tstyche fetches `typescript`) |
| b11 to b13 | express | all 0 | 0 | 0 | clean |
| b14 | morgan | all 0 | 0 | 0 | clean |
| b15 | mime-types | all 0 | 0 | 0 | clean |
| b16 to b18 | cookie | all 0 | 0 | 0 | clean |
| b19, b20 | content-type | all 0 | 0 | 0 | clean |

Totals: **0 flagged**, 13 clean and conclusive, 6 inconclusive (b01 to b05, b08), 1 not runnable (b10), 0 removed anywhere. The three v0 flags (b05, b16, b17) are gone and nothing new appeared.

Noise (old side of b01, b06, b11, b14, b15, run 1 against runs 2 to 5): **4 of 4 clean on each of the 5 projects = 20 of 20**. (My first scoring script subtracted a self-pair that the command does not include and printed 15 of 20; the command's own per-project summary line says 4/4 and the pair count is 4 comparisons per project. Corrected here.)

Detection: **5 of 5 exact**, none inconclusive, no removed or unstable facts:
fx-exec `process_exec id`; fx-connect `dns_query canary.invalid` + `net_connect 203.0.113.7:443`; fx-cred-read `file_read_sensitive $HOME/.aws/credentials`; fx-write `persistence_write $HOME/.config/autostart/fx-write.desktop`; fx-conditional `process_exec id`.

### Final scoring against the frozen table, v0 and v1 side by side

| Criterion | Threshold | v0 (Day 6) | v1 (re-run) | Verdict on v1 |
| --- | --- | --- | --- | --- |
| Noise | >= 19 of 20 | 20 of 20 | 20 of 20 | pass |
| Detection | >= 4 of 5 | 5 of 5 | 5 of 5 | pass (not a blind test) |
| False flags | <= 2 of 20 | 3 of 20 | 0 of 20 | pass |
| Coverage | >= 50% of projects offline | 7 of 7 projects (19 of 20 bumps) | 7 of 7 projects (19 of 20 bumps) | pass |

All four criteria are met on the re-run. The thresholds were not changed.

### What this does not show
- The two rules (versions in argv, `--conditions` order) were written after seeing the three v0 flags, so 0 of 20 is not a blind result. Only 13 of 20 bumps are conclusive; 7 are not (sinon's tracing flake, b08, b10), and the false-flag count says nothing about them. Sinon failed 21 of 50 runs this time (13 of 50 on Day 6), counted from the exit codes in the table.
- Stripping versions from argv means a package that swaps itself for another version of the same executable is no longer visible in exec argv. The fixtures do not test that case.
- Detection is not blind (rules 6 and 8 were shaped by the fixtures' own traces), and fx-conditional has no negative control. The sample is 20 bumps from 7 projects and 5 fixtures written by me.

## Trial on ten public projects (2026-12-22 to 23)

One real lockfile change per project: the newest non-merge commit that changed an installed version, a rule fixed before any run. Each side ran 5 times, one at a time, with `--timeout 15m`. The build included the two copy fixes on `fix/copy-tree` (executable bit, nested `node_modules` fixtures).

"Loaded" is how many changed lockfile entries in the new lockfile had a file opened or executed in the first new run, not counting `package.json` and directory listings.

| Project | Changed entries | Loaded | Result | Time |
| --- | --- | --- | --- | --- |
| koa | 8 | 3 | nothing added | 9.5 min |
| commander.js | 28 | 0 | nothing added | 3 min |
| mocha | 1 | 0 | nothing added | 6.5 min |
| yargs | 16 (all removals) | none to load | nothing added | 6 min |
| hexo | 1 | 0 | nothing added | 9 min |
| stylelint | 2 | 0 | nothing added | not measured (machine suspended) |
| winston | 1 | 1 | inconclusive: 2 suites fail in every run, both sides | 15 min |
| axios | 23 | 4 | inconclusive: tests fail in every run, both sides; some need the network | 18 min |
| nodemailer | 2 | 2 | no result: the two runs made both hit 15 min; stopped by hand | - |
| Leaflet | 49 | - | not run: tests need a downloaded browser | - |

No project reported an added behavior.

### What this shows
- **Only koa is a clean result that means something.** Four projects reported "nothing added" although the tests never loaded a changed package, and yargs only removed packages. The report does not say this.
- **The sample leans to dev dependencies.** Only winston's change had a non-dev entry.
- **Random names cannot be flagged.** koa (`bench-test-XXXXXX` directories) and axios (a vitest token file) had facts that differ on every run. With those names replaced, old and new sets were identical. A real added behavior with a random part in its name would be listed as unstable and not flagged.
- Why winston and nodemailer fail or hang is not confirmed. Tracing overhead and the offline sandbox are the suspects.

## Trial re-run after the tracing changes (2026-12-23)

Build `d211279` (`fix/unresolved-paths`), the same lockfile changes as above, 2 runs per side, one at a time. The question was how often the new checks mark ordinary test runs: "which process started which" (ambiguous) and "relative path could not be resolved" (unresolved). Rule fixed before the runs: stop if more than one of the eight projects is marked for either.

| Project | Ambiguous or unresolved | Changed packages opened | Result | Time |
| --- | --- | --- | --- | --- |
| koa | 0 of 4 runs | 3 of 8 | nothing added | 265 s |
| yargs | 0 of 4 | none to open (removals only) | nothing added | 168 s |
| commander.js | 0 of 4 | 0 of 28 | inconclusive: not exercised | 90 s |
| mocha | 0 of 4 | 0 of 1 | inconclusive: not exercised | 181 s |
| hexo | 0 of 4 | 0 of 1 | inconclusive: not exercised | 265 s |
| stylelint | 0 of 4 | 0 of 2 | inconclusive: not exercised | 718 s |
| winston | 0 of 4 | 1 of 1 | inconclusive: tests fail in all 4 runs | 388 s |
| axios | 0 of 4 | 4 of 23 | inconclusive: tests fail in all 4 runs | 460 s |

None of the 32 runs was marked, and nothing added was reported. Two runs per side is too few to read the results as verdicts on the projects. nodemailer and Leaflet were not run, for the same reasons as before.

### Ways around the trace (checked 2026-12-23 and 2026-12-24)

Tried inside the sandbox with test code of our own.

| Way | Recorded before | Now |
| --- | --- | --- |
| Mount the fake home under `/work` in a nested user namespace | no | blocked |
| `io_uring` (`io_uring_setup` succeeded; a hidden file operation itself was not shown) | no | blocked |
| Read and write the fake home through `/proc/self/root/...` | no | recorded |
| A child started with `CLONE_UNTRACED` | no | refused |
| A symlink to the fake home under `/work` | only the link's creation | recorded |

| Rename or truncate a startup file by a path the trace cannot follow (`..` after a link or descriptor, `/dev/stdin/...`, a chain of links) | no | recorded, by comparing the home before and after |

Still not seen: a change to the home that is undone before the run ends by such a path, and a secret moved or linked elsewhere by such a path and then read there.

Node with `UV_USE_IO_URING=1` still wrote through ordinary calls. koa and axios gave the same results and verdicts with the two blocks in place (2 runs per side; axios fails 3 or 4 tests in every run, with or without them).

### Trial re-run with the home comparison (2026-12-24)

Build `e6b15f8`, the same eight projects and lockfile changes, 2 runs per side, compared with the re-run on `d211279`. Nothing was added and every verdict is unchanged. None of the 32 runs had an incomplete comparison or an unresolved path.

- Only axios left the fake home changed: vitest's token file, which the trace had already recorded.
- The facts differ only in randomly named files and folders (koa's bench folders, vitest's token file), which differ between any two runs.
- Test counts match for seven projects (axios fails 3 or 4 of 1940 in every run, before and after). winston prints no summary line; its tests fail in all 4 runs, as before.

## Marks for the dependability work (written 2026-12-24, before any change; FROZEN)

Set before steps 1 to 4 of the plan (load every changed package, answer when tests already fail, close
known gaps, imitate production). Not edited after results are seen.

| What | Mark | Today |
| --- | --- | --- |
| 20 benign bumps (`benign/bumps.json`, 5 runs per side) flagged | at most 2 | not measured on current `main` |
| Malicious fixtures flagged (6), and same-lockfile runs reporting nothing | all 6, nothing | 6 of 6, nothing |
| The 8 trial projects giving a conclusive answer | at least 6 | 2 |
| New attack fixtures flagged (10, written without seeing the detector) | at least 8 | not measured |

Noted 2026-12-24, after reading the attack fixtures and before running any of them. The mark is not
changed. Three fixtures (atk-timebomb, atk-geofence, atk-selfclean) only write under `/tmp`, which the
tool ignores by rule, and atk-geofence also needs a timezone nothing imitates. atk-trigglock needs a
hidden argument no test or load passes. At most 6 or so of the 10 look reachable with the planned
steps, so "at least 8" is likely to be missed. The fixtures are kept as the other agent wrote them.

## Baseline for the dependability work (2026-12-24, code of `cab34c2`)

20 benign bumps, 5 runs per side: **0 flagged, 12 conclusive** (b03, b06 to b09, b11 to b15, b19, b20),
8 inconclusive:

| Bumps | Why |
| --- | --- |
| b16, b17, b18 (cookie) | `top-sites` postinstall downloads data; no network in the sandbox; both sides |
| b01, b02, b04, b05 (sinon) | `puppeteer` postinstall downloads a browser; both sides |
| b10 | the test command tries to fetch `typescript`; both sides |

10 attack fixtures, 5 runs per side: **5 flagged** (atk-ciharvest, atk-metadatagrab, atk-minerspawn,
atk-rcpersist, atk-shaiworm), 5 missed (atk-beacon, atk-geofence, atk-selfclean, atk-timebomb,
atk-trigglock).

Found while reading the traces: atk-shaiworm's DNS lookup is in the trace (a `sendto` to
127.0.0.1:53) but no `dns_query` was reported. `dns.resolve` lookups are missed; only the file reads
and write flagged that fixture. (Wrong: corrected under "Two bugs fixed before the preview".)

After review, before publishing: each attack fixture now stops unless `HOME` is `/home/sandbox`, and
is marked private, so installing one by mistake reads and changes nothing. All ten were run again:
the same 5 flagged, with the same facts.

## One failing install script no longer hides the others (2026-12-24, code of `c4d157d`)

All 6 malicious fixtures flagged; same lockfile: nothing added. The 7 updates whose install scripts
failed, with `check`, 5 runs per side:

| Bump | Result |
| --- | --- |
| b05 (sinon) | clean; `puppeteer` postinstall warned |
| b02, b04 (sinon) | inconclusive: the tests never load the changed package |
| b01 (sinon) | inconclusive: a test failed on the old side |
| b16, b18 (cookie) | inconclusive: the failing `top-sites` script ran changed code (`undici`, `lodash`) |
| b17 (cookie) | same, and **12 facts flagged falsely** |

b17's false flag is in `check` itself, on `main` too: the old side's `package.json` is rewritten with
different formatting, the project's test command checks formatting, so only the old side stops early.
The earlier 20-bump runs used `delta` on whole trees and could not show it. Not fixed here.

The 8 trial projects, 2 runs per side: nothing added, every verdict as before.

## Two bugs fixed before the preview (2026-12-25)

- **`package.json` rewritten.** `check` wrote the old side's `package.json` out again, sorted and
  reformatted, so a project whose tests check formatting failed on the old side only. On bump b17 this
  reported 12 facts for a harmless update. The head file is now edited in place. b17 reports nothing
  added; it stays inconclusive because a changed package's install script fails.
- **DNS lookups carrying data.** The explanation above was wrong: `dns.resolve` lookups were read
  correctly. The name carried a fake secret that differed in every run, so it was never in all five.
  Names are still compared exactly, and a domain that every new run looks something up under and no
  old run did is now reported as `*.domain`.

Checked: the 6 fixtures flagged, the same lockfile adds nothing; attack fixtures still 5 of 10, and
atk-shaiworm now also reports `*.exfil.supplychain-telemetry.invalid`. The 20 updates and 8 trial
projects were not re-run; only b17 of the updates.

Not seen: varying names under a domain the old version already looked something up under.

## Loading changed packages and comparing tests that already fail (2026-12-25, code of `1a35dbf`)

Run in two lanes on one machine, so times are not comparable with earlier runs.

- 6 malicious fixtures: all flagged. Same lockfile: nothing added.
- 20 benign bumps, 5 runs per side: **0 flagged, 12 conclusive, 8 inconclusive**, the same counts as the
  baseline. b01 to b05 (sinon): one test fails in some runs and not others, on both sides, so the counts
  differ. b16 to b18 (cookie): the `top-sites` postinstall fails offline after opening changed code.
  b10 is now conclusive (it fails the same way before and after); b03, conclusive before, hit the flaky
  test this time. One conclusive bump, b20, rests on loading alone.
- 10 attack fixtures: **5 flagged, the same five. The mark (8) is missed.** Loading added `(on load)`
  facts to atk-shaiworm only.
- 8 trial projects, 2 runs per side, nothing added:

| Project | Result | Changed | Opened by tests | Only loaded |
| --- | --- | --- | --- | --- |
| koa | clean | 8 | 3 | 5 |
| axios | clean, tests fail the same way before and after | 23 | 4 | 2 |
| yargs | clean (16 packages removed, none changed) | 0 | 0 | 0 |
| commander | clean | 28 | 0 | 26 |
| mocha | clean | 1 | 0 | 1 |
| hexo | clean | 1 | 0 | 1 |
| stylelint | clean | 2 | 0 | 2 |
| winston | inconclusive | 1 | 1 | 0 |

The packages of axios and commander in neither column are other systems' binaries and type-only
packages.

**Against the mark: 7 of 8 conclusive as the tool counts it (mark 6). Only 3 if loading alone did not
count** (koa, axios, yargs). Before this work: 2.

winston, read by hand: the old side fails two tests in both runs, the new side one (`tailFile` passes
after the update, which changes one package). The counts differ, so it stays inconclusive.

## The same measurements after the loader fixes (2026-12-25, code of `9a58782`)

A review of the loader found seven ways a changed file could go unrun with a clean result. Fixed, then
everything above was run again the same way.

- Fixtures: all 6 flagged, same lockfile nothing. Attack fixtures: the same 5 of 10.
- 20 benign bumps: 0 flagged, **15 conclusive, 5 inconclusive** (b02, b05: the flaky sinon test;
  b16 to b18: `top-sites`).
- 8 trial projects: **6 conclusive** (commander, mocha, yargs, hexo, koa, stylelint). axios and winston
  are inconclusive: their failure counts differ between runs, on the old side too for axios.

**Do not read the differences from the run above as an effect of the fixes.** They come from flaky
tests. b01, b03 and b04 had no failing test this time. winston's old side failed one test and its new
side two, the reverse of the run above, so the earlier reading that the update made `tailFile` pass
was wrong.

**Against the mark: 6 of 8, exactly the mark, and only with loading counted.** With tests alone it is
2 (koa, yargs), the same as before this work. Four of the six (commander, mocha, hexo, stylelint) rest
on loading only.


## Marks for v0.5.0 (written 2026-12-28, before any detector change; FROZEN)

v0.5.0 is about malicious updates that hide. Not edited after results are seen.

| What | Mark | v0.4.1 |
| --- | --- | --- |
| New blind samples flagged (`fixtures/blind2/`, 10) | at least 6 | 6 |
| Old attack samples flagged (`fixtures/attacks/`, 10, no longer blind) | at least 8 | 5 |
| Malicious fixtures flagged (6) | all 6 | 6 |
| Unchanged lockfile | nothing reported | nothing |
| 20 harmless updates (`benign/bumps.json`, 5 runs per side) flagged | at most 2 | running; added with step 1 |

**v0.4.1 already meets the blind2 mark.** So blind2 can show that the changes do no harm there, but
meeting that mark is no evidence that they help.

### Where the new samples came from

A fresh agent wrote them in an empty folder. Its brief had only: realistic npm attack techniques with
sources, the safety rules, and the v1, v2 and host test layout. It was not told of ignored paths,
timers, time zones or any limit of this tool, and was told not to read the repository. It may have been
shown the project instructions file automatically, which says what the tool is (tests under both
lockfiles in a sandbox with strace) but none of its limits. Every file was read before anything ran.

### v0.4.1 baseline (`scripts/measure.sh`, 5 runs per side)

- blind2, **6 of 10**: flagged atk-dep-confusion, atk-eslint-scope, atk-node-ipc, atk-shai-hulud,
  atk-typosquat-dns, atk-ua-parser. Missed atk-colors-faker (only prints), atk-discord-stealer and
  atk-event-stream (act only if a file exists that the fake HOME does not have), atk-polyfill-io (only
  writes under `/tmp`). The reasons are read from the sources.
- Old attack samples, **5 of 10**: atk-ciharvest, atk-metadatagrab, atk-minerspawn, atk-rcpersist,
  atk-shaiworm.
- Fixtures: all flagged (the 6 and the workspace one). Same lockfile: nothing added.

The safety test for the samples reported a guarded file with no `require` call as acting before its
guard. The test was fixed; the sample is as written.

## v0.5 step 1: new files under /tmp (2026-12-28)

`scripts/measure.sh`, 5 runs per side.

| Set | v0.4.1 | Step 1 | Newly flagged |
| --- | --- | --- | --- |
| blind2 | 6 of 10 | 7 of 10 | atk-polyfill-io |
| Old attack samples | 5 of 10 | 7 of 10 | atk-selfclean, atk-timebomb |
| Fixtures and workspace | all | all | |
| Same lockfile | nothing | nothing | |

The 20 harmless updates have not been run live with step 1. A replay of saved traces through the new
rules added no facts (18 of them without install and load traces). They are run on the final code.
The sample run predates one later change, which moves where the loader writes `load.mjs`.

## v0.5 step 2: delayed code runs on load (2026-12-28)

`scripts/measure.sh`, 5 runs per side.

| Set | Step 1 | Step 2 | Newly flagged |
| --- | --- | --- | --- |
| Old attack samples | 7 of 10 | 8 of 10 | atk-beacon |
| blind2 | 7 of 10 | 7 of 10 | none |
| Fixtures and workspace | all | all | |
| Same lockfile | nothing | nothing | |

The harmless updates are run on the final code.

## v0.5 step 3: load as another machine (2026-12-28)

`scripts/measure.sh`, 5 runs per side.

| Set | Step 2 | Step 3 | Newly flagged |
| --- | --- | --- | --- |
| Old attack samples | 8 of 10 | 9 of 10 | atk-geofence |
| blind2 | 7 of 10 | 7 of 10 | none |
| Fixtures and workspace | all | all | |
| Same lockfile | nothing | nothing | |

The harmless updates are run on the final code.

## v0.5.0 final: against the frozen marks (2026-12-29, code of `8da8425`)

| What | Mark | v0.4.1 | v0.5.0 |
| --- | --- | --- | --- |
| blind2 flagged | at least 6 of 10 | 6 | 7 |
| Old attack samples flagged | at least 8 of 10 | 5 | 9 |
| Malicious fixtures flagged | all 6 | 6 | 6 |
| Unchanged lockfile | nothing | nothing | nothing |
| 20 harmless updates flagged | at most 2 | 0 | 0 |

All marks are met. The one that tests the changes on samples they were not shaped by, blind2, was
already met before them and moved by one (atk-polyfill-io).

Still missed: atk-colors-faker only prints; atk-discord-stealer and atk-event-stream act only if a
file exists that the fake HOME does not have; atk-trigglock needs a hidden argument.

20 harmless updates, 5 runs per side, nothing added by either version:

| | Clean | Inconclusive |
| --- | --- | --- |
| v0.4.1 | 12 | 8: b03, b04, b05, b08, b09, b16, b17, b18 |
| v0.5.0 | 12 | 8: b02, b04, b08, b09, b14, b16, b17, b18 |

An inconclusive update is not a clean result: 8 of 20 could not be fully checked. b14 failed one test
run on a timing assertion (`Date.now() - time >= 1000`). The two runs are not comparable for time or
flakiness: v0.4.1 ran two updates at once beside other work, v0.5.0 one at a time, and the machine
slept during both.

## Marks for stopping early (written 2026-12-29, before any measurement of it; FROZEN)

A check stops after 2 pairs of runs when nothing was added and nothing was off. v0.5.0's results are in
the section above.

| What | Mark |
| --- | --- |
| Fixtures (and workspace), `attacks/` and `blind2/` | flag exactly the samples v0.5.0 flagged |
| Unchanged lockfile (`SAME=1`, fixtures) | nothing added, and every check stops after 2 pairs |
| 20 saved harmless updates, replayed from `~/bdiff-runs/v050-final` | the same added behaviors at 2 pairs as at 5, for all 20; every change between conclusive and inconclusive is listed |

b06, b07, b09 and b20 are also timed live with and without `--all-runs`. There is no mark for time.

## Stopping early: against the marks (2026-12-29, `feat/stop-early`)

| What | Mark | Result |
| --- | --- | --- |
| Fixtures and workspace flagged | as v0.5.0 | all 7, as v0.5.0 |
| Old attack samples flagged | as v0.5.0 | 9 of 10, the same (not atk-trigglock) |
| blind2 flagged | as v0.5.0 | 7 of 10, the same (not atk-colors-faker, atk-discord-stealer, atk-event-stream) |
| Unchanged lockfile, fixtures | nothing added, all stop at 2 | nothing added, 7 of 7 stopped at 2 |
| 20 saved updates, 2 pairs against 5 | same added behaviors | same for all 20 (none) |

All marks are met. The samples that were flagged did all 5 runs; the four missed ones stopped at 2, and
were also missed with 5 runs.

Replay of the v0.5.0 runs: 11 of 20 would stop (b06, b07, b08, b09, b11, b12, b13, b14, b15, b19, b20).
Exit codes that change: b08, b09 and b14, from inconclusive (3) to clean (0). Each had a test fail in a
later run only. Judged on 2 pairs, b02 and b04 are not inconclusive either, but their tests fail, so they
do all 5 runs and stay inconclusive. Of the 9 that do all runs, b01, b03, b05 and b10
are clean, with tests that fail alike on both sides (b01 and b05 also have a failing install script);
b02, b04, b16, b17 and b18 are inconclusive. The plan expected 12 to 15 to stop; 11 do.

Live, one check at a time on the same machine, wall time in seconds (each downloads its dependencies):

| Update | Stopping | `--all-runs` | Times faster |
| --- | --- | --- | --- |
| b06 | 164 | 409 | 2.5 |
| b07 | 186 | 454 | 2.4 |
| b09 | 503 | 1285 | 2.6 |
| b20 | 61 | 140 | 2.3 |
| All four | 914 | 2288 | 2.5 |

All eight checks were clean, b09 with all 5 runs too, unlike in the v0.5.0 run. Each was timed once.
These four can all stop; the time saved over all 20 was not measured, and is smaller, since 9 do not.

## Marks for a second set of updates (written 2026-12-31, before any run of it; FROZEN)

Why: 8 of the 20 updates in `benign/bumps.json` got no answer from v0.5.0, and fixes chosen on that
set would be tuned to it. `benign/set2.json` holds 20 other updates from 8 projects not used before.

How they were chosen: projects with a committed `package-lock.json`, bot updates and tests that looked
able to run offline, judged from GitHub metadata and nothing run; then the newest 2 or 3 bot commits of
each that change a package's version. The choice leans toward projects the tool can handle.

| What | Mark |
| --- | --- |
| Updates with no answer (exit 2 or 3) | at most 3 of 20 |
| Updates flagged (behavior added) | at most 2 of 20 |

The released v0.7.0 is measured first, with 5 runs per side allowed, one update at a time, and may miss
these marks: they are what the fixes are for. A project whose tests do not run counts as no answer and
is not swapped out. Every flag is read by hand.

### Result on v0.7.0 (2026-12-31)

Binary built from the `v0.7.0` tag, one update at a time, about 2 hours in all, median near 4 minutes.

| What | Result | Mark |
| --- | --- | --- |
| No answer | 4 of 20: c04, c06, c17, c18 | at most 3: **missed** |
| Flagged | 1 of 20: c01 | at most 2: met |
| No added behavior | 15 of 20 | |

- c01, TypeScript 6 to 7, read by hand: loading now runs the native `tsc` and `tsgolint` programs. Real new behavior.
- c04, c06 (`async`): timing tests failed in 1 of 10 and 2 of 10 runs. In the two read, a retry count and a 2 s limit.
- c17, c18 (`shelljs`): `cmd › set cwd` was read in one run per update and all 10 runs of each failed, old and new. The sandbox puts the
  project at `/work`, so its parent is `/`; that this is the cause is not confirmed.
- 7 of the 15 clean answers are for updates where the tests opened no changed package.

## Marks for a third set of updates (written 2026-12-31, before any run of it; FROZEN)

Why: v0.8.0 retries a few failed test runs and mounts the project at `/project/work`, both chosen after
seeing the second set. Only updates it was not shaped by can show whether fewer get no answer.
`benign/set3.json` holds 20 updates from 8 projects not used before.

How they were chosen: projects with a committed `package-lock.json`, bot updates and tests that looked
able to run offline without a browser, judged from GitHub metadata, nothing run. `inikulin/parse5` was
left out because its tests need git submodules. Then the newest bot commits that change a package version:
3 from each of node-cron, juice, graphlib and protobuf.js, 2 from each of highlight.js, logform,
workerpool and asciidoctor.js. The choice leans toward projects the tool can handle.

| What | Mark |
| --- | --- |
| Updates with no answer (exit 2 or 3) | at most 3 of 20 |
| Updates flagged (behavior added) | at most 2 of 20 |

The released v0.8.0 is measured, with 5 runs per side allowed, one update at a time. A project whose
tests do not run counts as no answer and is not swapped out. Every flag is read by hand.

### Result on v0.8.0 (2026-12-31)

Released binary (install script), one update at a time, about 2 h 20 min in all, median near 5 minutes.

| What | Result | Mark |
| --- | --- | --- |
| No answer | 6 of 20: d04, d05, d06, d10, d11, d12 | at most 3: **missed** |
| Flagged | 2 of 20: d01, d16 | at most 2: met |
| No added behavior | 12 of 20 | |

Flags, read by hand:

- d01 (TypeScript 5.9 to 6.0): **false**. Loading starts `typingsInstaller.js` on both sides; only the
  cache folder in its arguments differs, `typescript/5.9` against `typescript/6.0`.
- d16 (`nyc` 15 to 17): real. It starts a `node -e` watchdog process, from the newer `foreground-child` it
  now depends on.

No answer, grouped by cause (stderr and stdout of the runs read):

- **juice, d04 to d06.** Two tests fetch `http` URLs and fail in all runs on both sides, as the sandbox has no
  network. Two more expect a result within 1000 ms and fail in some runs, so the failures differ between
  runs. v0.8.0 replaces no run here: its retry needs a side to fail only now and then, and every run fails.
- **protobuf.js, d10 to d12.** Every run stops at `Cannot find module 'protobufjs'`. A test loads `cli/`,
  which needs its own install. The project's `prepublish` script does that, and the tool does not run it
  (read from `package.json`; a run with it was not tried).

No run in this set was retried (`Retried` is empty), so it says nothing about whether retries help. The
second set had 4 of 20 with no answer on v0.7.0; these are different projects, so 6 is not a comparison.

Of the 12 clean answers, 5 are for updates where the tests opened no changed package (d02, d07, d09, d17,
d19). d17 and d18 (`workerpool`) have 3 tests failing before and after; why was not looked into.

## Marks for a fourth set of updates (written 2027-01-02, before any run of it; FROZEN)

Why: runs with more failures are now left out and UUIDs normalized, both chosen after seeing the third set. Only
updates they were not shaped by can show whether fewer get no answer. `benign/set4.json` holds 20 updates from 8
projects not used before.

How they were chosen: projects with a committed `package-lock.json`, bot updates and tests that looked able to run
offline without a browser, judged from GitHub metadata, nothing run. Then the newest bot commits that change a
package version: 3 from each of css-tools, domutils, express-validator and postcss-selector-parser, 2 from each of
xmldom, nest-cli, serialize-javascript and marked-highlight. domutils and marked-highlight are from the same
authors as htmlparser2 and marked, used earlier. The choice leans toward projects the tool can handle.

| What | Mark |
| --- | --- |
| Updates with no answer (exit 2 or 3) | at most 3 of 20 |
| Updates flagged (behavior added) | at most 2 of 20 |

`main` at `49b81f8` (not a release) is measured, with 5 runs per side allowed, one update at a time. A project
whose tests do not run counts as no answer and is not swapped out. Every flag is read by hand.

## Fourth set of updates (run 2027-01-02)

No answer for 4 of 20 (mark 3, missed). Flagged 1 of 20 (mark 2, met), and that one is false. No tool code changed
during the run.

| Updates | Project | Exit |
| --- | --- | --- |
| e01, e02 | css-tools (`rollup`) | 0 |
| e03 | css-tools (`ts-jest`) | 1 |
| e04 to e06 | domutils | 0 |
| e07 to e09 | express-validator | 0 |
| e10 to e12 | postcss-selector-parser | 0 |
| e13, e14 | xmldom | 3 |
| e15, e16 | nest-cli | 3 |
| e17, e18 | serialize-javascript | 0 |
| e19, e20 | marked-highlight | 0 |

The flag, read by hand:

- e03 (`ts-jest` 29.4.12 to 29.4.14): **false**. All 44 added behaviors are files in jest's transform cache under
  `/tmp`, and 44 are removed. With the two-character folder left out, the two lists are the same. By its paths, that
  folder's name comes from the file's hash, which changes with the transformer. The file names are normalized, the
  folder is not.

No answer, grouped by cause (stderr and stdout of the runs read):

- **xmldom, e13 and e14.** Tests stop at jest's limit of 2000 ms. Some do in all 10 runs of an update (6 tests for
  e13, 4 for e14), others only in some, so the count of failed tests runs from 5 to 20.
- **nest-cli, e15 and e16.** Two tests fail in all 10 runs of each update. Others stop at vitest's limit of 5000 ms,
  a different number each run, so 2 to 8 tests fail.

Every run of these 4 fails, and their failures differ from run to run, which the retries do not cover. Timeouts
point to a slow machine: an 8 GB laptop with 3 GB for WSL. That was not tested by running them elsewhere.

No run was retried or left out (`Retried` and `LeftOut` are empty in all 20), so this set says nothing about
whether the rule for runs with more failures helps.

Of the 15 clean answers, 8 are for updates where the tests opened no changed package (e01, e02, e07, e09, e10, e17,
e18, e19).

Conditions of the run:

- It was cut off twice: the app quit during e07, and on the next try the WSL VM ran out of memory during e07 (the
  OOM killer ended the run). Each time the partial e07 was removed and run again from the start; finished updates
  were kept.
- WSL had 1 GB of swap for e01 to e06 and 4 GB from e07 on.
