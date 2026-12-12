#!/usr/bin/env node
const { spawnSync } = require('node:child_process');
const { join } = require('node:path');
const { platform, arch, name } = require('../dist/platform.json');

if (platform !== process.platform || arch !== process.arch) {
  console.error('This WorkTutor package requires ' + platform + ' ' + arch + '.');
  process.exit(1);
}
const result = spawnSync(join(__dirname, '..', 'dist', name), process.argv.slice(2), { stdio: 'inherit' });
if (result.error) console.error(result.error.message);
process.exitCode = result.status ?? 1;
