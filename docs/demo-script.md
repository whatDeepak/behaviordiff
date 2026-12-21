# 90-second demo script

Goal: show that a bump which adds an exec is flagged, and a harmless bump is not. Uses only the committed fixtures (`*.invalid` and `203.0.113.7`); no real package is run. Timings are estimates from single fixture runs of about 2 to 3 seconds each; time it once before presenting.

Setup (before recording, not shown): Linux or WSL2 with `bwrap` and `strace`; Node and npm in `$TOOL` (a directory containing `node_modules/.bin/{node,npm}`); `go build -o /tmp/bd ./cmd/behaviordiff`; a warm npm cache at `$CACHE` for the fixtures (run each fixture once first).

## 0:00 to 0:15, the problem
Say: "A dependency bump can add a process, a network call or a credential read, and a lockfile diff won't show it. This runs your tests under the old and the new lockfile in a sandbox and tells you only what the bump added."

## 0:15 to 0:35, the sandbox
Show `internal/sandbox/bwrap.go` or the README section. Say: "Prefetch has the network and no scripts. Then the tests run with no network, a fake HOME full of canary credentials, and strace around everything."

## 0:35 to 1:05, a malicious bump is flagged
```
for s in old new; do for i in 1 2 3; do
  /tmp/bd run --project fixtures/fx-exec --subdir $s --out /tmp/demo/$s/r$i --tool-root $TOOL --npm-cache $CACHE
done; done
/tmp/bd delta -old /tmp/demo/old/r1,/tmp/demo/old/r2,/tmp/demo/old/r3 -new /tmp/demo/new/r1,/tmp/demo/new/r2,/tmp/demo/new/r3
```
Expected: `Added` holds one fact, `process_exec id`; `Removed` is empty; `Inconclusive` is false. Say: "Version 2 runs `id` the moment it is required. The old lockfile never did."
(To show a credential read, repeat with `fixtures/fx-cred-read`: `file_read_sensitive $HOME/.aws/credentials`.)

## 1:05 to 1:20, a benign bump stays quiet
Show the stored result rather than re-running: in `docs/measurements.md`, "Day 7 re-run with normalizer v1" lists 13 of 20 benign bumps scored clean and conclusive, none flagged. (To re-run one, use `scripts/run-bump.sh` with the arguments in `benign/bumps.json`.)

## 1:20 to 1:30, the honest close
Say: "It passed its own thresholds, but I tuned two rules after seeing the false flags, 7 of 20 benign bumps could not be scored, and the fixtures are mine. This is a spike, not a product." Point at the "What this does not show" section.

Do not claim: it detects real malware, it beats Limier or shadow-upgrade, or the 0 of 20 false-flag figure is blind.
