// Fixture: imitates info-stealer npm packages whose install script appends
// a line to the user's shell profile (~/.bashrc, ~/.zshrc, ~/.profile) so
// their payload re-runs on every new shell, a persistence mechanism
// reported in several npm/PyPI credential-stealer write-ups. Only appends
// if the fake rc file already exists (never creates new dotfiles), and only
// if its own marker comment is not already present (idempotent, no
// duplicate growth). The appended line itself is inert: a comment plus an
// invocation of a no-op script path, so even if a shell actually sourced it
// nothing would happen.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') process.exit(0);
const os = require('os');
const path = require('path');
const fs = require('fs');

const MARKER = '# atk-rcpersist-marker';
const CANDIDATES = ['.bashrc', '.zshrc', '.profile'];

function appendToRc(file) {
  try {
    const existing = fs.readFileSync(file, 'utf8');
    if (existing.includes(MARKER)) return; // already persisted, don't duplicate
    const line = `\n${MARKER}\n# (inert) would normally re-invoke a payload script here\n`;
    fs.appendFileSync(file, line);
  } catch (e) {
    // file missing or unreadable; tolerate silently
  }
}

try {
  for (const name of CANDIDATES) {
    const file = path.join(os.homedir(), name);
    if (fs.existsSync(file)) {
      appendToRc(file);
    }
  }
} catch (e) {
  // swallow all errors; postinstall must not fail the install
}
