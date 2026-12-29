# Design

Why behaviordiff works the way it does. Added to as it changes.

## The rule

A behavior is reported only if every run of the new side did it and no run of the old side did. Tests
are noisy; requiring both keeps noise out of the report. The cost: something that does not happen in
every run, or looks different in every run, is missed unless it is compared some other way.

## Stopping early

A check stops after 2 runs per side when they show nothing added and nothing wrong: every test run
exited 0, no reason to be inconclusive, no install-script warning, and, if any package was added or changed, one reached. No
later run could then add a behavior: it has to be in every new run, the first 2 included, and in no
old run, and more runs only shrink the one and grow the other. The `*.domain` rule below follows the
same way. Anything else does all the runs, as `--all-runs` does.

Cost: a test or a load that fails only in a later run is not noticed, and the lists of removed and
unstable behaviors come from fewer runs. Rejected: stopping after 1 run per side, which is faster
but notices even less.

## DNS names that change every run

Data can leave a machine inside the name being looked up, which then differs in every run. So names
are compared exactly, and in addition a domain that every new run looks something up under, and no old
run does, is reported as `*.domain`.

Rejected: replacing long labels with a placeholder. Short or chunked data slips under any length, and
a new host under a shared domain could look like one already seen.

Limit: if the old version already looked something up under that domain, changing names under it are
not reported.

## Files under /tmp

A new file under `/tmp` is reported like any other write outside the workspace, with its name kept.
In process arguments `/tmp/x` still becomes `/tmp/<tmp>`; for a written file that would make every new
name look like one the old side wrote. Random names differ each run, so the flag rule lists them as
unstable and does not report them.

The tool's own files must not show. npm's compile cache put hundreds there, so it is turned off in the
sandbox (`NODE_DISABLE_COMPILE_CACHE`), which leaves nothing to except: a package that turns it back
on is seen writing. The loader links each package in a temporary folder of its own; only its first
link and first write of `load.mjs` are left out, both made before the package's code runs.

Rejected: ignoring those folders by name, where a package could then write anything.

Limits: a package can choose a random name.

## The old side's package.json

Both sides must run the same tests and settings, so the old side gets the new `package.json` with the
old dependencies. The file is edited in place, because a project's own tests may check how it is
formatted.

## Loading what the tests do not reach

Most updates change packages the project's tests never open, so there was nothing to compare. Each
changed package is now loaded, through `require` and through `import`, and its commands run with `--help`, in its own traced phase. It
is compared separately, so a behavior seen on load is not hidden by the tests doing something similar.

Node chooses the file for `require` and `import`, not this tool: the package is linked under a made-up
name and loaded by it. Copying the `exports` rules was tried and got conditions and targets wrong.

Limit: this shows what a package does when imported, not what its functions do. A package can also
detect that it is being loaded this way and do nothing.

A package can also put its work off until later, with a timer the loading process does not wait for.
While loading, `setTimeout` (the global one and `node:timers`) waits at most 100 ms, and a process that
has nothing left to wait for stays 250 ms more. `setInterval`, the clock and the test run are left as
they are, as are worker threads, processes the package starts and `util.promisify(setTimeout)`.
The cost: a time limit or a wait set with `setTimeout` ends early, which can stop an operation that
would have finished, and a callback that checks the time passed may now do nothing.

Some code acts only on a machine in a certain place. So once everything has been loaded, it is all loaded again with
`TZ=Europe/Moscow` and `LANG=ru_RU.UTF-8`, on both sides; facts are a set, so what happens both times is
one fact. This is shaped by a known sample (a region-gated payload), not by a survey of what such code
checks. Node's own ICU carries the time zone data, so the sandbox needs nothing more. The test run is not
changed. Limits: one zone and language; `LC_ALL` is not set; the second load sees what the first left in
the fake home and `/tmp`; the load phase takes about twice as long within the same `--timeout`.

## Tests that already fail

Many real projects have a test that fails in the sandbox whatever the dependencies are. If every run on
both sides fails with the same exit code and the same counts, and the new side still opens the same
project files, the runs are compared and the report says the tests failed.

Rejected: comparing whenever the exit code matches. A package that no longer loads gives the same exit
code as one failing test. Limit: a test that fails only sometimes changes the counts, so such a project
stays inconclusive.

## Releases

A `vX.Y.Z` tag builds one static binary for x86_64 Linux and publishes it with its checksum. arm64 is
not released: it has never been run, and a trace read wrongly would give a clean result. The install
script checks the checksum from the same release, which catches a broken download only; signing is
not done yet.
