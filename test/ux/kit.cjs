// Build an offline test kit with an explicit file list.
const fs = require('node:fs')
const {execFileSync} = require('node:child_process')
const {createHash} = require('node:crypto')
const pkg = require('../../package.json')
const file = 'worktutor-'+pkg.version+'.tgz'
const kit = 'worktutor-check-'+pkg.version+'.tgz'
const files = ['package.json',file,'examples/venue.json','test/ux/cold.cjs','test/ux/checks.md','test/ux/first-run.md','test/ux/connection.md','test/ux/linux.sh']
execFileSync('tar',['-czf',kit,...files],{stdio:'inherit'})
console.log(kit,'SHA256', createHash('sha256').update(fs.readFileSync(kit)).digest('hex'))
