// Run by selfhost.py only, with a temporary account and disposable database.
import assert from 'node:assert/strict'
import {spawn} from 'node:child_process'
import {once} from 'node:events'
import {existsSync,readFileSync} from 'node:fs'
import {createRequire} from 'node:module'
import {resolve} from 'node:path'
import {setTimeout as delay} from 'node:timers/promises'

const [addr,data,current,previous,selected,base]=process.argv.slice(2)
assert(existsSync('/.dockerenv') && import.meta.url==='file:///review-change.mjs')
assert.match(addr,/^127\.0\.0\.1:\d+$/)
assert.match(data,/^\/tmp\/cosolve-cycle-[\w-]+\/state$/)
const {chromium}=createRequire(resolve('package.json'))('playwright')
const url='http://'+addr
const password=readFileSync(0,'utf8')
const browser=await chromium.launch({headless:true})
let service
async function boot(binary,commit) {
  service=spawn(binary,['-data',data,'-listen',addr],{stdio:['ignore','inherit','inherit']})
  for(let retry=0;retry<100;retry++){
    assert.equal(service.exitCode,null)
    const health=await fetch(url+'/health').catch(()=>null)
    if(health?.ok){
      assert.equal((await health.json()).version,commit.slice(0,12))
      return
    }
    await delay(100)
  }
  throw Error('Service did not become ready')
}
async function stop(){
  if(!service || service.exitCode!==null || service.signalCode!==null)return
  const done=once(service,'close')
  service.kill()
  await done
}
try {
  await boot(current,selected)
  const page=await browser.newPage({viewport:{width:1440,height:970}})
  const errors=[]
  page.on('pageerror',e=>errors.push(e.message))
  const login=await page.request.post(url+'/api/login',{data:{user:'test',password}})
  assert(login.ok(),await login.text())
  await page.goto(url+'/#1/1/1/0/0')
  await page.locator('main h1').first().waitFor()
  const details=page.locator('main details.technical').first()
  if(await details.count()){
    assert.equal(await page.locator('main .review').count(),0)
    await details.locator('summary').first().click()
  }
  // A patch for the review UI may itself contain all the labels we want.
  // Check rendered text, never the source inside a collapsed diff or log.
  const onScreen=commit=>page.waitForFunction(id=>{
    const text=document.querySelector('main')?.innerText||''
    return text.split('\n').some(line=>/运行版|运行服务|当前服务/.test(line) && line.includes(id))
  },commit.slice(0,12),{timeout:18000})
  await onScreen(selected)
  await stop()
  await boot(previous,base)
  const response=await page.waitForResponse(async r=>r.url()===url+'/api/state' && r.ok() &&
      (await r.json()).version===base.slice(0,12),{timeout:18000})
  const state=await response.json()
  assert.equal(state.applications.at(-1).stage,'applied')
  assert.equal(state.snapshots.at(-1).oid,selected)
  console.log('Service reports',state.version,'after change, selected commit',selected)
  try {
    await onScreen(base)
  } catch (error) {
    const lines=(await page.locator('main').innerText()).split('\n')
    console.error('Visible service status',lines.filter(l=>/运行版|运行服务|当前服务/.test(l)))
    throw error
  }
  assert.deepEqual(errors,[])
  console.log('PASS same-page service change with the original receipt intact')
} finally {
  await stop()
  await browser.close()
}
