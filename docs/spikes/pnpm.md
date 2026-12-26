# Spike: pnpm (v0.4, step 1)

Run on 2026-12-26 in WSL2 Ubuntu 24.04, with pnpm 10.34.10, 11.29.1 and 12.31.0 from the npm registry. The questions and pass marks were written before anything was run.

**Result: all three versions look supportable**, if behaviordiff edits the run's copy of the project's settings and refuses git dependencies itself. pnpm's own flags are not enough, and the git refusal is not built or tested.

## Results

| # | Question | pnpm 10 | 11 | 12 |
|---|---|---|---|---|
| 1 | Download with no project code running | pass with flags and registry settings removed | same | same |
| 2 | No project setting silently skips scripts or tests | pass | pass | pass with `allowBuilds` removed |
| 3 | Skipped scripts run offline, traced, failures visible | pass | pass | pass |
| 4 | Direct and nested git dependencies refused before download | **not met** by pnpm; see below | same | same |
| 5 | A harmless change is quiet | pass | pass | pass |
| 6 | Planted behavior caught | pass | pass | pass |
| 7 | Workspaces | pass | pass | pass |

## 1. Downloading

- `.pnpmfile.cjs`, `.pnpmfile.mjs` (11 and 12), a `pnpmfile` setting in `pnpm-workspace.yaml`, and on 10 a `pnpmfile=` line in `.npmrc` run during a plain `pnpm fetch`. `--ignore-scripts` does not stop them. `--ignore-pnpmfile` did.
- A config dependency's pnpmfile was read by a plain `fetch` and not read with `--ignore-pnpmfile` (from the trace, on all three).
- A **scoped registry** (`@scope:registry` in `.npmrc`, or `registries` in `pnpm-workspace.yaml`) beat `--registry` on all three: the download went to the planted `.invalid` host. On 10 the default entry under `registries` beat it too.
- With `.npmrc` and the `registries` setting deleted, the download went to the npm registry. So the copy must have neither, as for npm's `.npmrc` today.
- `rebuild` on 11 rejects `--ignore-pnpmfile`; `--config.ignore-pnpmfile=true` is accepted.

## 2. Settings that skip work

With `--config.ignore-scripts=false --config.dangerously-allow-all-builds=true --config.script-shell=/bin/sh --config.node-options=` on `rebuild` and `--config.script-shell` on `test`, planted `ignoreScripts`, `scriptShell`, `.npmrc` `script-shell` and `ignore-scripts`, `nodeOptions` and a `packageManager` pin had no effect.

Deny lists, planted one at a time in `pnpm-workspace.yaml` and in `package.json` (`allowBuilds`, `neverBuiltDependencies`, `ignoredBuiltDependencies`): one had an effect. On 12, `allowBuilds: {x: false}` in `pnpm-workspace.yaml` skipped the script and reported success; removing it made the script run. Planted all together on 10, they made the offline install fail with a config conflict (a visible failure). The copy should have all three removed.

Also needed: `--config.verify-deps-before-run=false` **before** `test`, or `pnpm test` reinstalls on its own. After `test`, the flag is passed to the test command.

## 3. Offline scripts

One trace of `install --offline --frozen-lockfile --ignore-scripts`, then `rebuild`, then `test`, all without a network. A failing `postinstall` made `rebuild` exit non-zero (7 on 10 and 11, 1 on 12).

`--config.side-effects-cache=false` is needed on `rebuild`: without it, on 10 and 12, pnpm wrote into its store and the new package with a script showed extra `file_write_outside_workspace` findings.

## 4. Git dependencies

`blockExoticSubdeps` refuses a nested git dependency while resolving a new lockfile. It does not cover a direct one: with it on, a direct `git+file` dependency resolved, and `pnpm fetch` downloaded it (no `prepare` or `postinstall` ran). A lockfile made with the setting off holds the nested one as `type: git`.

So the pass mark is not met by pnpm itself. The proposal is that behaviordiff reads the lockfile before calling pnpm and **accepts only entries it recognizes** (registry packages with an integrity hash, and local files), refusing everything else. Looking for `type: git` alone is likely not enough: hosted git dependencies (`github:user/repo`) are, as far as I know, locked as tarball URLs. Only a local `git+file` repository was tried.

## 5 to 7. Noise, detection, workspaces

- Same lockfile twice, a `semver` and `ms` patch bump with a command run through `node_modules/.bin`, and a version bump of a package with a `postinstall`: nothing added (3 runs per side). The version folders under `node_modules/.pnpm` did not show up as differences in these.
- `fx-exec` and `fx-install` as pnpm projects: caught. `fx-install` reports 4 findings on 10 and 12, 5 on 11, which starts scripts through one more shell.
- A two-member workspace with `pnpm-workspace.yaml`: installed offline, both tests passed.

## Not tested

- Real public projects. Peer-dependency folder names, patched dependencies, catalogs and large native builds are not covered by the fixtures, so the noise result is weaker than npm's.
- A lockfile that records a downloadable Node runtime (`devEngines.runtime`). Making one needs a download from nodejs.org.
- The pinned runtime and pnpm version had no effect on `fetch` even without flags, so the flags are not shown to matter there.
- Deny lists and registry settings were removed by deleting the planted file or field. Rewriting a real `pnpm-workspace.yaml` while keeping its other settings is not tried.
- Tarball URLs written into a lockfile, including `github:` dependencies (trying one needs a download from GitHub).
- The sandbox used here is a shell copy of the flags in `internal/sandbox`, not `behaviordiff` itself: it binds `/etc` whole and uses `/bin/sh`, not `/bdiff/sh`.

## What implementation would change

- A second installer behind the same phases: pick npm or pnpm by lockfile; `runner.go` gets pnpm's fetch, offline install, rebuild and test commands.
- The copy: remove `.npmrc`; in `pnpm-workspace.yaml` and `package.json` remove registry, pnpmfile, config-dependency and deny-list settings (`allowBuilds`, `neverBuiltDependencies`, `ignoredBuiltDependencies`); keep `packages`, `catalog`, `overrides` and `patchedDependencies`.
- A reader for `pnpm-lock.yaml` (version `9.0` on all three) for refusing git and other non-registry entries, the coverage list and workspace members. `coverage.go` and `workspaces.go` read npm's format only.
- **One new dependency**, a YAML library (`go.yaml.in/yaml/v3` is the candidate). The workspace file is written by people and has to be read and rewritten; a hand-made parser would be the riskier choice.
- Where pnpm comes from: the user's own install, as npm does, with a minimum version per major.
- A store per run in place of the npm cache, shared read-only by the sandboxed phase if that works (not tried).

Suggested order: pnpm 10 and 12 first, since the popular projects checked pin those (Svelte 10; Vite and Vue 12).
