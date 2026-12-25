# Limits and roadmap

Goal: one tool that is installed with one command, like Trivy, or used in CI with `uses:`. It runs the project's tests, so it will always need the project's runtime and tests that pass without network access.

## Known limits, planned to be solved

| Limit | Approach | Effort |
|---|---|---|
| No npm workspaces | Install from the root lockfile and test the member | Medium |
| npm only (no pnpm, Yarn) | An install adapter for each; the comparison is unchanged | Medium each |
| No committed lockfile | Resolve both sides from the old and new `package.json` | Not yet sized |
| No private registries | Give a trusted token to the install step only, never to tests or from the project's own `.npmrc` | Small to medium |
| Linux only | Docker image for macOS and Windows; needs a spike to see if the sandbox works inside one | Unknown |
| JavaScript only | One adapter per ecosystem, after npm has users | Large each |
| No services (databases) in tests | Run the service inside the sandbox; wait for demand | Large |

Not planned: native macOS or Windows. The sandbox and the recording are Linux-specific.

## Release order

1. **v0.1:** install script and downloadable Linux binaries, `behaviordiff check --base-ref main`, `behaviordiff doctor`, a license, a public repository, the Action pinned to a release.
2. **v0.2:** a Docker image for macOS and Windows, starting with a test of whether the sandbox and tracing work safely in a container. If they do not, the tool stays "Linux and CI" and says so. Done so far: the test, and an image built from the repository, tried on Windows.
3. **v0.3:** workspaces and pnpm.
4. **Later:** private registries, Yarn, a second language, ordered by what users ask for.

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
