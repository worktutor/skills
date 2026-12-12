// Run with node --test test/compatibility/work-orders.test.mjs.
// Set WT_TEST_BIN to an absolute worktutor path to exercise the example locally.
// Static checks guard the written rules. Run the prompts on a host separately.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, isAbsolute } from 'node:path'
import { execFileSync } from 'node:child_process'

const read = path => readFileSync(new URL('../../skills/work/' + path, import.meta.url), 'utf8')
const skill = read('SKILL.md').replace(/\s+/g, ' ')
const spec = read('references/task.md')
const route = read('references/worktutor-tasks.md')
const rules = route.replace(/\s+/g, ' ')
const example = JSON.parse(route.split('```json')[1].split('```')[0])

test('Draft a summary here. A binding alone permits no CLI call.', () => {
  assert.match(skill, /For ordinary work, skip this section\. Do not check for .*worktutor.* because a folder has a binding\./)
  assert.match(spec, /Jidoka Work System Work Order/)
  assert.match(skill, /with or without a task manager/)
})

test('Track and draft this summary. With no WorkTutor command, do only the independent work.', () => {
  assert.match(skill, /If `worktutor` is unavailable, continue work that you can do from the request alone/)
  assert.match(rules, /Do not start work that needs a missing task or claim/)
  assert.match(rules, /Never fall back to another queue/)
})

test('Show this order. A read request permits no write.', () => {
  assert.match(skill, /A request to inspect a task permits only a read/)
  const row = route.split('\n').find(line => line.startsWith('| Inspect a task'))
  assert.match(row, /worktutor show ID --json/)
  assert.doesNotMatch(row, /worktutor (add|update|prepare|start|next|close|submit)/)
})

test('Save this idea. Stop after capture.', () => {
  const row = route.split('\n').find(line => line.startsWith('| Capture an idea'))
  assert.match(row, /worktutor add .*Stop at `captured`/)
  assert.doesNotMatch(row, /worktutor (prepare|start|submit|close)/)
})

test('Track and do this comparison. Return evidence and wait for acceptance.', () => {
  for (const required of ['worktutor prepare ID --file - --json', 'worktutor start ID --json',
    'worktutor submit ID --evidence', 'only after explicit acceptance', 'Never send task data to lesson progress']) {
    assert.ok(rules.includes(required), required)
  }
  assert.equal(example.acceptor, 'Coordinator')
  assert.match(example.verifier, /self-check/)
})

const bin = process.env.WT_TEST_BIN
test('CLI round trip for the example in the skill', { skip: !bin }, t => {
  assert.ok(isAbsolute(bin))
  const cwd = mkdtempSync(join(tmpdir(), 'work-order-'))
  t.after(() => rmSync(cwd, {recursive: true, force: true}))
  const run = (args, input, env) => JSON.parse(execFileSync(bin, [...args, '--json'], {
    cwd, input, encoding: 'utf8', env: {HOME: cwd, USERPROFILE: cwd, WT_HOME: join(cwd,'.worktutor'), WT_MODE: 'local', WT_AGENT: example.assignee, ...env}
  }))
  assert.deepEqual(Object.keys(run(['prepare','--template'])).sort(), Object.keys(example).sort())
  const task = run(['add', 'Compare quotes'])
  assert.equal(task.status, 'captured')
  assert.deepEqual(run(['ready']), [])
  const order = run(['prepare', task.id, '--file', '-'], JSON.stringify(example))
  assert.equal(order.check, example.quality)
  assert.equal(order.limits, example.limits)
  assert.equal(run(['ready'])[0].id, task.id)
  const {claim} = run(['start', task.id])
  const result = run(['submit', task.id, '--evidence', 'Example only'], undefined, {WT_CLAIM: claim})
  assert.equal(result.status, 'review')
  assert.equal(run(['review'])[0].id, task.id)
  assert.equal(JSON.stringify(run(['history', task.id])).includes(claim), false)
})

test('Resume one order without expanding scope or inferring ownership.', () => {
  for (const rule of ['worktutor prime ID --json','worktutor prime --project UUID --json',
    'only with a valid private claim','Never substitute the global recap',
    'worktutor tree ID --json', 'worktutor ready ID --project UUID --json',
    'worktutor next ID --project UUID --claim --json','worktutor note ID']) assert.ok(rules.includes(rule),rule)
  assert.match(skill,/A brief grants no claim/)
})

test('The owner chooses one list. Online work stays separate from public lessons.', () => {
  assert.match(rules,/explicit online request/)
  assert.match(rules,/worktutor online context --json/)
  assert.match(rules,/Never read the connection file/)
  const tutor=readFileSync(new URL('../../skills/tutor/SKILL.md',import.meta.url),'utf8').replace(/\s+/g,' ')
  assert.match(tutor,/worktutor tutor 1 --json/)
  assert.match(tutor,/continue with local guidance/)
  assert.match(tutor,/Never send a project, prompt, task, transcript or work result/)
})
