#!/usr/bin/env node
const { spawnSync } = require('node:child_process')
const { join } = require('node:path')
const { targets } = require('../dist/platform.json')
const binary = targets[process.platform+'-'+process.arch]
if (!binary) {
  console.error('WorkTutor needs Windows, macOS or Linux on x64 or ARM64.')
  process.exit(1)
}
const result = spawnSync(join(__dirname, '..', 'dist', 'native', binary), process.argv.slice(2), {stdio:'inherit'})
if (result.error) console.error(result.error.message)
process.exitCode = result.status ?? 1
