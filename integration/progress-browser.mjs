// Run after npm run build. All project and delivery data here are synthetic.
import {chromium} from 'playwright'
import {strict as assert} from 'node:assert'
import {resolve} from 'node:path'
import {mkdirSync} from 'node:fs'

const origin='http://localhost:33020'
const clock=Math.floor(Date.now()/1000)
const project={id:1,name:'文档协作',creator_id:1,feedback_seconds:86400}
const task={project_id:1,id:1,title:'整理项目使用指南',owner_id:2,owner_epoch:1,
 decision_person_id:1,state:'active',criteria:'交付可以阅读的使用指南',definition_rev:1,version:1}
const run={id:1,issue_id:1,agent_id:2,owner_epoch:1,started_at:clock-200,phase:'starting'}
const s={user:'负责人',me:1,project,projects:[project],issues:[task],server_time:clock,
 members:[{id:1,name:'负责人',kind:'human',enabled:1},{id:2,name:'开发助手',kind:'agent',enabled:1}],
 notes:[],requests:[],runs:[run],events:[],selections:[],snapshots:[],environments:[],permissions:[],deps:[],
 grants:[],applications:[],workspaces:[],subscriptions:[],deliveries:[],revisions:[]}
const coverage=process.argv.includes('--merge-coverage') ? await (await import('./desktop-coverage.mjs')).desktopCoverage(true) : null
const browser=await chromium.launch(process.platform==='win32'?{channel:'msedge'}:{})
try{
 const p=await browser.newPage({viewport:{width:1440,height:910},serviceWorkers:'block'})
 if(coverage)await coverage.start(p)
 p.setDefaultTimeout(30000)
 const calls=[],errors=[]
 p.on('pageerror',e=>errors.push(e.message))
 await p.route('**/*',r=>{
  const req=r.request(),url=new URL(req.url()),path=url.pathname
  if(url.origin===origin){
   if(req.method()==='GET'&&(path==='/'||/^\/assets\/[\w.-]+$/.test(path)))return r.fulfill({path:resolve('web/out',path==='/'?'index.html':path.slice(1))})
   if(path==='/api/state')return r.fulfill({json:s})
   if(path==='/api/document'){
    const c=req.postDataJSON()
    assert.deepEqual(c,{project:1,issue:1,artifact:40,path:'README.md'})
    calls.push(c.path)
    return r.fulfill({json:{...c,body:'# 首页指南\n只读查看\n<img src=x onerror=alert(1)>'}})
   }
  }
  errors.push(path);return r.abort()
 })
 const button=name=>p.getByRole('button',{name,exact:true})
 const pulse=p.getByLabel('运行进展')
 const shot=async name=>{
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  if(process.env.SHOTS){mkdirSync(process.env.SHOTS,{recursive:true});await p.screenshot({path:resolve(process.env.SHOTS,name+'.png')})}
 }
 await p.goto(origin+'/#1/0/0/0/0')
 await pulse.getByText('等待启动',{exact:true}).waitFor()
 assert.equal(await p.locator('header nav em').count(),0)
 assert.match(await pulse.innerText(),/无需重复委派/)
 run.phase='running'
 s.events.push({id:1,issue_id:1,run_id:1,actor_id:2,kind:'report_progress',reason:'正在逐项核对用户指引。',created_at:clock-150})
 run.signal={kind:'working',at:clock-20}
 await pulse.locator('.pulse-message').filter({hasText:'正在逐项核对用户指引。'}).waitFor()
 assert.match(await pulse.innerText(),/助手调用了工具/)
 await pulse.locator('summary').click()
 await shot('in-progress')
 run.ended_at=clock;run.phase='exited'
 s.events.push({id:2,issue_id:1,run_id:1,actor_id:2,kind:'save_note',created_at:clock-10})
 s.notes.push({id:40,event_id:2,issue_id:1,kind:'artifact',body:'新版指南增加了试用说明。'})
 s.snapshots.push({artifact:40,oid:'a'.repeat(40),environment:1,diff:'diff --git a/README.md b/README.md\n+++ b/README.md\n'})
 await button('查看结果').waitFor()
 assert.equal(await pulse.locator('details').evaluate(e=>e.open),true)
 await button('查看结果').click()
 await p.getByRole('heading',{name:'首页指南'}).waitFor()
 assert.equal(await p.locator('dialog img').count(),0)
 await button('关闭预览').click()
 s.runs.push({...run,id:2,started_at:clock-70,ended_at:null,phase:'starting'})
 await button('查看上次结果').waitFor()
 assert.doesNotMatch(await pulse.innerText(),/逐项核对/)
 await shot('waiting')
 await button('任务详情').click()
 await p.getByLabel('查看历次运行').selectOption('1')
 await button('查看结果').waitFor()
 await pulse.locator('summary').click()
 await shot('history')
 await button('查看结果').click()
 await p.getByRole('heading',{name:'首页指南'}).waitFor()
 await p.keyboard.press('Escape')
 await p.getByRole('dialog').waitFor({state:'hidden'})
 assert.deepEqual(calls,['README.md','README.md'])
 assert.deepEqual(errors,[])
 if(coverage)await coverage.finish(p)
 console.log('PASS automatic progress, timeline, previous delivery, escaped document text, zero writes')
}finally{await browser.close()}
