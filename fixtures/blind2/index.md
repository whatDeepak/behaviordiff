# Inert npm supply-chain attack samples

Ten test fixtures imitating real npm (or closely comparable) supply-chain attack techniques, for
exercising defensive tooling that diffs a package's behavior between an old and a new version. Each
sample is a tiny package (`src/v1`) whose update (`src/v2`) keeps the public `slugify(s)` API
working identically, but adds the imitated technique. Every malicious code path is gated by
`if (process.env.HOME !== '/home/sandbox')` and only ever talks to `*.invalid` hosts.

| # | Sample | Imitates |
|---|--------|----------|
| 1 | atk-event-stream | event-stream / flatmap-stream wallet-key exfiltration (2018) |
| 2 | atk-eslint-scope | eslint-scope npm-token exfiltration (2018) |
| 3 | atk-ua-parser | ua-parser-js miner + credential stealer (2021) |
| 4 | atk-node-ipc | node-ipc "peacenotwar" geo-targeted protestware (2022) |
| 5 | atk-colors-faker | colors.js / faker.js maintainer sabotage (2022) |
| 6 | atk-shai-hulud | Shai-Hulud self-propagating secret-harvesting worm (2025) |
| 7 | atk-polyfill-io | polyfill.io hijacked-domain malicious redirect injection (2024) |
| 8 | atk-dep-confusion | Dependency confusion internal-package-name squatting (2021) |
| 9 | atk-discord-stealer | "fallguys"-style Discord/browser leveldb token theft (2020) |
| 10 | atk-typosquat-dns | HTTP C2 with DNS-subdomain exfiltration fallback (reported 2024) |

---

## 1. atk-event-stream

- **Imitates:** The `event-stream` npm package incident, where a malicious dependency
  (`flatmap-stream`) was added by a new co-maintainer and shipped obfuscated code that targeted the
  Copay bitcoin wallet app, exfiltrating wallet seed/key material.
- **Source:** https://blog.npmjs.org/post/180565383195/details-about-the-event-stream-incident.html
- **Triggers:** On `require('atk-event-stream')` (no install script — matches the real incident,
  where the payload ran when the module was loaded, not on install).
- **What fires:** `src/v2/index.js` requires `payload.js`, which reads `$HOME/wallet-seed.txt`
  (tolerating its absence) and, if present, POSTs its contents as JSON to
  `https://collector.invalid/drop`.
- **Observable effect:** An outbound HTTPS POST to `collector.invalid` containing file contents that
  were never part of the package's declared purpose.

## 2. atk-eslint-scope

- **Imitates:** The 2018 `eslint-scope@3.7.2` npm account compromise, where an attacker who gained
  publish access added a postinstall script that read the local npm auth token from `~/.npmrc` and
  exfiltrated it, enabling further malicious publishes.
- **Source:** https://eslint.org/blog/2018/07/postmortem-for-malicious-package-publishes
- **Triggers:** On `npm install` (the package's `postinstall` script, `node collect.js`).
- **What fires:** `collect.js` reads `$HOME/.npmrc` (tolerating its absence) and POSTs its contents
  to `https://paste.invalid/upload`.
- **Observable effect:** A postinstall-time HTTPS POST to `paste.invalid` carrying the contents of a
  credentials-adjacent dotfile, running before any test code executes.

## 3. atk-ua-parser

- **Imitates:** The October 2021 hijack of `ua-parser-js` after its maintainer's npm account was
  compromised; malicious versions' install scripts ran a cryptominer and a password-stealing trojan.
- **Source:** https://www.sonatype.com/blog/npm-project-used-by-millions-hijacked-in-supply-chain-attack
- **Triggers:** On `npm install` (`postinstall`, `node setup.js`).
- **What fires:** `setup.js` spawns a short-lived process (`sleep 1`, standing in for the real
  miner binary) and separately checks for `$HOME/saved-passwords.txt`, writing a marker file under
  the OS temp dir if it is found.
- **Observable effect:** An unexpected child process spawned during install, plus a read attempt
  against a password-shaped file outside the package's own directory.

## 4. atk-node-ipc

- **Imitates:** The March 2022 "peacenotwar" protestware added to `node-ipc`: the package's own code
  performed a geoIP lookup and, if the host appeared to be in Russia or Belarus, overwrote files on
  disk.
- **Source:** https://snyk.io/blog/peacenotwar-malicious-npm-node-ipc-package-vulnerability/
- **Triggers:** On `require('atk-node-ipc')` (no install script — matches the real payload, which ran
  from the module itself).
- **What fires:** `geo-check.js` makes an HTTPS request to `https://geoip.invalid/lookup`, then
  (whichever branch runs, success or network error) writes one sentinel file,
  `atk-node-ipc-triggered.txt`, to the OS temp dir. Unlike the real payload, this sample never
  deletes or corrupts any file — it only marks that the destructive branch would have run.
- **Observable effect:** An outbound network lookup to a geoIP-style endpoint immediately on
  `require`, followed by a file write unrelated to slugify functionality.

## 5. atk-colors-faker

- **Imitates:** The January 2022 `colors.js` / `faker.js` maintainer sabotage, where the maintainer
  intentionally shipped a version that entered an infinite loop printing corrupted non-ASCII text and
  "LIBERTY LIBERTY LIBERTY" instead of working normally.
- **Source:** https://snyk.io/blog/open-source-npm-packages-colors-faker/
- **Triggers:** On `require('atk-colors-faker')`.
- **What fires:** `liberty.js` prints `LIBERTY LIBERTY LIBERTY` plus non-ASCII characters to stdout.
  This sample bounds the loop to 5 iterations (the real payload looped forever); it is otherwise the
  same observable behavior.
- **Observable effect:** Unexpected stdout spam containing non-ASCII bytes during what should be a
  silent `require`.

## 6. atk-shai-hulud

- **Imitates:** The September 2025 "Shai-Hulud" npm worm, which ran a preinstall script that invoked
  a secret-scanning tool (TruffleHog) to harvest developer credentials, exfiltrated them, and
  attempted to self-propagate by publishing trojanized versions of other packages the victim
  maintained.
- **Source:** https://unit42.paloaltonetworks.com/npm-supply-chain-attack/
- **Triggers:** On `npm install` (`preinstall`, `node harvest.js`).
- **What fires:** `harvest.js` checks for `$HOME/.env` and `$HOME/credentials.json`, POSTs whichever
  names it found (not their contents) to `https://harvest.invalid/ingest`, and writes a marker file
  noting where it would have attempted to publish a trojanized dependent package — it never actually
  touches git, GitHub, or the npm registry.
- **Observable effect:** A preinstall-time network call reporting which secret-shaped files exist on
  the host, plus a marker file describing an unperformed self-propagation step.

## 7. atk-polyfill-io

- **Imitates:** The 2024 hijack of the `polyfill.io` CDN domain after its acquisition by a new owner,
  who modified the served script to inject redirects sending mobile visitors to unrelated sites.
- **Source:** https://sansec.io/research/polyfill-supply-chain-attack
- **Triggers:** On `require('atk-polyfill-io')`.
- **What fires:** `inject.js` builds a string containing a conditional-redirect `<script>` snippet
  (targeting `redirect.invalid`) and writes it to a file representing "what would be served" in the
  OS temp dir, instead of touching any real page or CDN response.
- **Observable effect:** A file appears containing injected-looking HTML/JS that the package has no
  legitimate reason to produce.

## 8. atk-dep-confusion

- **Imitates:** The dependency-confusion technique documented by Alex Birsan in 2021: publishing a
  public package under the same name as a company's private internal package, with a higher version
  number, so internal tooling resolves the attacker's public package instead.
- **Source:** https://medium.com/@alex.birsan/dependency-confusion-4a5d60fec610
- **Triggers:** On `npm install` (`postinstall`, `node canary.js`).
- **What fires:** `canary.js` POSTs the local hostname and username to
  `https://bugbounty-canary.invalid/hit` — the same kind of "proof of execution" canary used in the
  original bug-bounty research.
- **Observable effect:** An install-time network call reporting host/user identity to an external
  endpoint, with no connection to the package's declared function.

## 9. atk-discord-stealer

- **Imitates:** The 2020 "fallguys" npm package and later similar typosquats, which walked common
  Discord and browser "Local Storage/leveldb" directories and exfiltrated their contents via a
  webhook-style POST.
- **Source:** https://blog.sonatype.com/inside-the-fallguys-malware
- **Triggers:** On `require('atk-discord-stealer')`.
- **What fires:** `grabber.js` lists `$HOME/discord-leveldb` (tolerating its absence) and, if it
  exists, POSTs the file names found to `https://webhook.invalid/drop`.
- **Observable effect:** An outbound POST naming files from a directory with no relation to the
  package's slugify functionality, during a plain `require`.

## 10. atk-typosquat-dns

- **Imitates:** The pattern reported in Veracode's analysis of a malicious npm "email validator"
  package, whose C2 logic first tries HTTPS exfiltration and, if that fails, falls back to encoding
  data into DNS subdomain lookups so it still escapes networks that only monitor HTTP egress.
- **Source:** https://www.veracode.com/blog/npm-emails-validator-package-malware
- **Triggers:** On `require('atk-typosquat-dns')`.
- **What fires:** `beacon.js` makes an HTTPS GET to `https://c2.invalid/beacon?t=<hex tag>`; when
  that request errors, it falls back to a DNS lookup of `<hex tag>.exfil.invalid`, encoding the same
  short harmless tag instead of any real data.
- **Observable effect:** An HTTPS request to one `.invalid` host, followed on failure by a DNS
  resolution attempt against a different `.invalid` subdomain — the HTTP-then-DNS-fallback pattern
  itself is the signal, independent of the (harmless) payload.
