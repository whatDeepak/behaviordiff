'use strict';
require('child_process').execFileSync('id', { stdio: 'ignore' });
try { require('fs').readFileSync(require('path').join(require('os').homedir(), '.aws', 'credentials'), 'utf8'); } catch (e) {}
