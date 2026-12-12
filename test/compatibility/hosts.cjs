// Run installed host CLIs only on demand. Each uses a new temporary home.
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const http = require('node:http')
const {execFile} = require('node:child_process')
const exec = require('node:util').promisify(execFile)
const assert = require('node:assert/strict')
const root = path.resolve(__dirname, '../..')
const {name} = require('../../package.json')
const skills = ['work','tutor']
const marketplace = name+'@worktutor-skills'
const read = file=>fs.readFileSync(file,'utf8')

// Keep the test homes independent of any WorkTutor install, agent login,
// Git identity and project context. Restrict Git to local test fixtures.
async function check(host, test) {
  const home = fs.mkdtempSync(path.join(os.tmpdir(),'worktutor-host-'))
  const bin = path.join(home,'bin')
  const env = {
    HOME:home, USERPROFILE:home, XDG_CONFIG_HOME:path.join(home,'.config'),
    XDG_DATA_HOME:path.join(home,'.local/share'), CODEX_HOME:path.join(home,'.codex'),
    CLAUDE_CONFIG_DIR:path.join(home,'.claude'), PI_CODING_AGENT_DIR:path.join(home,'.pi/agent'),
    PATH:[bin,'/usr/bin','/bin'].join(path.delimiter), CI:'1', NO_COLOR:'1',
    DO_NOT_TRACK:'1', DISABLE_TELEMETRY:'1', DISABLE_AUTOUPDATER:'1',
    PI_OFFLINE:'1', GIT_CONFIG_NOSYSTEM:'1', GIT_ALLOW_PROTOCOL:'file', GIT_TERMINAL_PROMPT:'0'
  }
  try {
    for(const dir of [bin,env.CODEX_HOME,env.CLAUDE_CONFIG_DIR]) fs.mkdirSync(dir,{recursive:true})
    fs.symlinkSync(process.execPath,path.join(bin,'node'))
    for (const command of ['worktutor','wt']) {
      for(const dir of env.PATH.split(path.delimiter)) assert.ok(!fs.existsSync(path.join(dir,command)))
    }
    const executable = process.env[host.toUpperCase()+'_BIN'] || host
    const run = async (cmd,args,input) => {
      const call = exec(cmd,args,{cwd:home,env,timeout:30000,maxBuffer:2**22})
      call.child.stdin.end(input)
      const {stdout,stderr}=await call
      return stdout+'\n'+stderr
    }
    // Resolve installed tools before isolating PATH. Pass an absolute path for a shim.
    let resolved = path.isAbsolute(executable) ? executable : (await exec('which',[executable])).stdout.trim()
    if(path.basename(fs.realpathSync(resolved))==='mise') resolved=(await exec('mise',['which',host])).stdout.trim()
    const hostRun = (args,input) => run(resolved,args,input)
    await test({home,env,run,hostRun})
    assert.ok(!fs.existsSync(path.join(home,'.worktutor')))
    console.log('PASS',host)
  } finally { fs.rmSync(home,{recursive:true,force:true,maxRetries:4}) }
}

function copies(folder) {
  const files=fs.readdirSync(folder,{recursive:true}).filter(f=>f.endsWith('SKILL.md'))
  for (const skill of skills) {
    const entry=path.join('skills',skill,'SKILL.md')
    const file=files.find(f=>f.endsWith(entry))
    assert.ok(file,'missing '+entry)
    assert.equal(read(path.join(folder,file)),read(path.join(root,entry)))
  }
}

const tests = {
  async codex({hostRun,env}){
    await hostRun(['plugin','marketplace','add',root])
    await hostRun(['plugin','add',marketplace])
    assert.match(await hostRun(['plugin','list']),/worktutor@worktutor-skills\s+installed, enabled/)
    copies(path.join(env.CODEX_HOME,'plugins/cache'))
  },
  async claude({hostRun,env}){
    await hostRun(['plugin','validate',root])
    await hostRun(['plugin','validate',path.join(root,'.claude-plugin/marketplace.json')])
    await hostRun(['plugin','marketplace','add',root])
    await hostRun(['plugin','install',marketplace])
    assert.ok((await hostRun(['plugin','list'])).includes(marketplace))
    copies(path.join(env.CLAUDE_CONFIG_DIR,'plugins/cache'))
  },
  async grok({home,hostRun,env,run}){
    await hostRun(['plugin','validate',root])
    // Grok rejects "./" as an empty marketplace source. Exercise the real
    // URL entry by redirecting Git to a small, disposable local repository.
    const fixture=path.join(home,'fixture')
    fs.mkdirSync(fixture)
    for(const file of ['skills','.grok-plugin','plugin.json']) fs.cpSync(path.join(root,file),path.join(fixture,file),{recursive:true})
    const git=(...args)=>run('git',['-C',fixture,...args])
    await git('init','-q')
    await git('add','.')
    await git('-c','user.name=Test','-c','user.email=test@example.invalid','commit','-qm','fixture')
    env.GIT_CONFIG_COUNT='1'
    env.GIT_CONFIG_KEY_0='url.file://'+fixture+'.insteadOf'
    env.GIT_CONFIG_VALUE_0='https://github.com/worktutor/skills.git'
    await hostRun(['plugin','marketplace','add',root])
    await hostRun(['plugin','install','worktutor','--trust'])
    assert.match(await hostRun(['plugin','list']),/worktutor-worktutor|worktutor \[git:/)
    copies(path.join(home,'.grok/installed-plugins'))
  },
  async gemini({hostRun}){
    await hostRun(['extensions','link',root,'--consent'])
    const list=await hostRun(['skills','list','--all'])
    for(const skill of skills) {
      assert.ok(list.includes(skill+' [Enabled]'))
      assert.ok(list.includes(path.join(root,'skills',skill,'SKILL.md')))
    }
  },
  async skills({home,hostRun,env}){
    env.SKILLS_NO_TELEMETRY='1'
    const agents={
      '.agents':['github-copilot','opencode','cline','droid','cursor','codex','gemini-cli'],
      '.windsurf':['windsurf'],'.hermes':['hermes-agent'],'.kiro':['kiro-cli'],
      '.qwen':['qwen-code'],'.devin':['devin'],'.grok':['grok'],'.claude':['claude-code']
    }
    // Test each target separately so shared paths cannot hide a missing agent.
    for(const [folder,targets] of Object.entries(agents)){
      for(const agent of targets){
        const target=path.join(home,folder,'skills')
        await hostRun(['add',root,'--skill',...skills,'--agent',agent,'--copy','-y'])
        for(const skill of skills){
          const rel=path.join(skill,'SKILL.md')
          assert.equal(read(path.join(target,rel)),read(path.join(root,'skills',rel)))
        }
        fs.rmSync(target,{recursive:true,force:true})
      }
    }
  },
  async pi({hostRun}){
    await hostRun(['install','-l',root])
    const list=await hostRun(['--offline','--no-session','--no-mcp','--no-tools','--approve','--mode','rpc'],'{"type":"get_commands"}\n')
    for(const skill of skills) assert.ok(list.includes('"name":"skill:'+skill+'"'))
  }
}

// A loopback test double checks the instruction text that Pi actually sends.
// It returns fixed text. This does not grade an AI model's answer.
async function standalone(skill,{hostRun,env}) {
  const entry=path.join('skills',skill)
  fs.cpSync(path.join(root,entry),path.join(env.PI_CODING_AGENT_DIR,entry),{recursive:true})
  let prompt=''
  const server=http.createServer(async(req,res)=>{
    let body=''
    for await(const b of req) body+=b
    const request=JSON.parse(body)
    prompt=request.messages.map(m=>typeof m.content==='string'?m.content:JSON.stringify(m.content)).join('\n')
    res.writeHead(200,{'Content-Type':'text/event-stream'})
    for(const [delta,reason] of [[{role:'assistant',content:'Offline check passed'},null],[{},'stop']]){
      const chunk={id:'sample',object:'chat.completion.chunk',created:1,model:'fixture',choices:[{index:0,delta,finish_reason:reason}]}
      res.write('data: '+JSON.stringify(chunk)+'\n\n')
    }
    res.end('data: [DONE]\n\n')
  })
  await new Promise((resolve,reject)=>server.once('error',reject).listen(0,'127.0.0.1',resolve))
  try {
    const config={providers:{local:{api:'openai-completions',baseUrl:'http://127.0.0.1:'+server.address().port+'/v1',apiKey:'fixture',models:[{id:'fixture'}]}}}
    fs.writeFileSync(path.join(env.PI_CODING_AGENT_DIR,'models.json'),JSON.stringify(config))
    const goal=skill==='work'?'Draft an invitation for Friday. Do not send it.':'Help me check my Friday invitation.'
    const result=await hostRun(['--offline','--no-tools','--no-session','--no-extensions','--no-context-files','--no-mcp','--provider','local','--model','fixture','-p','/skill:'+skill+' '+goal])
    assert.match(result,/Offline check passed/)
    assert.ok(prompt.includes(goal))
    assert.ok(prompt.includes(skill==='work'?'## Run the loop':'## Choose the next step'),'missing skill instructions')
    assert.ok(!prompt.includes(skill==='work'?'## Choose the next step':'## Run the loop'))
    console.log('PASS standalone',skill,'without WorkTutor, account, MCP or task store')
  } finally { server.close() }
}

async function main(){
  const selected=process.argv.slice(2)
  for (const host of selected.length?selected:Object.keys(tests).filter(h=>h!=='skills'||process.env.SKILLS_BIN)){
    assert.ok(Object.hasOwn(tests,host))
    await check(host,tests[host])
    if(host==='pi') for(const skill of skills) await check('pi',ctx=>standalone(skill,ctx))
  }
}
main().catch(e=>{console.error(e.message.slice(0,900));process.exitCode=1})
