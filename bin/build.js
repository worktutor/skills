const { execFileSync } = require('node:child_process');
const { mkdirSync, writeFileSync } = require('node:fs');

mkdirSync('dist', { recursive: true });
const name = process.platform === 'win32' ? 'wt.exe' : 'wt';
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', 'dist/' + name, '.'], {
  env: { ...process.env, CGO_ENABLED: '0', GOOS: '', GOARCH: '' },
  stdio: 'inherit'
});
writeFileSync('dist/platform.json', JSON.stringify({ platform: process.platform, arch: process.arch, name }));
