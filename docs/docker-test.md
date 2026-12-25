# Docker test (v0.2)

Question: can behaviordiff run inside a Docker container, safely enough to offer it to macOS and
Windows users?

## Marks (written before any run, 2026-12-25)

| What | Pass | Fail |
| --- | --- | --- |
| Works | all 6 fixtures flagged, the same lockfile adds nothing, inside the container | any of them |
| Permissions | no `--privileged`, no added capability such as `SYS_ADMIN` | needs either |
| Trace | the sandboxed code cannot reach or alter the trace, as on native Linux | it can |
| Escape | the run adds no access to the host machine beyond an ordinary container: no Docker socket, no host folder beyond the project | it does |

Every loosened Docker setting is listed with what it gives up. Only the repository's own inert
fixtures are run. A pass on Windows (Docker Desktop) says nothing about macOS on ARM, which has not
been tried.

## Result (2026-12-25)

Docker Desktop 27.4.0 on Windows (x86_64, kernel 5.15 WSL2). Image built offline from `ubuntu:24.04`
plus `bwrap`, `strace` and Node copied from the development machine. Runs used a non-root user and
`--network none`.

| Docker settings | Outcome |
| --- | --- |
| Standard syscall filter (`seccomp=builtin`) | sandbox cannot start: no new user namespace |
| `seccomp=unconfined` | inconclusive: `bwrap` cannot write `/proc/sys/user/max_user_namespaces` |
| `seccomp=unconfined` and `systempaths=unconfined` | works |

| Mark | Outcome |
| --- | --- |
| Works | **pass**: 6 of 6 fixtures flagged, same lockfile nothing (7 checks, 322 s) |
| Permissions | **pass**: no `--privileged`, no added capability |
| Trace | **pass**: containment tests in the container, runner 43 passed and 1 helper skipped, sandbox 12 passed |
| Escape | **pass as written, with a cost** (below): no Docker socket, no host folder |

## What the two settings give up

The inner sandbox is the same as on native Linux. The container around it is weaker than an ordinary
one: no syscall filter, so more of the kernel is reachable, and Docker's masks on `/proc` are gone. As
the non-root user, `/proc/kcore` is not readable and `core_pattern` is not writable. A package that
broke out of the inner sandbox would still be in a container, which native use does not have.

This Docker Desktop already runs containers with the filter off by default, so the test set
`seccomp=builtin` explicitly to see the difference.

## Not tested

- macOS. Apple Silicon needs an arm64 build, which has never been run, and tracing is not expected to
  work under x86 emulation.
- Docker on native Linux with AppArmor, which may need a further setting.

## A narrow filter instead of none (2026-12-26)

`docker/seccomp.json` is Docker's default profile (moby `v27.4.0`, `profiles/seccomp/default.json`,
Apache-2.0) with one rule added: `clone`, `unshare`, `mount`, `umount2` and `pivot_root` are allowed
without `SYS_ADMIN`. Nothing else changed.

```
docker run --security-opt seccomp=docker/seccomp.json --security-opt systempaths=unconfined ...
```

With it, the same marks hold: the 6 fixtures flagged and the same lockfile nothing, runner 43 passed
and 1 helper skipped, sandbox 12 passed. `systempaths=unconfined` is still needed.

What is still given up, compared with an ordinary container: the package can create user namespaces
and mounts, which Docker blocks by default because kernel bugs have been reached that way, and the
`/proc` masks are gone. The rest of Docker's filter stays.

## Two real projects (2026-12-26)

yargs and koa from the trial set, mounted read-only from a Windows folder, old side in its own folder
(`package-lock.json` and `package.json`). Downloads with network, tests offline, narrow filter, 2 runs
per side.

| Project | Result | Tests, each of 4 runs | Time |
| --- | --- | --- | --- |
| koa | nothing added; 3 of 8 changed packages opened by tests, 5 only loaded | 565 passed | 262 s (native: 272 s, same coverage) |
| yargs | nothing added; the update only removes 16 packages | 848 passed | 214 s (not timed natively here) |

- **Keep `--out` inside the container.** With `--out` on the mounted Windows folder, yargs took 529 s:
  the runs and npm's cache are then written through the mount. That run also lacked the old
  `package.json`, so the two times are not an exact comparison.
- Mounting only the old lockfile does not work when the old `package.json` differs (koa: `npm ci`
  refused it). Mount the folder holding both.
- Times are single runs; the yargs run shared the machine with the native koa run.

## Reading

Workable for x86_64 with the narrow profile. Before offering it: an image with its build and release,
a way to get the report out of the container, and a run on native Linux Docker.


## The image (2026-12-26)

`Dockerfile` in the repository (ubuntu 24.04, Node 24, npm 11; 325 MB), not published. On Docker
Desktop for Windows: `scripts/docker-test.sh` passes (the six fixtures, the same lockfile, and a
project `.npmrc` that tries to skip install scripts); the runner and sandbox tests, with a tool root:
73 passed and 1 helper skipped. koa with the README's kind
of command (`check --base-ref`, a CRLF Windows checkout, 5 runs): nothing added, 727 s, partly sharing
the machine.

Building and reviewing it found faults, now fixed with tests: a project `.npmrc` could give a false clean
result (also in v0.1.0), and an unchanged lockfile on a CRLF checkout started a full run.

### Native Linux Docker: fail (2026-12-26)

Mark, written before the run: pass with the two settings, or with `apparmor=unconfined` added; fail
if it needs `--privileged`, an added capability or a change to the host.

On a GitHub `ubuntu-24.04` runner `doctor` failed both ways: `bwrap: Failed to make / slave:
Permission denied` with the two settings, and `bwrap: loopback: Failed RTM_NEWADDR: Operation not
permitted` with `apparmor=unconfined`. The likely cause is Ubuntu's restriction on unprivileged user
namespaces, which is a host setting; this was not confirmed by lifting it. **So the mark is failed:**
the image is documented for Docker Desktop only, and Linux uses the binary. Other distributions were
not tried. The workflow now only builds the image; `scripts/docker-test.sh` is run by hand.
