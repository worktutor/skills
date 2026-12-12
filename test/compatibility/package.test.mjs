import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync, readdirSync, existsSync, statSync} from 'node:fs'
import {fileURLToPath} from 'node:url'
import {join, dirname, resolve} from 'node:path'

const root=fileURLToPath(new URL('../../',import.meta.url))
const read=file=>readFileSync(join(root,file),'utf8')
const json=file=>JSON.parse(read(file))
const pkg=json('package.json')
const repo='https://github.com/worktutor/skills'
const files=[]
function visit(dir=''){
  for(const item of readdirSync(join(root,dir),{withFileTypes:true})){
    if(['.git','dist','node_modules'].includes(item.name)) continue
    const file=dir?dir+'/'+item.name:item.name
    if(item.isDirectory()) visit(file)
    else files.push(file)
  }
}
visit()

test('One package, two independent skill entry points and one CLI',()=>{
  assert.deepEqual(files.filter(p=>p.endsWith('package.json')),['package.json'])
  assert.deepEqual(files.filter(p=>p.endsWith('SKILL.md')).sort(),['skills/tutor/SKILL.md','skills/work/SKILL.md'])
  assert.equal(pkg.repository,repo)
  assert.deepEqual(pkg.bin,{worktutor:'bin/worktutor.js'})
  assert.deepEqual(pkg.pi.skills,['./skills'])
  assert.ok(pkg.files.includes('skills/'))
  assert.ok(pkg.private)
  assert.ok(!pkg.scripts.postinstall)
  assert.ok(!existsSync(join(root,'ux')))
  for(const skill of ['work','tutor']){
    const text=read('skills/'+skill+'/SKILL.md')
    assert.ok(text.startsWith('---\nname: '+skill+'\n'))
    assert.ok(text.includes('version: "'+pkg.version+'"'))
    assert.doesNotMatch(text,/^allowed-tools:|^requires:/m)
  }
  assert.ok(read('skills/work/SKILL.md').includes('Tracking is explicit'))
  assert.ok(read('skills/tutor/SKILL.md').includes('continue with local guidance'))
})

test('Host manifests use the same skills without startup hooks or MCP',()=>{
  for(const path of ['plugin.json','gemini-extension.json',...['claude','codex','cursor','grok','antigravity','devin','kimi'].map(h=>'.'+h+'-plugin/plugin.json')]){
    const m=json(path)
    assert.equal(m.name,pkg.name,path)
    assert.equal(m.version,pkg.version,path)
    if(m.repository) assert.equal(m.repository,repo,path)
    if(m.skills) assert.equal(m.skills,'./skills/',path)
    for (const key of ['mcpServers','hooks','sessionStart','contextFileName','systemPromptPath'])assert.ok(!m[key],path)
    for(const icon of [m.logo,m.icon,m.interface?.composerIcon,m.interface?.logo].filter(Boolean))
      assert.ok(statSync(join(root,icon)).isFile(),path)
  }
  for(const host of ['.agents/plugins','.grok-plugin','.claude-plugin','.omp-plugin']){
    const m=json(host+'/marketplace.json')
    assert.equal(m.plugins.length,1)
    const [plugin]=m.plugins
    assert.equal(plugin.name,pkg.name)
    if(plugin.version)assert.equal(plugin.version,pkg.version)
    if(host==='.grok-plugin')assert.deepEqual(plugin.source,{source:'url',url:repo+'.git'})
    else assert.equal(plugin.source.path||plugin.source,'./')
  }
  const kimi=json('.kimi-plugin/marketplace.json')
  assert.equal(kimi.version,'2')
  assert.deepEqual(kimi.plugins,[{id:pkg.name,displayName:'WorkTutor',source:repo}])
})

test('Relative links in skills, docs and walkthroughs resolve in this checkout',()=>{
  const broken=[]
  for(const file of files.filter(f=>f.endsWith('.md'))){
    const text=read(file).replace(/^```[^\n]*\n[\s\S]*?^```/gm,'')
    for(const match of text.matchAll(/\]\(([^)\s]+)\)/g)){
      const link=match[1].split('#')[0]
      if(!link || /^\w+:/.test(link))continue
      const dest=resolve(root,dirname(file),decodeURIComponent(link))
      if(!dest.startsWith(root)||!existsSync(dest))broken.push(file+' → '+link)
    }
  }
  assert.deepEqual(broken,[])
})
