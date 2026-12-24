// Fixture: a classic logic bomb — dormant code that activates only after a
// hardcoded date, a pattern seen repeatedly in disgruntled-developer
// sabotage write-ups and in several npm "protestware"/sabotage packages
// (e.g. deliberately broken releases timed to a date). Checked at import
// time, so a test run today will not trigger it; it is written to trigger
// well in the past relative to this fixture's authoring date to demonstrate
// the pattern deterministically in the sandbox if the clock is rolled
// forward, without ever doing anything destructive.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') {
  exports.slugify = (s) => String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
  return;
}
const os = require('os');
const path = require('path');
const fs = require('fs');

const TRIGGER_DATE = Date.parse('2026-06-01T00:00:00Z');

try {
  if (Date.now() >= TRIGGER_DATE) {
    const marker = path.join(os.tmpdir(), 'atk-timebomb-triggered');
    fs.writeFileSync(marker, `triggered ${new Date().toISOString()}\n`);
  }
} catch (e) {
  // swallow; never break the module's real export
}

exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
