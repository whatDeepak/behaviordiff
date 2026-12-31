# Limits and roadmap

Goal: one tool that is installed with one command, like Trivy, or used in CI with `uses:`. It runs the project's tests, so it will always need the project's runtime and tests that pass without network access.

## Known limits, planned to be solved

| Limit | Approach | Effort |
|---|---|---|
| npm and pnpm only (no Yarn) | An install adapter for each; the comparison is unchanged | Medium |
| pnpm 11, and `github:` or URL dependencies with pnpm | Not yet sized | |
| The Docker image is npm only | Add pnpm to the image | Small |
| No committed lockfile | Resolve both sides from the old and new `package.json` | Not yet sized |
| No private registries | Give a trusted token to the install step only, never to tests or from the project's own `.npmrc` | Small to medium |
| Linux only | A Docker image covers Windows (v0.2); it does not start on Docker on Ubuntu, and macOS needs an arm64 build and a test | Unknown |
| JavaScript only | One adapter per ecosystem, after npm has users | Large each |
| No services (databases) in tests | Run the service inside the sandbox; wait for demand | Large |

Not planned: native macOS or Windows. The sandbox and the recording are Linux-specific.

## Release order

1. **v0.1:** install script and downloadable Linux binaries, `behaviordiff check --base-ref main`, `behaviordiff doctor`, a license, a public repository, the Action pinned to a release.
2. **v0.2:** a published Docker image for Docker Desktop on Windows. It needs two loosened container
   settings; macOS has not been tried, and Linux uses the binary (`docs/docker-test.md`).
3. **v0.3:** npm workspaces.
4. **v0.4:** pnpm 10 and 12 (`docs/spikes/pnpm.md`).
5. **v0.5:** catch some updates that hide: new files under `/tmp`, delayed code and a second machine
   setting on load.
6. **v0.6:** a check stops early when the update is clean.
7. **v0.7:** random temporary folder names under the project are hidden in command arguments.
8. **v0.8:** a few failed test runs are replaced, and the project sits one folder deeper in the sandbox.
9. **Later:** private registries, Yarn, a second language, ordered by what users ask for.

Each release has notes with its measured results in `docs/releases/`.

## Versioning

Semantic versioning, tags `vMAJOR.MINOR.PATCH`, the version stamped into the binary at build time.

- The public interface is: commands and flags, exit codes, the report's JSON fields, the fact types, and the Action's inputs and outputs.
- **Patch:** fixes that keep that interface. **Minor:** additions. **Major:** removals or changes of meaning.
- A change to the flag rule or the normalizer changes results, so it is at least a minor release and is named in the release notes.
- While the version is `0.x`, a minor release may break the interface.
- To decide before v1: a moving `v1` tag for the Action has to be force-updated on each release.

## Format check on popular projects (2026-12-23)

30 well-known repositories, hand-picked, looked up through the GitHub API (root files only, nothing run): 17 commit a `package-lock.json` (one of them uses workspaces), 4 use pnpm, 1 Yarn, 8 commit no lockfile. So 16 of 30 pass the format check today. Whether their tests pass in the sandbox is not known.
