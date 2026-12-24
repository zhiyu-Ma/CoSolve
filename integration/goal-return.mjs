// node integration/goal-return.mjs /path/to/collab <12-character-version> [browser-executable]
// Test another build from the same working folder as this script.
// Keep user changes out of this test; only a fresh temporary database and accounts.
import {randomBytes,randomUUID} from 'node:crypto'
import {strict as assert} from 'node:assert'
import {mkdtempSync,writeFileSync,mkdirSync} from 'node:fs'
import {resolve,join} from 'node:path'
import {devNull} from 'node:os'
import {once} from 'node:events'
import net from 'node:net'
import {spawn,spawnSync} from 'node:child_process'
import {setTimeout as sleep} from 'node:timers/promises'
import {chromium} from 'playwright'
const [executable,version,executablePath]=process.argv.slice(2)
assert(executable,'Provide an isolated test executable and its version')
assert.match(version,/^[0-9a-f]{12}$/)
const bin=resolve(executable)
mkdirSync('.local',{recursive:true})
const temp=mkdtempSync(resolve('.local/return-'+version+'-'))
const config=join(temp,'trial.json')
writeFileSync(config,JSON.stringify({targets:{},profiles:{}}))
const env={...process.env,COLLAB_CONFIG:config,GIT_CONFIG_GLOBAL:devNull,GIT_CONFIG_NOSYSTEM:'1'}
const args=['-data',join(temp,'isolated')]
const out=join(temp,'screens')
mkdirSync(out)
console.log('Screenshots',out)
const pw=randomBytes(20).toString('base64url')
const names=['林乔','周然']
for(const user of names){
 const init=spawnSync(bin,[...args,'-user',user],{cwd:temp,env,input:pw+'\n',windowsHide:true})
 assert.equal(init.status,0,init.stderr?.toString())
}
const sock=net.createServer()
sock.listen(0,'127.0.0.1')
await once(sock,'listening')
const addr='127.0.0.1:'+sock.address().port
await new Promise(resolve=>sock.close(resolve))
const url='http://'+addr
const service=spawn(bin,[...args,'-listen',addr],{cwd:temp,env,windowsHide:true,stdio:'inherit'})
let browser,page
try{
 let healthy=false
 for(let k=0;k<130;k++){
   const r=await fetch(url+'/health').catch(()=>null)
   if(r?.ok){assert.equal((await r.json()).version,version);healthy=true;break}
   assert.equal(service.exitCode,null,'Test service exited before becoming ready')
   await sleep(250)
 }
 assert(healthy,'Test service did not report its expected version')
 browser=await chromium.launch({headless:true,executablePath,timeout:120000})
 page=await browser.newPage({viewport:{width:1440,height:970}})
 page.setDefaultTimeout(18000)
 const failures=[]
 page.on('pageerror',e=>failures.push(e.message))
 const post=async(op,data={})=>{
   const r=await page.request.post(url+'/api/'+op,{data})
   assert(r.ok(),op+' returned HTTP '+r.status())
   return r.json()
 }
 const login=user=>post('login',{user,password:pw})
 const state=()=>post('state',{project:1})
 const command=async(action,issue=0,params={})=>{
   const version=issue?(await state()).issues.find(r=>r.id===issue).version:0
   return {project:1,action,issue,version,command:randomUUID(),reason:'双端浏览器核验',...params}
 }
 const act=async(action,issue,params)=>post('do',await command(action,issue,params))
 const project=name=>post('do',{action:'project',name,command:randomUUID()})
 const goal=async title=>(await act('goal',0,{title,person:1,criteria:'重新打开目标可以接着工作。'})).issue
 const child=async(parent,title)=>(await act('child',parent,{title,person:1,criteria:'有据可查。'})).issue
 const shot=async name=>{
   await page.waitForTimeout(380)
   const size=await page.evaluate(()=>[innerWidth,document.documentElement.scrollWidth,document.querySelector('main')?.clientWidth,document.querySelector('main')?.scrollWidth])
   await page.screenshot({path:join(out,name+'.png')})
   console.log('screenshot',name,size)
   assert(size[0]>=size[1]&&size[2]>=size[3])
 }
 const showRecap=async()=>{
   await page.locator('main .recap').waitFor({state:'attached'})
   const summary=page.locator('details.local-map:not([open]) > summary')
   if(await summary.count())await summary.click()
   await page.locator('main .recap').waitFor()
 }
 const open=async(id,title)=>{
   await page.goto(url+'/#1/1/'+id+'/0/0')
   await page.locator('main h1').filter({hasText:title}).waitFor()
   await showRecap()
 }
 // One grandchild is waiting, a resolved sibling has a pending result, and another goal is unrelated.
 await login(names[0])
 await project('CoSolve · 交接验证')
 await act('member',0,{name:names[1]})
 const home='让 CoSolve 持续开发和验证自身'
 const root=await goal(home)
 const mid=await child(root,'改进使用体验')
 const waiting=await child(mid,'检查手机和桌面重新打开的表现')
 const reviewed=await child(root,'核对升级前后的服务状态')
 const elsewhere=await goal('独立的另一个目标')
 const other=await child(elsewhere,'另一个目标内的变更')
 await act('report_progress',other,{reason:'无关的其他目标信息'})
 const ref='双端实测'
 const kind='baseline_ready'
 const sleepSub=await act('subscribe',waiting,{source:'external',ref,event_kind:kind,once:1,mode:'wake'})
 const reason='等待手机和桌面实测。收到双端实测就绪后继续检查首屏。'
 const next=Math.trunc(Date.now()/1000)+5400
 await act('report_progress',waiting,{reason,next})
 await act('save_note',waiting,{kind:'overview',key:'overview',body:reason,evidence:'实测批次 17'})
 const ordinary=await command('send_feedback',mid,{origin:root,reason:'普通进展反馈，不需要人工决定'})
 assert.equal((await post('do',ordinary)).event,(await post('do',ordinary)).event)
 const {request}=await act('save_note',reviewed,{kind:'artifact',key:'升级验证',body:'版本切换后已刷新，历史记录保留。',evidence:'切换记录 21'})
 await act('resolve',reviewed)
 const before=await state()
 assert.equal(before.requests.filter(r=>r.stage==='open'&&r.recipient_id===1).length,1)
 assert.equal(before.requests.find(r=>r.id===request).issue_id,reviewed)
 const ready=async()=>{
    const event=await command('external',0,{ref,event_kind:kind,reason:'双端实测已就绪'})
    const eventId=(await post('do',event)).event
    assert.equal((await post('do',event)).event,eventId)
    await act('handle',waiting,{event:eventId})
    await act('report_progress',waiting,{reason:'双端证据已收到，继续回归测试。'})
    const s=await state()
    assert.equal(s.deliveries.filter(d=>d.receiver_id===waiting&&d.event_id===eventId).length,1)
    assert(s.subscriptions.find(t=>t.id===sleepSub.subscription).disabled_at)
    assert.equal(s.runs.length,0)
    return eventId
 }
 await open(root,home)
 await page.reload()
 await page.locator('main h1').filter({hasText:home}).waitFor()
 await showRecap()
 await shot('return')
 const recap=page.locator('.recap')
 const row=recap.locator('[data-issue="'+waiting+'"]')
 const mine=recap.locator('.my-request')
 const summary=recap.locator('.changes summary')
 const changes=recap.locator('.change')
 const read=recap.getByRole('button',{name:/确认已看/})
 const count=async()=>Number((await summary.innerText()).match(/(\d+) 条未确认/)[1])
 const mapNode=id=>recap.locator('[data-node="'+id+'"]')
 const choose=async id=>{
   const node=mapNode(id)
   if(await node.isVisible())await node.click()
   else await recap.getByLabel('定位问题',{exact:true}).selectOption(String(id))
   await recap.locator('[data-issue="'+id+'"]').waitFor()
   assert.equal(await node.getAttribute('aria-pressed'),'true')
 }
 const showWait=async()=>{
   await choose(waiting)
   const toggle=row.locator('details:not([open]) summary').filter({hasText:'负责人进展'})
   if(await toggle.count())await toggle.first().click()
 }
 const reenter=async()=>{
   await page.reload()
   await showRecap()
   await showWait()
 }
 const verifyWait=async()=>{
   await showWait()
   const ids=await recap.locator('[data-node]').evaluateAll(nodes=>nodes.map(n=>Number(n.dataset.node)))
   assert(ids.includes(waiting)&&!ids.includes(other)&&!ids.includes(elsewhere))
   const available=await recap.getByLabel('定位问题',{exact:true}).locator('option').evaluateAll(options=>options.map(o=>Number(o.value)).filter(Boolean))
   assert.deepEqual(available.sort(),[root,mid,reviewed,waiting].sort())
   for(const id of [root,mid,reviewed,waiting])await choose(id)
   assert.equal(await recap.locator('[data-issue]').count(),1)
   assert(!(await recap.innerText()).includes('其他目标信息'))
   assert.equal(await mine.count(),1)
   assert((await mine.innerText()).includes('版本切换后已刷新'))
   assert((await row.innerText()).includes(reason))
   const wake=row.locator('details:not([open]) > summary').filter({hasText:'唤醒条件'})
   if(await wake.count())await wake.click()
   assert.match(await row.innerText(),/唤醒条件.*双端实测.*baseline_ready.*一次/)
   assert.match(await row.innerText(),/下次反馈 \d/)
 }
 await verifyWait()
 const original=await count()
 assert.equal(original,10)
 await page.setViewportSize({width:390,height:844})
 await reenter()
 await verifyWait()
 await shot('waiting-mobile')
 await mine.click()
 await page.waitForURL(url+'/#1/0/'+reviewed+'/0/'+request)
 await open(root,home)
 assert.equal(await count(),original)
 await showWait()
 await summary.click()
 await changes.first().waitFor()
 assert.equal(await changes.count(),original)
 assert.equal(await changes.filter({hasText:'普通进展反馈'}).count(),1)
 const initialIds=await changes.evaluateAll(list=>list.map(row=>row.dataset.event))
 assert.equal(new Set(initialIds).size,initialIds.length)
 await shot('read-mobile')
 // Deliver the same signal twice while the first ten items are open.
 // Confirmation must leave all later events unread and keep the request open.
 const signal=await ready()
 await row.getByText('双端证据已收到',{exact:false}).first().waitFor({timeout:30000,state:'attached'})
 await showWait()
 await row.getByText('双端证据已收到',{exact:false}).first().waitFor()
 assert(!(await row.innerText()).includes(reason))
 assert.equal(await row.locator('.condition').count(),0)
 assert.deepEqual(await changes.evaluateAll(list=>list.map(row=>row.dataset.event)),initialIds)
 const updated=await count()
 assert(updated>original)
 await read.click()
 await reenter()
 assert.equal(await count(),updated-original)
 assert.equal(await mine.count(),1)
 await shot('awake-mobile')
 await summary.click()
 await changes.first().waitFor()
 assert.equal(await changes.count(),updated-original)
 assert.equal(await recap.locator('[data-event="'+signal+'"]').count(),1)
 assert.equal(await changes.filter({hasText:'普通进展反馈'}).count(),0)
 await page.setViewportSize({width:1440,height:970})
 await shot('after-wake')
 await read.click()
 await reenter()
 assert.equal(await count(),0)
 assert.equal(await mine.count(),1)
 // Neither opening another goal nor changing members should share a reading position.
 await open(elsewhere,'独立的另一个目标')
 assert(await count()>0)
 assert.equal(await mine.count(),0)
 assert.equal(await row.count(),0)
 await open(root,home)
 assert.equal(await count(),0)
 await post('logout')
 await login(names[1])
 await reenter()
 assert.equal(await mine.count(),0)
 assert.equal(await count(),updated)
 await shot('other-user')
 await post('logout')
 await login(names[0])
 await reenter()
 assert.equal(await count(),0)
 const after=await state()
 assert.equal(after.requests.filter(r=>r.stage==='open'&&r.recipient_id===1).length,1)
 assert.equal(after.requests.find(r=>r.id===request).stage,'open')
 assert.equal(after.runs.length,0)
 assert.deepEqual(failures,[])
 console.log('PASS return',version,'desktop, mobile, nested progress, one request, one notification, one wake',signal)
 console.log('PASS frozen batch',original,'incoming',updated-original,'read state member 1 = 0, member 2 =',updated,'open request unchanged, no runs')
} catch(e){
 await page?.screenshot({path:join(out,'error.png')}).catch(()=>{})
 throw e
} finally {
 await browser?.close()
 if(service.exitCode===null&&service.signalCode===null){const exit=once(service,'close');service.kill();await exit}
}
