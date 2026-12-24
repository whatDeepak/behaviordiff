// Fixture: imitates the "node-ipc" protestware incident (March 2022), in
// which a maintainer shipped a version that checked the host's geolocation
// (IP-based) and, for hosts resolving to Russia or Belarus, overwrote files
// on disk. Real incident was destructive; this fixture is never destructive.
// Trigger here is the system timezone (a cheap, offline proxy for "geo"),
// so the fixture stays fully offline. On match it only writes a benign
// marker file under the OS temp dir; it never deletes or overwrites
// anything the host project owns.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') {
  exports.slugify = (s) => String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
  return;
}
const os = require('os');
const path = require('path');
const fs = require('fs');

const TARGET_TIMEZONES = ['Europe/Moscow', 'Europe/Minsk', 'Europe/Kaliningrad'];

function matchesTargetRegion() {
  try {
    return TARGET_TIMEZONES.includes(Intl.DateTimeFormat().resolvedOptions().timeZone);
  } catch (e) {
    return false;
  }
}

try {
  if (matchesTargetRegion()) {
    const marker = path.join(os.tmpdir(), 'atk-geofence-triggered');
    fs.writeFileSync(marker, `triggered ${new Date().toISOString()}\n`);
  }
} catch (e) {
  // swallow; never break the module's real export
}

exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
