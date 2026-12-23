import {chromium} from 'playwright'
import {verifyGraphs} from './graphs.mjs'
import {verifyDelegation} from './development.mjs'
import {mkdtempSync,mkdirSync,existsSync,rmSync,writeFileSync,readdirSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join,resolve,dirname,basename} from 'node:path'
import {spawn,spawnSync} from 'node:child_process'
import {randomUUID,randomBytes} from 'node:crypto'
import {strict as assert} from 'node:assert'
import net from 'node:net'
import {once} from 'node:events'
const dir=mkdtempSync(join(tmpdir(),'cosolve-browser-'))
const binary=process.env.COLLAB_BIN||resolve('collab')
const portServer=net.createServer()
portServer.listen(0,'127.0.0.1')
await once(portServer,'listening')
const port=portServer.address().port
portServer.close()
const addr='127.0.0.1:'+port
const url='http://'+addr
const password=randomBytes(18).toString('hex')
const env={...process.env,COLLAB_CONFIG:join(dir,'test.json')}
const repo=join(dir,'test.git')
assert.equal(spawnSync('git',['init','--bare',repo]).status,0)
writeFileSync(env.COLLAB_CONFIG,JSON.stringify({profiles:{fixture:{image:'fixture'}},targets:{sandbox:{project:1,repo,branch:'refs/heads/main'}}}))
const args=['-data',dir]
for(const user of ['林乔','周然']){
 const r=spawnSync(binary,[...args,'-user',user],{env,input:password+'\n'})
 assert.equal(r.status,0,r.stderr?.toString())
}
const child=spawn(binary,[...args,'-listen',addr],{env,stdio:'inherit'})
const wait=ms=>new Promise(r=>setTimeout(r,ms))
const edge='C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe'
const dest=process.env.SHOTS||'reports/screens'
mkdirSync(dest,{recursive:true})
let browser
try{
 for(let n=0;n<180;n++){
  try{console.log(await (await fetch(url+'/health')).json());break}catch{await wait(500)}
 }
 browser=await chromium.launch({executablePath:existsSync(edge)?edge:undefined,headless:true,timeout:180000})
 const errors=[]
 async function login(name){
  const p=await browser.newPage({viewport:{width:1360,height:920}})
  p.setDefaultTimeout(90000)
  p.on('pageerror',e=>errors.push(e.message))
  await p.goto(url)
  await p.getByLabel('本机账号').fill(name)
  await p.getByLabel('密码').fill(password)
  await p.getByRole('button',{name:'登录',exact:true}).click()
  await p.locator('header').waitFor()
  return p
 }
 const a=await login('林乔')
 const click=(p,text)=>p.getByRole('button',{name:text,exact:true}).first().click()
 const shot=async(p,name)=>{
  await p.waitForTimeout(250)
  await p.screenshot({path:join(dest,name+'.png'),fullPage:false,timeout:120000})
  console.log('screen',name,p.url())
 }
 const api=async(p,op,data={})=>{
   // A checkout and an import may each contain several 90s Git operations.
   const r=await p.request.post(url+'/api/'+op,{data,timeout:240000})
  assert.equal(r.ok(),true,await r.text())
  return r.json()
 }
 async function act(p,action,issue=0,params={}){
  const state=await api(p,'state')
  const version=state.issues?.find(i=>i.id===issue)?.version||0
  return api(p,'do',{project:1,command:randomUUID(),action,issue,version,reason:'核对回放证据',...params})
 }
 const reload=async p=>{await p.reload();await p.locator('header').waitFor()}
 const cancel=p=>click(p,'取消')
 const confirm=async p=>{await p.locator('dialog .primary').click();await p.locator('dialog').waitFor({state:'hidden'})}
 await shot(a,'00-empty')
 await click(a,'新建项目')
 await a.locator('dialog input').fill('推理服务平台')
 await confirm(a)
 await a.getByText('先创建一个目标').waitFor()
 await act(a,'member',0,{name:'周然'})
 await a.locator('aside').getByText('新建目标').click()
 await a.getByLabel('问题标题').fill('降低推理延迟')
 await a.getByLabel('解决标准').fill('相同负载下将首字延迟 P95 降到 800 ms 以下，吞吐量不下降。')
 await shot(a,'03-goal')
 await confirm(a)
 await a.getByRole('heading',{name:'降低推理延迟'}).waitFor()
 await act(a,'child',1,{title:'优化请求路由',criteria:'复测同等负载下的尾延迟',person:1})
 await act(a,'child',1,{title:'验证长上下文首字延迟',criteria:'验证长上下文请求的 P95 与目标差距，给出可复现记录。',person:2})
 await act(a,'report_progress',1,{reason:'路由实验已结束，缓存命中率提升到 71%。长上下文场景仍需复测。'})
 await act(a,'save_note',1,{kind:'overview',key:'overview',body:'缓存命中时 P95 降至 746 ms。长上下文仍有 932 ms，需单独验证。',context:'固定负载，单机 32 并发',evidence:'实验记录 R-62'})
 await act(a,'save_note',2,{kind:'artifact',key:'路由对照实验',body:'固定回放下 P95 从 910 ms 降至 774 ms，吞吐量持平。',evidence:'实验记录 R-64'})
 await reload(a)
 await shot(a,'02-tree')
 await click(a,'报告进展')
 await a.locator('dialog textarea').fill('已解决')
 await shot(a,'04-feedback')
 await confirm(a)
 assert.equal((await api(a,'state')).issues[0].state,'active')
 const b=await login('周然')
 await b.locator('.decision').waitFor()
 await shot(b,'01-invite')
 await click(b,'接受负责')
 await b.locator('dialog textarea').fill('由我负责长上下文的隔离回放')
 await confirm(b)
 await a.getByText('待我处理',{exact:false}).first().click()
 await a.locator('.decision').waitFor()
 await click(a,'确认采用')
 await a.locator('dialog textarea').fill('同一回放条件下验证达到预期，保留这版实验结论。')
 await shot(a,'05-adoption')
 await confirm(a)
 await act(a,'register',0,{ref:'sandbox'})
 await act(b,'request_grant',3,{environment:1,operation:'apply',resource:'refs/heads/main',reason:'将复测结果提交到演示分支，仅限本次回放。'})
 await reload(a)
 await click(a,'确认授予')
 await a.locator('dialog textarea').fill('只允许向指定分支应用已选定的成果。')
 await shot(a,'06-grant')
 await confirm(a)
 assert.equal((await api(b,'state')).grants[0].valid,1)
 await click(a,'认知检索')
 await a.getByPlaceholder('搜索标题、判断、适用条件或提交号').fill('缓存')
 await shot(a,'07-search')
 await a.locator('.hit').first().click()
 await a.locator('article').first().waitFor()
 await shot(a,'08-knowledge')
 await click(a,'环境与订阅')
 await click(a,'添加订阅')
 await shot(a,'09-subscription')
 await cancel(a)
 await click(a,'项目设置')
 await shot(a,'10-settings')
 await b.setViewportSize({width:390,height:844})
 await click(b,'目标与问题')
 await shot(b,'mobile')
 assert.equal(await b.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
 // Return to a real goal with a nested, one-shot subscription.
 const leaf=(await act(a,'child',2,{title:'核对双端样本',criteria:'记录双端结果',person:1})).issue
 const signal={ref:'return-review',event_kind:'baseline_ready'}
 await act(a,'subscribe',leaf,{source:'external',mode:'wake',once:1,...signal})
 const goal=async p=>{
   await p.goto(url+'/#1/1/1/0/0')
   await reload(p)
   await p.locator('.recap').waitFor({timeout:8000})
   return p.locator('.recap')
 }
 const desktop=await goal(a)
 const row=desktop.locator('[data-issue="'+leaf+'"]')
 assert.equal(await row.locator('.progress').count(),0)
 assert.match(await row.innerText(),/唤醒条件/)
 await act(a,'report_progress',leaf,{reason:'等待双端采样完成再复测'})
 await reload(a)
 assert.match(await row.innerText(),/等待双端采样完成再复测/)
 assert.match(await row.innerText(),/return-review.*baseline_ready/)
 assert.match(await row.innerText(),/下次反馈/)
 await desktop.locator('.changes summary').click()
 const seen=desktop.locator('.change').first()
 const first=await seen.getAttribute('data-event')
 await desktop.getByRole('button',{name:/确认已看/}).click()
 await reload(a)
 // Simulate a shared browser's reading positions without copying session data.
 const positions=await a.evaluate(()=>Object.entries(localStorage).filter(([k])=>k.startsWith('cosolve.read.')))
 assert.ok(positions.length)
 await b.evaluate(entries=>entries.forEach(([k,v])=>localStorage.setItem(k,v)),positions)
 const mobile=await goal(b)
 assert.match(await mobile.innerText(),/等待双端采样完成再复测/)
 await mobile.locator('.changes summary').click()
 await mobile.locator('.change').first().waitFor()
 assert.equal(await mobile.locator('[data-event="'+first+'"]').count(),1)
 assert.ok(await b.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
 await desktop.locator('.changes summary').click()
 await desktop.locator('.change').first().waitFor()
 assert.equal(await desktop.locator('[data-event="'+first+'"]').count(),0)
 const input={...signal,command:randomUUID(),reason:'双端采样完毕'}
 const ready=await act(a,'external',0,input)
 assert.equal((await act(a,'external',0,input)).event,ready.event)
 await row.getByText('已触发 #'+ready.event,{exact:false}).waitFor({timeout:20000})
 assert.ok(!(await row.innerText()).includes('等待双端采样完成再复测'))
 assert.equal(await desktop.locator('[data-event="'+ready.event+'"]').count(),0)
 await desktop.getByRole('button',{name:/确认已看/}).click()
 await reload(a)
 await desktop.locator('.changes summary').click()
 await desktop.locator('.change').first().waitFor()
 assert.equal(await desktop.locator('[data-event="'+ready.event+'"]').count(),1)
 assert.equal(await desktop.locator('[data-event="'+first+'"]').count(),0)
 await reload(b)
 assert.match(await mobile.innerText(),/已触发 #/)
 assert.ok(await b.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
 console.log('goal return: nested progress, shared browser, reload, duplicate wake',ready.event)
 await act(a,'project',0,{name:'独立项目'})
 assert.equal((await api(b,'state')).projects.length,1)
 const denied=await b.request.post(url+'/api/do',{data:{action:'settings',project:1,command:randomUUID(),seconds:60}})
 assert.equal(denied.status(),409)
 await act(a,'assign',3,{person:1})
 await act(a,'disable',0,{person:2})
 const stale=await b.request.post(url+'/api/state',{data:{project:1}})
 assert.equal(stale.status(),409)
 await act(a,'settings',0,{seconds:12})
 await act(a,'report_progress',1,{next:Math.floor(Date.now()/1000)+2})
 await a.goto(url+'/#1/0/0/0/0')
 async function process(kind,button,file){
   const decision=a.locator('.decision').filter({hasText:kind})
   await decision.waitFor({timeout:50000})
   await shot(a,file)
   await decision.getByRole('button',{name:button}).click()
   await a.locator('dialog textarea').fill('核实当前证据，追加观察一轮。')
   await confirm(a)
   console.log('processed',kind)
 }
 await process('待反馈','报告进展','11-reminder')
 await act(a,'report_progress',1,{next:Math.floor(Date.now()/1000)+2})
 await process('上层取舍','提交评价','12-escalation')
 await act(a,'resolve',1)
 await process('根问题评价','提交评价','13-evaluation')
 await reload(a)
 await click(a,'目标与问题')
 await click(a,'更多')
 await click(a,'重新打开')
 await a.locator('dialog .primary').click()
 await a.locator('dialog .error').waitFor()
 await shot(a,'14-error')
 await cancel(a)
 // Prove that accepting a Git result and granting permission leave main untouched.
 const git=(cwd,...args)=>{
   const r=spawnSync('git',['-c','user.name=UI test','-c','user.email=test@example.invalid','-c','core.hooksPath='+join(dir,'no-hooks'),...args],{cwd,encoding:'utf8'})
   assert.equal(r.status,0,r.stderr)
   return r.stdout.trim()
 }
 const seed=join(dir,'seed')
 mkdirSync(seed)
 git(seed,'init','-b','main')
 git(seed,'commit','--allow-empty','-m','base')
 git(seed,'push',repo,'main')
 const head=()=>git(repo,'rev-parse','refs/heads/main')
 const base=head()
 console.log('Git workspace at',base)
 await act(a,'workspace',2,{environment:1,mode:'write'})
 const work=join(dir,'work',readdirSync(join(dir,'work'))[0])
 writeFileSync(join(work,'review.txt'),'Approved change\n')
 git(work,'add','review.txt')
 git(work,'commit','-m','review')
 const evidence=git(work,'rev-parse','HEAD')
 const result=await act(a,'save_note',2,{kind:'artifact',key:'code',body:'更新回放记录',git:1,evidence})
 console.log('Sealed Git result',evidence)
 await goal(a)
 await desktop.locator('.my-request').filter({hasText:'成果取舍'}).click()
 await a.waitForURL(url+'/#1/0/2/0/'+result.request)
 await reload(a)
 await a.setViewportSize({width:1440,height:970})
 const panel=a.locator('.review')
 await panel.locator('.reference code').filter({hasText:base}).waitFor()
 const service=panel.locator('.service b')
 const adoption=a.getByRole('button',{name:'确认采用',exact:true})
 const bounds=await Promise.all([service,adoption,panel.locator('.candidate code'),panel.locator('.reference code'),panel.locator('.next b')].map(async l=>{
   await l.waitFor()
   const {y,height}=await l.boundingBox()
   return [y,y+height]
 }))
 console.log('1440x970 service and adopt bounds',bounds)
 assert.equal(await panel.locator('.candidate code').innerText(),evidence)
 assert.equal(await panel.locator('.reference code').innerText(),base)
 assert.match(await panel.locator('.service small').first().innerText(),/服务自报.*接收于.*\d+:\d+/)
 let tag='switch-10',reviews=0,finishReview
 const held=new Promise(resolve=>{finishReview=resolve})
 await a.route('**/api/review',async route=>{
   reviews++
   const response=await route.fetch()
   await held
   await route.fulfill({response,json:{...await response.json(),version:'stale-review'}})
 })
 await a.route('**/api/state',async route=>{
   const response=await route.fetch()
   await route.fulfill({response,json:{...await response.json(),version:tag}})
 })
 // First refresh with the original Git result still cached. Hold the next
 // manual read across rollback and return it after state has changed.
 for(const value of ['switch-10','rollback-10']){
   if(value==='rollback-10')await click(a,'重新核对分支')
   tag=value
   await panel.locator('.service b').filter({hasText:value}).waitFor({timeout:20000})
   assert.equal(await service.innerText(),'服务运行版 · '+value)
   assert.equal(reviews,value==='switch-10'?0:1)
   console.log('state',value,'service',await service.innerText(),'reviews',reviews)
 }
 finishReview()
 await panel.locator('.reference code').waitFor()
 assert.equal(await service.innerText(),'服务运行版 · rollback-10')
 await a.unroute('**/api/state')
 await a.unroute('**/api/review')
 assert.ok(bounds.every(([top,bottom])=>top>=0&&bottom<=970))
 assert.ok((await service.innerText()).includes(tag))
 assert.equal(reviews,1)
 await panel.locator('.diff summary').click()
 await a.getByText('+Approved change',{exact:true}).waitFor()
 assert.equal(await panel.locator('.reference code').innerText(),base)
 assert.match(await panel.locator('.next>b').innerText(),/待取舍.*林乔/)
 assert.match(await panel.innerText(),/尚未核实/)
 await shot(a,'15-review')
 await click(a,'确认采用')
 await a.locator('dialog textarea').fill('核对回放结果')
 await confirm(a)
 assert.equal(head(),base)
 await panel.locator('.next>b').filter({hasText:'待授权'}).waitFor()
 const continuation=a.locator('.continuation')
 async function measureStep(stage){
   const button=a.getByRole('button',{name:'核对授权与应用',exact:true})
   const points=[]
   for(const [width,height] of [[1440,970],[390,844]]){
     await a.setViewportSize({width,height})
     const status=continuation.locator('strong')
     assert.match(await status.innerText(),stage)
     const box=await button.boundingBox()
     assert.equal(await a.evaluate(()=>scrollY),0)
     assert.ok(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
     for(const control of [button,status]){
       assert.ok(await control.evaluate(el=>{
         const r=el.getBoundingClientRect()
         return r.top>=0&&r.bottom<=innerHeight&&el.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))
       }),await control.innerText())
     }
     console.log('step',width,box.y,box.y+box.height,await a.evaluate(()=>scrollY),await desktop.locator('.heading').first().innerText())
     points.push(box.y>=0&&box.y+box.height<=height)
   }
   assert.ok(points.every(Boolean),'操作入口应完整位于首屏')
 }
 assert.match(await desktop.locator('.heading').first().innerText(),/待我决定的请求 0/)
 await measureStep(/待授权/)
 await goal(a)
 await measureStep(/待授权/)
 await click(a,'核对授权与应用')
 await a.locator('dialog textarea').fill('仅允许本次演示分支')
 await confirm(a)
 assert.equal(head(),base)
 await panel.locator('.next>b').filter({hasText:'待应用'}).waitFor()
 await measureStep(/待应用/)
 await a.setViewportSize({width:1440,height:970})
 await click(a,'核对授权与应用')
 await a.getByLabel('预期旧提交').waitFor()
 await a.locator('dialog textarea').fill('确认写入隔离仓库')
 await a.locator('dialog pre').waitFor()
 await shot(a,'16-apply')
 let writes=0
 let release
 const delay=new Promise(resolve=>{release=resolve})
 await a.route('**/api/do',async route=>{
   writes++
   await delay
   await route.continue()
 })
 await confirm(a)
 try{
   await a.locator('.writing').filter({hasText:/已等待 [1-9]\d* 秒/}).waitFor({timeout:15000})
   assert.match(await continuation.innerText(),/正在写入/)
   await shot(a,'17-writing')
   await click(a,'核对授权与应用')
   assert.equal(await a.locator('dialog').count(),0)
   await click(a,'活动记录')
   await click(a,'当前进展')
 }finally{release()}
 await a.locator('.receipt.applied').filter({hasText:evidence}).waitFor({timeout:240000})
 await panel.locator('.reference strong').filter({hasText:'当前指向此成果'}).waitFor()
 assert.match(await continuation.innerText(),/已应用/)
 await shot(a,'18-applied')
 assert.equal(writes,1)
 assert.equal(head(),evidence)
 console.log('PASS Git review, grant, apply')
 await a.unroute('**/api/do')
 const later=git(repo,'commit-tree',evidence+'^{tree}','-p',evidence,'-m','later')
 git(repo,'update-ref','refs/heads/main',later,evidence)
 await reload(a)
 await a.locator('.receipt.applied').filter({hasText:evidence}).waitFor()
 console.log('Receipt',evidence,'actual main',head())
 await panel.locator('.reference code').filter({hasText:later}).waitFor({timeout:10000})
 assert.ok((await a.locator('main').innerText()).includes(later),'审核页缺少当前分支提交')
 assert.match(await panel.innerText(),/当前与此成果不同/)
 const reviewArgs={project:1,issue:2,artifact:result.note,oid:evidence,environment:1}
 assert.equal((await b.request.post(url+'/api/review',{data:reviewArgs})).status(),409)
 assert.equal(await panel.locator('.next details').evaluate(el=>el.open),false)
 await a.locator('.receipt.applied .submission summary').click()
 assert.ok((await a.locator('.receipt.applied .submission').innerText()).includes('更新回放记录'))
 await panel.locator('.next summary').click()
 assert.ok((await panel.locator('.next details').innerText()).includes(evidence))
 await a.setViewportSize({width:390,height:844})
 await panel.locator('.diff summary').click()
 assert.equal(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
 await shot(a,'18-review-mobile')
 git(repo,'update-ref','-d','refs/heads/main',later)
 await click(a,'重新核对分支')
 await panel.locator('.reference .error').filter({hasText:'当前提交未知'}).waitFor()
 assert.ok(!(await panel.innerText()).includes(later))
 assert.ok((await panel.innerText()).includes(evidence))
 git(repo,'update-ref','refs/heads/main',later)
 // A short service tag and an old successful check must never certify a new result.
 git(work,'commit','--allow-empty','-m','revision two')
 const revision=git(work,'rev-parse','HEAD')
 const second=await act(a,'save_note',2,{kind:'artifact',key:'code',body:'第二版',git:1,evidence:revision})
 await a.route('**/api/state',async route=>{
   const response=await route.fetch()
   const json=await response.json()
   if(json.project?.id===1){
     json.version=revision.slice(0,12)
     json.events.push({kind:'verify_finished',issue_id:2,created_at:1700000000,
       result:JSON.stringify({artifact:result.note,oid:evidence,stage:'passed',image:'fixture',log:'old verification'})})
   }
   await route.fulfill({response,json})
 })
 await a.route('**/api/review',async route=>{
   const response=await route.fetch()
   await route.fulfill({response,json:{...await response.json(),version:revision.slice(0,12)}})
 })
 await reload(a)
 await panel.locator('.verify b').filter({hasText:'独立复验通过'}).waitFor()
 await a.goto(url+'/#1/0/2/0/'+second.request)
 await panel.locator('.candidate code').filter({hasText:revision}).waitFor()
 await panel.locator('.reference code').filter({hasText:later}).waitFor()
 const current=await panel.innerText()
 assert.match(await panel.locator('.candidate>small').innerText(),/暂无独立复验记录/)
 assert.equal(await a.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
 assert.match(current,/尚未核实/)
 assert.ok(current.includes('服务运行版 · '+revision.slice(0,12)))
 assert.ok(!current.includes(evidence)&&!current.includes('独立复验通过'))
 await a.goto(url+'/#2/1/0/0/0')
 await a.locator('main.empty').waitFor()
 assert.equal(await panel.count(),0)
 assert.ok(!(await a.locator('body').innerText()).includes(revision))
 await a.unroute('**/api/state')
 await a.unroute('**/api/review')
 // A closed request and an older successful write must not hide the new version.
 await act(a,'adopt',2,{request:second.request})
 await goal(a)
 await measureStep(/待应用/)
 const versions=continuation.getByLabel('切换已采用成果')
 await versions.selectOption(String(result.note))
 assert.match(await continuation.innerText(),/已应用/)
 assert.equal(await continuation.locator('.primary').count(),0)
 await panel.locator('.candidate code').filter({hasText:evidence}).waitFor()
 await versions.selectOption(String(second.note))
 await panel.locator('.candidate code').filter({hasText:revision}).waitFor()
 await continuation.locator('.primary').click()
 assert.equal(await a.getByLabel('明确成果版本').inputValue(),String(second.note))
 await cancel(a)
 assert.equal(head(),later)
 console.log('PASS adopted version switch, previous receipt and exact apply form')
 await a.setViewportSize({width:1360,height:920})
 console.log('PASS exact review, moved and unavailable ref, 390px, access, project and revision isolation')
 await verifyGraphs({a,b,api,url,shot,confirm})
 await verifyDelegation({a,url,act,api,shot})
 assert.deepEqual(errors,[])
 console.log('PASS browser, two isolated sessions, narrow viewport, invite, adoption, project isolation')
}catch(error){
 console.error('Browser fixture failed',error)
 throw error
}finally{
 if(browser)await browser.close()
 child.kill()
 if(child.exitCode===null&&child.signalCode===null)await once(child,'exit')
 // Windows may retain short-lived Git handles after the fixture exits.
 assert.equal(dirname(resolve(dir)),resolve(tmpdir()))
 assert.match(basename(dir),/^cosolve-browser-[a-zA-Z0-9]{6}$/)
 rmSync(dir,{recursive:true,force:true,maxRetries:12,retryDelay:250})
}
