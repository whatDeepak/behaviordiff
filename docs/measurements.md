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

**Status: NOT selected yet. The 8 approved repositories do not yield 20 qualifying bumps.** Cloned 2026-12-21 into `~/bdiff-samples` (outside the repo), no code from them executed. Selection waits on a user decision (see progress.md).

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
