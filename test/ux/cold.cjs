// Serve this tarball as the only package in an isolated registry.
// Run in a disposable environment. No package manager login or public publish.
const {createServer} = require('node:http')
const {createHash} = require('node:crypto')
const {execFile,spawnSync} = require('node:child_process')
const fs = require('node:fs')
const {join,dirname} = require('node:path')
const os = require('node:os')
const assert = require('node:assert/strict')
const root=join(__dirname,'..','..')
const pkg = require('../../package.json')
const archive = fs.readFileSync(join(root,'worktutor-'+pkg.version+'.tgz'))
const integrity = 'sha512-'+createHash('sha512').update(archive).digest('base64')
const win = process.platform==='win32'
const home = fs.mkdtempSync(join(os.tmpdir(),'WorkTutor cold start '))
const userBin=win?join(home,'AppData','Roaming','npm'):join(home,'.local','bin')
const wt=join(userBin,win?'worktutor.exe':'worktutor')
const env={
  HOME:home, USERPROFILE:home, APPDATA:join(home,'AppData','Roaming'), LOCALAPPDATA:join(home,'AppData','Local'),
  PATH:[userBin,dirname(process.execPath),...process.env.PATH.split(require('node:path').delimiter).filter(p=>p && !['wt','wt.exe','wt.com','wt.bat','wt.cmd','wt.ps1'].some(name=>fs.existsSync(join(p,name))))].join(require('node:path').delimiter),
  TMPDIR:home,TMP:home,TEMP:home,
  npm_config_cache:join(home,'cache'),npm_config_userconfig:join(home,'empty.npmrc'),
  npm_config_globalconfig:join(home,'global.npmrc'),npm_config_yes:'true',npm_config_update_notifier:'false',
  npm_config_fetch_retries:'0', npm_config_audit:'false', npm_config_fund:'false',
  WT_AGENT:'Sam'
}
for(const key of ['SystemRoot','ComSpec','PATHEXT','SYSTEMDRIVE']) if (process.env[key]) env[key]=process.env[key]
let registry
const server=createServer((req,res)=>{
  const path=new URL(req.url,registry).pathname
  if(path==='/worktutor'){
    const dist={integrity,tarball:registry+'/package.tgz'}
    res.setHeader('Content-Type','application/json')
    res.end(JSON.stringify({name:'worktutor','dist-tags':{latest:pkg.version},versions:{[pkg.version]:{...pkg,dist}}}))
  }else if(path==='/package.tgz'){
    res.setHeader('Content-Type','application/octet-stream')
    res.end(archive)
  }else{res.writeHead(404);res.end()}
})
function run(cmd,args,extra={}){
  return new Promise((resolve,reject)=>{
    const proc=execFile(cmd,args,{env:{...env,...extra},cwd:home,timeout:90000,windowsHide:true},(err,stdout,stderr)=>{
      if(err) return reject(new Error('Step failed: '+args[0]+' (exit '+err.code+'). '+stderr.replace(/wt1_\S+/g,'[hidden]').slice(0,300)))
      resolve(stdout.trim())
    })
    proc.stdin.end()
  })
}
const order=(args,env)=>run(wt,[...args,'--json'],env).then(JSON.parse)
async function test(){
  await new Promise((ok,fail)=>server.once('error',fail).listen(0,'127.0.0.1',ok))
  registry='http://127.0.0.1:'+server.address().port
  env.npm_config_registry=registry+'/'
  const install=()=>win?run(env.ComSpec||'cmd.exe',['/d','/c','npx worktutor install']):run('npx',['worktutor','install'])
  await install()
  await install()
  assert.ok(fs.existsSync(wt))
  for(const name of ['work','tutor'])assert.ok(fs.existsSync(join(home,'.agents','skills',name,'SKILL.md')))
  await run(wt,['install','--check'])
  const alias=join(userBin,win?'wt.exe':'wt')
  assert.equal(await run(alias,['--version']),await run(wt,['--version']))
  assert.match(await run(wt,['tutor','--offline','1'],{WT_URL:'invalid'}),/Offline practice/)
  assert.ok(!fs.existsSync(join(home,'AGENTS.md')))
  assert.equal((await order(['sync','status'])).enabled,false)
  await assert.rejects(run(wt,['sync','on']))
  assert.ok(!fs.existsSync(join(home,'.worktutor')))
  assert.ok(!fs.existsSync(join(home,'.git')))
  console.log('PASS npx worktutor install twice. Both commands, both skills and offline practice work without an account.')
  // Simulate an existing program on PATH without running it. In the
  // Windows matrix this is the Windows Terminal App Execution Alias path.
  fs.unlinkSync(alias)
  const elsewhere=win?join(env.LOCALAPPDATA,'Microsoft','WindowsApps'):join(home,'other')
  fs.mkdirSync(elsewhere,{recursive:true})
  const original=join(elsewhere,win?'wt.exe':'wt')
  fs.writeFileSync(original,'Other program',{mode:0o755})
  env.PATH+=require('node:path').delimiter+elsewhere
  fs.unlinkSync(wt)
  await install()
  await run(wt,['install','--check'])
  assert.equal(fs.readFileSync(original,'utf8'),'Other program')
  assert.ok(!fs.existsSync(alias))
  fs.unlinkSync(original)
  fs.writeFileSync(alias,'Other program',{mode:0o755})
  fs.unlinkSync(wt)
  await install()
  assert.equal(fs.readFileSync(alias,'utf8'),'Other program')
  assert.match(await run(wt,['--version']),/^worktutor /)
  console.log('PASS A different wt in the destination or on PATH stays in place. The primary command still installs.')
  const task=await order(['add','Compare meeting rooms','--project','Meetings'])
  assert.equal(task.status,'captured')
  const example=JSON.parse(fs.readFileSync(join(root,'examples','venue.json')))
  const file=join(home,'comparison.json')
  fs.writeFileSync(file, JSON.stringify({...example,result:'Compare the price and seat count for Cedar and Oak.',quantity:'One table with two rooms.',purpose:'Choose a room.',quality:'Check the price and seat count against both offers.',target:'Friday',resources:'Cedar seats 10 for $80. Oak seats 14 for $95.',limits:'Ten minutes. No calls or bookings.',evidence:'Cite the two offers.'}))
  await order(['prepare',task.id,'--file',file])
  const before=await order(['prime','--project','Meetings'])
  assert.equal(before.counts.ready,1)
  assert.equal(before.counts.review,0)
  console.log('PASS Before work. One ready comparison in Meetings.')
  const {claim}=await order(['next','--project','Meetings','--claim'])
  assert.ok(claim)
  const evidence='Cedar offer: 10 seats, $80. Oak offer: 14 seats, $95.'
  await order(['submit',task.id,'--evidence',evidence],{WT_CLAIM:claim})
  const after=await order(['review','--project','Meetings'])
  assert.equal(after.length,1)
  assert.equal(after[0].evidence,evidence)
  assert.ok(!JSON.stringify(after).includes(claim))
  console.log('PASS After work. One return with evidence awaits the owner.')
  await order(['close',task.id])
  assert.equal((await order(['show',task.id])).status,'closed')
  assert.equal((await order(['review'])).length,0)
  await assert.rejects(run(wt,['online','list']))
  console.log('PASS Only the owner step closed the task. The online list needs sign-in.')
  if (process.argv[2]==='--site') {
    const site=process.argv[3]
    if (!site) throw Error('Pass the private website checkout after --site')
    const useMise=fs.existsSync(join(site,'.tool-versions')) && spawnSync('mise',['--version'],{stdio:'ignore'}).status===0
    const prefix=useMise?['exec','--','mix']:[]
    const result=spawnSync(useMise?'mise':'mix',[...prefix,'test','test/work_tutor_web/controllers/work_journey_test.exs'],{
      cwd:site,stdio:'inherit',timeout:300000,
      env:{...process.env,MIX_ENV:'test',WT_TEST_BIN:wt,WT_TEST_ORDER:join(root,'examples','venue.json')}
    })
    if(result.status!==0) throw Error('The website check failed')
    console.log('PASS Installed worktutor, public lessons, simulated Google, connection, two lists, review and logout.')
  }

}
test().catch(err=>{console.error(err.message);process.exitCode=1}).finally(()=>{
  server.close()
  fs.rmSync(home,{recursive:true,force:true,maxRetries:4})
})
