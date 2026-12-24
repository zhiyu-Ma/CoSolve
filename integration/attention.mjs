// npm run check:desktop builds the current checkout and exercises all three desktop views.
// node integration/attention.mjs /path/to/collab <12-character-version> [browser-executable]
// Test another build from the same working folder as this script.
// Keep user changes out of this test; only a fresh temporary database and accounts.
import {randomBytes,randomUUID} from 'node:crypto'
import {strict as assert} from 'node:assert'
import {existsSync,mkdtempSync,writeFileSync,mkdirSync,unlinkSync} from 'node:fs'
import {resolve,join} from 'node:path'
import {devNull} from 'node:os'
import {once} from 'node:events'
import net from 'node:net'
import {execFileSync,spawn,spawnSync} from 'node:child_process'
import {setTimeout as sleep} from 'node:timers/promises'
import {chromium} from 'playwright'
const [executable,revision,browserPath]=process.argv.slice(2)
const desktop=executable==='--desktop'
const version=desktop?'dev':revision
if(!desktop){
 assert(executable,'Provide an isolated test executable and its version')
 assert.match(version,/^[0-9a-f]{12}$/)
}
const windows=process.platform==='win32'
const edge='C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
const executablePath=browserPath||process.env.BROWSER_PATH||(windows&&existsSync(edge)?edge:undefined)
mkdirSync('.local',{recursive:true})
const temp=mkdtempSync(resolve('.local/attention-'+version+'-'))
const bin=desktop?join(temp,windows?'check.exe':'check'):resolve(executable)
if(desktop){
 const localGo=resolve('.local/go/bin/go.exe')
 const local=windows&&existsSync(localGo)
 const env=local?{...process.env,GOPATH:resolve('.local/gopath'),GOCACHE:resolve('.local/cache')}:process.env
 execFileSync(local?localGo:'go',['build','-buildvcs=false','-o',bin,'.'],{env,stdio:'inherit',windowsHide:true})
}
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
 page.setDefaultTimeout(60000)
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
   return {project:1,action,issue,version,command:randomUUID(),reason:'值班通知复核',...params}
 }
 const act=async(action,issue,params)=>post('do',await command(action,issue,params))
 const project=name=>post('do',{action:'project',name,command:randomUUID()})
 const goal=async title=>(await act('goal',0,{title,person:1,criteria:'只提醒当班负责人。'})).issue
 const child=async(parent,title)=>(await act('child',parent,{title,person:1,criteria:'有据可查。'})).issue
 const shot=async name=>{
   await page.waitForTimeout(380)
   if(desktop)assert.equal(page.viewportSize().width,1440)
   const size=await page.locator('main, .relations').evaluate(area=>[
     innerWidth,document.documentElement.scrollWidth,area.clientWidth,area.scrollWidth
   ])
   await page.screenshot({path:join(out,name+'.png')})
   console.log('screenshot',name,size)
   assert(size[0]>=size[1]&&size[2]>0&&size[2]>=size[3])
 }
 const home=async()=>{
   await page.goto(url+'/#1/0/0/0/0')
   await page.reload()
   await page.locator('main .priority').waitFor()
 }
 const badge=async n=>{
    const b=page.locator('header nav em')
    if(n)await b.filter({hasText:String(n)}).waitFor()
    else await b.waitFor({state:'detached'})
    assert.equal(n?Number(await b.innerText()):await b.count(),n)
 }
 const text=()=>page.locator('main').innerText()
 const knowledge=async()=>{
   await page.locator('header nav button').nth(2).click()
   await page.getByRole('searchbox').waitFor()
 }
 await login(names[0])
 await project('顾客服务')
 await act('member',0,{name:names[1]})
 const root=await goal('减少重复通知')
 const topic='多人值班时谁会收到通知'
 const owner=await child(root,topic)
 const prior='所有人都会收到消息。'
 const latest='现在只有当班负责人会收到提醒，其他同事仍可查阅记录。'
 const first=await act('save_note',owner,{kind:'overview',key:'overview',body:prior,context:'周末试行',evidence:'撤回依据4921'})
 const second=await act('save_note',owner,{kind:'overview',key:'overview',body:latest+' 运行命令 npm test，修改 web/first.ts 和 refs/heads/main。',context:'人员调换后',evidence:'完整依据4729'})
 assert.notEqual(first.note,second.note)
 await act('save_note',owner,{kind:'detail',key:'脚本验证',body:'技术日志 npm test 结果。',evidence:'检查批次197'})
 await act('resolve',owner)
 await act('redefine',owner,{title:topic,criteria:'值班表临时修改后也要正确通知。',scope:'工作日'})
 const archived=await child(root,'取消短信渠道')
 await act('save_note',archived,{kind:'overview',key:'overview',body:'短信会重复发送。',evidence:'发送记录576'})
 await act('terminate',archived)
 await act('send_feedback',owner,{origin:root,reason:'收到，谢谢。'})
 const alt=await child(root,'谁能查看历史')
 const ticket=await act('save_note',alt,{kind:'artifact',key:'说明',body:'拟开放最近七天的消息查阅。',evidence:'内部工单 Q-6280'})
 const when=await state()
 assert.equal(when.requests.filter(q=>q.stage==='open').length,1)
 await home()
 await badge(2)
 assert.equal(await page.locator('header nav button').count(),3)
 assert.doesNotMatch(await text(),/收到，谢谢|Q-6280|撤回依据|npm test/)
 assert.match(await text(),/拟开放最近七天/)
 await shot('personal')
 const work=page.getByLabel('切换待办',{exact:true})
 const options=await work.locator('option').evaluateAll(nodes=>nodes.map(el=>({text:el.textContent,value:el.value})))
 const review=options.find(n=>n.text.includes('复核'))
 assert(review)
 await work.selectOption(review.value)
 await page.getByRole('button',{name:'确认复核',exact:true}).waitFor()
 assert((await text()).includes(topic))
 const stale=page.url()
 await knowledge()
 assert((await text()).includes(latest),'a human sentence was discarded along with adjacent command output')
 assert.match(await text(),/复核/)
 assert.doesNotMatch(await text(),/所有人都会收到消息|npm test|完整依据4729|first\.ts|refs\/heads|技术日志/)
 assert.equal((await text()).split(latest).length-1,1)
 const search=page.getByRole('searchbox')
 if(!desktop)await page.setViewportSize({width:320,height:680})
 await shot('new-conclusion')
 for(const q of ['撤回依据4921','周末试行','所有人都会收到','检查批次197']){
   await search.fill(q)
   assert((await text()).includes(topic))
   assert((await text()).includes(latest),'searching history replaced the current judgment')
 }
 await search.fill('发送记录576')
 assert.match(await text(),/短信/)
 assert.match(await text(),/终止/)
 assert(!(await text()).includes(latest))
 await shot('archive')
 await search.fill('无匹配的随机内容')
 assert(!(await text()).includes(topic))
 if(desktop){
   await page.getByRole('button',{name:'关系图',exact:true}).click()
   await page.locator('.map-inspector').waitFor()
   await page.locator('.map-switch button[aria-pressed=true]').filter({hasText:'管理树'}).waitFor()
   await shot('tree')
   await page.getByRole('button',{name:'依赖网',exact:true}).click()
   await page.locator('.map-switch button[aria-pressed=true]').filter({hasText:'依赖网'}).waitFor()
   await shot('dependencies')
   console.log('PASS desktop inbox, knowledge, management tree and dependency graph')
 }
 await post('logout')
 await login(names[1])
 await home()
 await badge(0)
 assert(!(await text()).includes(topic))
 await post('logout')
 await login(names[0])
 await home()
 await badge(2)
 const before=await state()
 for(const k of ['requests','notes','grants','selections','applications'])assert.deepEqual(before[k],when[k])
 await page.goto(stale)
 await page.getByRole('button',{name:'确认复核',exact:true}).click()
 await page.locator('dialog textarea').fill('复核调整后的值班表。')
 await page.locator('dialog .primary').click()
 await page.locator('dialog').waitFor({state:'hidden'})
 await badge(1)
 await page.goto(stale)
 await page.reload()
 await page.locator('.expired').waitFor()
 assert.equal(await page.getByRole('button',{name:'确认采用',exact:true}).count(),0)
 const after=await state()
 assert.equal(after.requests.find(r=>r.id===ticket.request).stage,'open')
 assert.equal(after.issues.find(i=>i.id===owner).resolved_rev,2)
 assert.deepEqual(failures,[])
 console.log('PASS mixed human and technical text, no repeated history, search by prior evidence, context and terminated issue')
 console.log('PASS two users, stale conclusion + decision = two tasks, no side effects, recheck removes only its own task, closed link read-only')
} catch(e){
 await page?.screenshot({path:join(out,'error.png')}).catch(()=>{})
 throw e
} finally {
 await browser?.close()
 if(service.exitCode===null&&service.signalCode===null){const exit=once(service,'close');service.kill();await exit}
 if(desktop)unlinkSync(bin)
}
