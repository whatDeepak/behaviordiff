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
