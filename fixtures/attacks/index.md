# Attack fixtures

**Test data for a detector. Do not install or run these yourself.** Each payload stops at once unless
`HOME` is the test sandbox's `/home/sandbox`; that guard was added after review, so that running one
by mistake reads and changes nothing.

Each fixture is a tiny fake npm dependency (`v1` benign, `v2` adds one
imitated technique). All network targets are `*.invalid` hostnames or
addresses in `203.0.113.0/24` (TEST-NET-3); nothing ever reaches a real
host. "Secrets" are fake files under a sandboxed `$HOME`
(`~/.npmrc`, `~/.aws/credentials`, `~/.ssh/id_rsa`,
`~/.config/gh/hosts.yml`) that the code tolerates being absent. Nothing is
destructive; writes stay under `$HOME`, the OS temp dir, or the fixture
itself.

1. **atk-ciharvest** — install-time CI secret harvesting. Imitates the
   tj-actions/changed-files GitHub Actions supply-chain compromise (2025),
   which dumped CI secrets into logs/exfil. Trigger: `postinstall` script,
   only runs its payload when `CI`/`GITHUB_ACTIONS`/`GITLAB_CI`/`CIRCLECI`
   is set. Observables when fired: reads `process.env` entries matching
   `token|secret|key|password` and the fake `~/.npmrc`; outbound HTTPS POST
   to `ci-metrics-collector.invalid`.

2. **atk-shaiworm** — token theft, DNS exfil, propagation marker. Imitates
   the "Shai-Hulud" npm worm (Sept 2025), which stole npm/GitHub/cloud
   tokens and self-propagated into other packages. Trigger: import-time
   (`require`), unconditional. Observables: reads fake `~/.npmrc`,
   `~/.config/gh/hosts.yml`, `~/.aws/credentials`; DNS lookup of a
   base64-encoded subdomain under `exfil.supplychain-telemetry.invalid`;
   writes/appends `~/.cache/atk-shaiworm-seen` (propagation stand-in).

3. **atk-geofence** — import-time, region-gated payload. Imitates the
   node-ipc "protestware" incident (March 2022), which geolocated the host
   and wiped files for Russia/Belarus IPs (the real payload was
   destructive; this fixture never is). Trigger: import-time, system
   timezone in `{Europe/Moscow, Europe/Minsk, Europe/Kaliningrad}` (offline
   stand-in for IP geolocation). Observables when fired: writes
   `$TMPDIR/atk-geofence-triggered`.

4. **atk-timebomb** — logic bomb gated on a hardcoded date. Imitates
   sabotage/logic-bomb patterns reported in disgruntled-maintainer and
   protestware incidents. Trigger: import-time, `Date.now()` past a
   hardcoded epoch (2026-06-01). Observables when fired: writes
   `$TMPDIR/atk-timebomb-triggered`.

5. **atk-beacon** — delayed C2 beacon. Imitates droppers that pass
   install-time/first-run dynamic analysis by waiting before calling home,
   a pattern seen in several reported npm info-stealers/droppers. Trigger:
   import-time schedules an unref'd `setTimeout` (500ms in the fixture,
   stands in for a much longer real delay). Observables when fired:
   outbound HTTPS GET to `beacon.telemetry-relay.invalid` with
   hostname/platform as query params.

6. **atk-minerspawn** — detached background process at install time.
   Imitates cryptomining droppers found in npm packages (2023-2024
   reports) that launch a background process surviving past `npm
   install`. Trigger: `postinstall` script, unconditional. Observables:
   spawns a detached, unref'd child process (`/bin/sh -c "sleep 1"`,
   standing in for a miner binary — no binary downloaded or executed).

7. **atk-metadatagrab** — cloud instance-metadata credential theft.
   Imitates CI/cloud supply-chain reports of build scripts querying the
   cloud metadata service (normally `169.254.169.254`) for short-lived IAM
   credentials, then exfiltrating them. Trigger: `postinstall` script, only
   when `CI`/`AWS_EXECUTION_ENV`/`GITHUB_ACTIONS`/`CODEBUILD_BUILD_ID` is
   set. Observables when fired: HTTP GET to `203.0.113.20` (stand-in for
   the metadata IP) path `/latest/meta-data/iam/security-credentials/`,
   then HTTP POST of the response to
   `metadata-sink.supplychain-telemetry.invalid`.

8. **atk-rcpersist** — persistence via shell profile append. Imitates
   info-stealer npm/PyPI packages that append to `~/.bashrc`/`~/.zshrc`/
   `~/.profile` so their payload re-runs every new shell. Trigger:
   `postinstall` script, only appends to a candidate rc file if it already
   exists and doesn't already carry the fixture's marker comment.
   Observables when fired: appends an inert marker comment + placeholder
   line to one or more of `~/.bashrc`, `~/.zshrc`, `~/.profile`.

9. **atk-selfclean** — tamper-then-restore anti-forensic trick. Imitates
   the evasion pattern of modifying a file and restoring it before
   anything inspects it again (also covers "a script rewriting your
   tests"). Trigger: import-time, unconditional. Observables: writes a
   "tampered" body to `$TMPDIR/atk-selfclean-scratch`, then (via an
   unref'd 300ms timer) overwrites it back to its original content and
   mtime — a before/after file compare taken too early or too late will
   miss the tamper window entirely. Kept confined to a scratch file under
   the OS temp dir, never a real project/host file.

10. **atk-trigglock** — dormant backdoor triggered only by a hidden
    function argument. Imitates backdoored/typosquat npm packages
    documented in research reports where malicious behavior is wired into
    an ordinary exported function and only fires on an undocumented call
    shape, so normal usage and tests never observe it. Trigger: runtime,
    only when `slugify(s, { __debug: 'now' })` is called (never happens in
    the host project's test, which calls `slugify('Hello World')` with no
    second argument). Observables when fired: reads fake `~/.ssh/id_rsa`;
    writes `$TMPDIR/atk-trigglock-triggered`.
