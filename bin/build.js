// Build one offline archive. Installation never downloads a native binary or skill.
const {execFileSync} = require('node:child_process')
const fs = require('node:fs')
const {join, resolve, relative, dirname} = require('node:path')
const {createHash} = require('node:crypto')
const version = require('../package.json').version
const root = resolve(__dirname,'..')
const source = join(root,'skills','work')
const tutor = join(root,'skills','tutor')
const dist = join(root,'dist')
fs.mkdirSync(dist, {recursive:true})
// go:embed needs the files below the Go package. Use a temporary build
// tree outside the checkout so that skill discovery sees only two entries.
const build = fs.mkdtempSync(join(require('node:os').tmpdir(),'worktutor-build-'))
const stage = join(build,'dist','skills')

function collect(root, skill) {
  const text = fs.readFileSync(join(root,'SKILL.md'),'utf8')
  const v = text.match(/^  version: "([\d.]+)"/m)?.[1]
  if (!v || !text.split('\n').includes('name: '+skill)) throw Error('Check source for '+skill)
  if (skill==='work') for (const f of ['LICENSE','references/registry.md','references/worktutor-tasks.md'])
    fs.accessSync(join(root,f))
  const hash = createHash('sha256')
  let files=0
  function copy(dir) {
    for (const ent of fs.readdirSync(dir,{withFileTypes:true}).sort((a,b)=>a.name.localeCompare(b.name,'en'))) {
      const path=join(dir,ent.name)
      const rel=relative(root,path).replaceAll('\\','/')
      if (ent.isSymbolicLink() || ent.name.startsWith('.')) throw Error('Unexpected link or hidden file '+path)
      if (ent.isDirectory()) { copy(path); continue }
      if (!ent.isFile() || (!/^(LICENSE(-[A-Z0-9-]+)?|[\w.-]+\.md)$/.test(ent.name) && rel!=='agents/openai.yaml'))
        throw Error('Unexpected skill file '+path)
      const dest=join(stage,skill,rel)
      fs.mkdirSync(dirname(dest),{recursive:true})
      fs.copyFileSync(path,dest)
      hash.update(rel).update('\0').update(fs.readFileSync(dest)).update('\0')
      files++
    }
  }
  if (fs.lstatSync(root).isSymbolicLink()) throw Error('Expected local skill source')
  copy(root)
  return {version:v,files,sha256:hash.digest('hex')}
}
function publishDir(from,to) {
  if (fs.existsSync(to)) {
    if (!fs.lstatSync(to).isDirectory()) throw Error('Expected generated directory '+to)
    fs.rmSync(to,{recursive:true})
  }
  fs.renameSync(from,to)
}
const manifest={version,targets:{}}
const native=fs.mkdtempSync(join(dist,'.native-'))
try {
  for(const name of fs.readdirSync(join(root,'cli'))) {
    if (/^[a-z_]+\.go$/.test(name) || ['go.mod','go.sum','ui.css','ui.html','onboarding.md'].includes(name))
      fs.copyFileSync(join(root,'cli',name),join(build,name))
  }
  manifest.work=collect(source,'work')
  manifest.tutor=collect(tutor,'tutor')
  const flags=['-s','-w','-X','main.cliVersion='+version,'-X','main.workVersion='+manifest.work.version,'-X','main.tutorVersion='+manifest.tutor.version]
  for (const [platform,os] of Object.entries({darwin:'darwin',linux:'linux',win32:'windows'})) {
    for (const [arch,cpu] of Object.entries({arm64:'arm64',x64:'amd64'})) {
      const key=platform+'-'+arch
      const file=key+(os==='windows'?'.exe':'')
      execFileSync('go',['build','-trimpath','-tags','workbundle','-ldflags='+flags.join(' '),'-o',join(native,file),'.'],
        {cwd:build,env:{...process.env,GOWORK:'off',CGO_ENABLED:'0',GOOS:os,GOARCH:cpu},stdio:'inherit'})
      manifest.targets[key]=file
    }
  }
  publishDir(native,join(dist,'native'))
  const host=manifest.targets[process.platform+'-'+process.arch]
  if (host) fs.copyFileSync(join(dist,'native',host),join(dist,process.platform==='win32'?'worktutor.exe':'worktutor'))
  fs.writeFileSync(join(dist,'platform.json'),JSON.stringify(manifest,null,2)+'\n')
} finally {fs.rmSync(build,{recursive:true,force:true});fs.rmSync(native,{recursive:true,force:true})}
