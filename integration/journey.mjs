// npm run build && node --test integration/journey.mjs
// Serve only the built UI from memory/local files. No backend or account required.
import {test, before, after} from 'node:test'
import assert from 'node:assert/strict'
import {chromium} from 'playwright'
import {access} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'

const root = new URL('../web/out/', import.meta.url)
const origin = 'http://127.0.0.1'
const conclusion = '财务可以按租户核对账单。'
const limit = '跨月退款尚未验证。'
const overview = conclusion + '同一请求只计一次。'.repeat(10) +
  '明细可供财务逐条核对。' + limit
const oid = 'b'.repeat(40)
const branch = 'refs/heads/main'
const now = () => Math.floor(Date.now()/1000)
const button = (p,name) => p.getByRole('button',{name,exact:typeof name==='string'})
const event = (id,kind,result,time=now()) => ({
  id,kind,actor_id:2,run_id:4,issue_id:2,project_id:1,created_at:time,reason:kind,result:JSON.stringify(result)
})

function data(adopted=false) {
  const project = {id:1,name:'账单核对',creator_id:1,feedback_seconds:86400}
  const goal = {project_id:1,id:1,title:'支持账单核对',criteria:'按租户核对金额',scope:'仅限本月',
    owner_id:1,owner_epoch:1,decision_person_id:1,state:'active',version:7,definition_rev:1}
  const state = {
    project,projects:[project],me:1,user:'负责人',
    members:[{id:1,name:'负责人',kind:'human',enabled:1},{id:2,name:'开发',kind:'agent',enabled:1}],
    issues:[goal,{...goal,id:2,parent_id:1,decision_person_id:null,title:'去除重复计费',owner_id:2,
      state:'resolved',resolved_rev:1,version:9}],
    notes:[{id:11,issue_id:2,project_id:1,event_id:21,kind:'overview',note_key:'overview',rev:1,body:overview},
      {id:12,issue_id:2,project_id:1,event_id:22,kind:'artifact',note_key:'code',rev:1,
        body:'已完成去重。',evidence_ref:oid}],
    requests:[{id:31,kind:'adoption',issue_id:2,to_issue_id:1,project_id:1,recipient_id:1,actor_id:2,
      source_event_id:22,details:JSON.stringify({artifact:12}),stage:adopted?'closed':'open',
      ...(adopted?{decision:'adopt',close_event_id:25}:{})}],
    events:[event(21,'save_note',{note:11}),event(22,'save_note',{note:12}),
      event(23,'resolve',{})],
    snapshots:[{artifact:12,environment:1,oid,base:'a'.repeat(40),diff:''}],
    environments:[{id:1,project_id:1,location:'账单服务',branch,can_check:true}],
    permissions:[],deps:[],grants:[],applications:[],workspaces:[],subscriptions:[],runs:[],
    deliveries:[],revisions:[],selections:[]
  }
  if(adopted){
    state.events.push({...event(25,'adopt',{artifact:12}),issue_id:1})
    state.selections.push({project_id:1,artifact:12,decision:'adopt',event:25})
  }else{
    state.events.push(event(24,'verify_result',{artifact:12,oid,stage:'running'},now()-194))
  }
  return state
}

let browser
before(async()=>{
  await access(new URL('index.html',root))
  browser=await chromium.launch(process.platform==='win32'?{channel:'msedge'}:{})
})
after(()=>browser?.close())

async function desktop(t,state,write) {
  const p=await browser.newPage({viewport:{width:1440,height:960},serviceWorkers:'block'})
  p.setDefaultTimeout(10000)
  const writes=[],errors=[]
  p.on('pageerror',e=>errors.push(e.message))
  t.after(async()=>{
    await p.close()
    assert.deepEqual(errors,[])
    if(!write) assert.deepEqual(writes,[])
  })
  await p.route('**/*',async route=>{
    const req=route.request(), url=new URL(req.url()), path=url.pathname
    if(url.origin!==origin) return route.abort()
    if(req.method()==='GET' && (path==='/' || /^\/assets\/[\w.-]+$/.test(path)))
      return route.fulfill({path:fileURLToPath(new URL(path==='/'?'index.html':path.slice(1),root))})
    if(path==='/api/state') return route.fulfill({json:state})
    if(path==='/api/preview') return route.fulfill({json:{branch,head:'a'.repeat(40)}})
    if(path==='/api/review') return route.fulfill({json:{head:'a'.repeat(40),checked:now()}})
    if(path==='/api/do'){
      const body=req.postDataJSON()
      writes.push(body)
      if(write) return route.fulfill(write(body))
    } else if(req.method()!=='GET') errors.push(path)
    return route.fulfill({status:404,json:{error:'未预期的接口'}})
  })
  const open=async(page=0,id=0)=>{
    await p.goto(origin+'/?view='+page+'#1/'+page+'/'+id+'/0/0')
    await p.locator('header nav').waitFor()
  }
  return {p,open,writes}
}

test('消息渠道由人配置，绑定后自选通知，凭据不回显',async t=>{
  const {p,open}=await desktop(t,data())
  const channel={admin:true,revision:'',enabled:false,bound:false,online:false,app:'',todo:false,progress:false}
  const actions=[]
  await p.route('**/api/channel',route=>{
    const body=route.request().postDataJSON()
    assert.equal(body.project,1)
    if(body.action!=='status')actions.push(body.action)
    switch(body.action){
      case 'check':return route.fulfill({json:{checked:true}})
      case 'enable':
        assert.equal(body.secret,'test-value')
        Object.assign(channel,{revision:'1',app:body.app,enabled:true,online:true})
        break
      case 'code':
        channel.expires=now()+300
        return route.fulfill({json:{...channel,code:'1234567890abcdef12345678'}})
      case 'preferences':Object.assign(channel,{todo:body.todo,progress:body.progress});break
      case 'unbind':Object.assign(channel,{bound:false,todo:false});break
      case 'pause':Object.assign(channel,{enabled:false,online:false,revision:'2'});break
    }
    return route.fulfill({json:channel})
  })
  await open(3)
  await button(p,'配置飞书').click()
  await p.getByLabel('应用 ID').fill('cli_demo')
  await p.getByLabel('应用密钥').fill('test-value')
  await button(p,'测试连接').click()
  await p.getByText(/应用凭据有效/).waitFor()
  const shot=async name=>{
    if(process.env.CHANNEL_SHOTS)await p.locator('.channels').screenshot({path:process.env.CHANNEL_SHOTS+'/'+name+'.png'})
  }
  await shot('setup')
  await button(p,'保存并启用').click()
  await button(p,'生成一次性绑定码').click()
  await p.getByText('绑定 1234567890abcdef12345678').waitFor()
  channel.bound=true
  await button(p,'给我发测试消息').click()
  await p.getByText(/飞书已接受/).waitFor()
  await p.locator('.binding input').first().click()
  await p.getByText('通知选择已保存。').waitFor()
  assert.equal(channel.todo,true)
  assert.equal(channel.progress,false)
  await shot('bound')
  assert.doesNotMatch(await p.content(),/1234567890abcdef12345678|test-value/)
  await button(p,'解除绑定').click()
  await button(p,'暂停收发').click()
  await button(p,'恢复连接').waitFor()
  assert.deepEqual(actions,['check','enable','code','test','preferences','unbind','pause'])
  Object.assign(channel,{admin:false,online:true,enabled:true,app:''})
  await p.reload()
  await button(p,'绑定账号').click()
  await button(p,'生成一次性绑定码').waitFor()
  assert.equal(await button(p,'暂停收发').count(),0)
  assert.equal(await button(p,'恢复连接').count(),0)
})

test('旧写入失败后，已合入不再催办，分叉只能整合，未知不重试',async t=>{
  const s=data(true)
  s.applications=[{id:12,artifact_id:12,executor_id:1,stage:'failed',event_id:27}]
  s.snapshots[0].relation='included'
  const {p,open}=await desktop(t,s)
  await open()
  await p.locator('.priority .clear').waitFor()
  await open(1,1)
  await p.locator('.continuation [role=status]').filter({hasText:'已合入'}).waitFor()
  assert.equal(await button(p,'核对授权与应用').count(),0)
  s.snapshots[0].relation='diverged'
  await open()
  await button(p,'交给助手整合').click()
  const dialog=p.locator('.dev-dialog')
  assert.equal(await dialog.getByLabel('开发起点').isDisabled(),true)
  assert.match(await dialog.getByLabel('开发任务').inputValue(),/整合/)
  assert.match(await dialog.innerText(),/已完成去重/)
  await button(dialog,'取消').click()
  s.snapshots[0].relation='unavailable'
  await open(1,1)
  await p.locator('.continuation').filter({hasText:'目标待核实'}).waitFor()
  assert.equal(await button(p,'核对授权与应用').count(),0)
})

test('整合委派绑定准确成果和环境，启动后回到原任务可查看进展',async t=>{
  const s=data(true)
  s.snapshots[0].relation='diverged'
  const {p,open,writes}=await desktop(t,s,cmd=>{
    if(cmd.action==='child'){
      s.issues.push({...s.issues[0],id:3,parent_id:1,owner_id:2,title:cmd.title,criteria:cmd.criteria,scope:cmd.scope})
      s.events.push({...event(28,'child',{integration:cmd.integration}),issue_id:3})
      return {json:{issue:3,epoch:1}}
    }
    if(cmd.action==='workspace')return {json:{version:8}}
    if(cmd.action==='start')return {json:{run:4}}
    return {status:409,json:{error:'不应写入'}}
  })
  await open()
  await button(p,'交给助手整合').click()
  await button(p,'确认委派并启动').click()
  await p.waitForURL(/#1\/1\/3\//)
  assert.deepEqual(writes.map(w=>w.action),['child','workspace','start'])
  assert.equal(writes[0].integration,12)
  assert.equal(writes[1].environment,1)
  assert.ok(writes[2].reason.includes(oid))
  await open(1,1)
  await button(p,'查看整合任务').click()
  await p.waitForURL(/#1\/1\/3\//)
})

test('待办可进入同一成果的问题页和关系图',async t=>{
  const {p,open}=await desktop(t,data())
  await open()
  await button(p,/进入问题/).first().click()
  await p.locator('main h1').filter({hasText:'去除重复计费'}).waitFor()
  await button(p.locator('header nav'),'关系图').click()
  await p.locator('.relations [data-node="2"][aria-pressed=true]').waitFor()
})

test('桌面待办与采用后续办均保留第 122 字的限制',async t=>{
  assert.equal(overview.length,122)
  const s=data(), {p,open}=await desktop(t,s)
  for(const adopted of [false,true]){
    if(adopted) Object.assign(s,data(true))
    await open()
    await p.locator('.read-decision .brief').filter({hasText:conclusion}).waitFor()
    const limits=p.locator('.read-decision .limits').filter({hasText:limit})
    await limits.waitFor()
    assert.ok(await limits.evaluate(el=>{
      const r=el.getBoundingClientRect()
      return r.top>=0 && r.bottom<=innerHeight && el.scrollHeight<=el.clientHeight+1
    }),'限制须在首屏完整显示')
  }
})

test('核对授权范围后取消，不产生写入',async t=>{
  const s=data(true), {p,open}=await desktop(t,s)
  await open()
  const preview=p.locator('[aria-label="核对授权与应用"]')
  if(!await preview.isVisible())
    await button(p.locator('.decision'),/核对授权|授权影响|预览授权|查看授权/).first().click()
  await preview.filter({hasText:branch}).waitFor()
  assert.match(await preview.innerText(),/账单服务/)
  await button(preview,/去授权/).waitFor()
  await button(preview,/取消/).click()
  await preview.waitFor({state:'hidden'})
})

test('多次核对优先使用当前成果最新单次授权，其他版本和旧分支权限不混用',async t=>{
  const s=data(true)
  const common={issue_id:1,environment_id:1,operation:'apply',resource:branch,valid:1}
  s.grants.push({...common,id:50,artifact:12,expected:'c'.repeat(40)},
    {...common,id:51,artifact:12,expected:'a'.repeat(40)},
    {...common,id:52,artifact:13},{...common,id:53})
  const {p,open,writes}=await desktop(t,s,()=>({json:{stage:'applied'}}))
  await open()
  await button(p.locator('.decision'),/核对授权/).click()
  assert.match(await p.locator('dialog').innerText(),/#51 · 仅一次/)
  await button(p,'去核对写入').click()
  await p.locator('dialog pre').waitFor()
  assert.deepEqual(writes,[])
  await Promise.all([p.waitForResponse(r=>r.url().endsWith('/api/do')),p.locator('dialog .primary').click()])
  assert.deepEqual(writes.map(w=>[w.action,w.artifact,w.grant,w.expected]),[['apply',12,51,'a'.repeat(40)]])
})

test('变化在图中定位，历史阻塞与当前状态分开，查看原文再返回不会写入',async t=>{
  const s=data()
  s.notes.unshift({...s.notes[0],id:8,event_id:17,body:'此前只有管理员可以核对。'})
  s.notes[1].body='财务可以按租户核对账单。'
  s.notes[1].context='仅限本月，跨月退款尚未验证。'
  s.events.unshift(event(17,'save_note',{note:8}),
    {...event(18,'report_progress',{}),reason:'阻塞于 #1：等待核对口径。'},
    {...event(19,'report_progress',{}),reason:'已恢复推进 · 收到样本。'})
  const {p,open}=await desktop(t,s)
  await open(4,1)
  const rail=p.locator('.change-rail'),past=p.locator('.past-change')
  await rail.waitFor()
  assert.equal(await p.locator('header nav button').count(),2)
  await button(rail,'当前任务').click()
  await rail.getByText('暂无可展示的变化').waitFor()
  await button(rail,'全项目').click()
  await rail.locator('[data-event="21"]').click()
  await p.locator('.picked[data-issue="2"]').waitFor()
  const transform=()=>p.locator('.map-stage').evaluate(el=>el.style.transform)
  const viewport=await transform()
  await button(rail,'上一条变化').click()
  await button(rail,'下一条变化').click()
  assert.equal(await transform(),viewport,'同一节点回看不应平移画布')
  assert.match(await past.innerText(),/此前只有管理员[\s\S]*财务可以[\s\S]*跨月退款尚未验证/)
  await button(past,'查看原始依据').click()
  await p.locator('article.source-hit').filter({hasText:'跨月退款尚未验证'}).waitFor()
  await p.goBack()
  await past.getByText('结论更新').waitFor()
  await button(rail,'上一条变化').click()
  await past.getByText('恢复推进').waitFor()
  await button(rail,'上一条变化').click()
  await past.getByText('报告阻塞').waitFor()
  assert.doesNotMatch(await rail.innerText(),/等待核对口径/)
  assert.match(await past.innerText(),/等待核对口径/)
  assert.match(await past.innerText(),/当时等待「支持账单核对」/)
  assert.equal(await p.locator('.map-node .blocked').count(),0)
  await button(rail,'回到最新').click()
  await past.getByText('本项完成').waitFor()
  await button(past,'回到当前').click()
  await past.waitFor({state:'detached'})
  await open(2)
  await p.getByLabel('搜索依据').fill('管理员')
  await p.locator('.insight').filter({hasText:'财务可以'}).waitFor()
  await button(p,'返回关系图').click()
  await p.locator('.relations:not([inert])').waitFor()
})

test('关系图区分待授权与已写入',async t=>{
  const s=data(true), {p,open}=await desktop(t,s)
  await open(4,2)
  const graph=p.locator('.relations')
  await graph.getByText('已采用 · 待授权',{exact:false}).first().waitFor()
  s.applications.push({id:41,project_id:1,event_id:26,executor_id:1,artifact_id:12,
    grant_id:51,expected_old:'a'.repeat(40),stage:'applied',finished_at:now()})
  await p.reload()
  await graph.getByText(/已写入 · 上线待核实/).first().waitFor()
  assert.doesNotMatch(await graph.innerText(),/已采用 · 待授权/)
})

function finishCheck(s){
  s.events.push({...event(25,'verify_finished',{check:24,artifact:12,oid,stage:'passed'}),reply_to_id:24})
}

test('同一任务两个版本只占一项，预览只读，明确勾选才一起关闭旧版',async t=>{
  const s=data()
  s.notes.unshift({...s.notes[1],id:10,event_id:19,body:'旧版仅处理单租户。'})
  s.requests.unshift({...s.requests[0],id:30,source_event_id:19,details:JSON.stringify({artifact:10})})
  s.events.splice(-1,0,event(23,'verify_queued',{artifact:12,oid,stage:'queued'}))
  const {p,open,writes}=await desktop(t,s,()=>({json:{}}))
  await open()
  await p.getByText('待我处理 · 1 项',{exact:true}).waitFor()
  assert.equal(await p.getByLabel('切换待办').locator('option').count(),2)
  const actions=p.locator('.decision')
  await button(actions,'查看结果').click()
  await button(p,'关闭预览').click()
  await button(actions,'确认采用').click()
  assert.ok(await p.locator('dialog .primary').isDisabled())
  await button(p.locator('dialog'),'取消').click()
  assert.deepEqual(writes,[])
  finishCheck(s)
  await p.reload()
  await button(actions,'确认采用').click()
  const older=p.locator('dialog input[type=checkbox]')
  assert.equal(await older.isChecked(),false)
  if(process.env.CYCLE_SHOT)await p.screenshot({path:process.env.CYCLE_SHOT})
  await older.check()
  await p.locator('dialog .primary').click()
  await p.locator('dialog').waitFor({state:'hidden'})
  assert.deepEqual(writes.map(w=>[w.action,w.request,w.closeEarlier]),[['adopt',31,[30]]])
})

test('完整刷新能识别同一版本的复验结果',async t=>{
  const s=data(), {p,open}=await desktop(t,s)
  await open()
  const summary=p.locator('.decision details.technical > summary')
  const status=p.locator('.decision details.technical .verify [role=status]')
  await summary.click()
  await status.filter({hasText:'独立复验中'}).waitFor()
  finishCheck(s)
  await p.reload()
  await summary.click()
  await status.filter({hasText:'独立复验通过'}).waitFor()
})

test('采用弹窗保留理由，194 秒后到达的复验回执停止计时',async t=>{
  const s=data(), {p,open}=await desktop(t,s)
  await open()
  await p.locator('.decision details.technical > summary').click()
  const status=p.locator('.decision details.technical .verify [role=status]')
  await status.filter({hasText:'独立复验中'}).waitFor()
  await button(p.locator('.decision'),'确认采用').click()
  const reason=p.locator('dialog textarea')
  await reason.fill('等待同版复验')
  finishCheck(s)
  await status.filter({hasText:'独立复验通过'}).waitFor({timeout:16000})
  assert.doesNotMatch(await status.innerText(),/复验中|\d+ 秒/)
  assert.equal(await reason.inputValue(),'等待同版复验')
  await button(p.locator('dialog'),'取消').click()
})

test('草案取消无写入，提交后未收到回执只重试同一清单',async t=>{
  const s=data()
  s.issues=s.issues.slice(0,1)
  for(const key of ['notes','requests','events','snapshots']) s[key]=[]
  let first=true
  const {p,open,writes}=await desktop(t,s,()=>{
    if(first){first=false;return {status:503,json:{error:'回执丢失'}}}
    return {json:{version:8}}
  })
  await open(1,1)
  async function draft(){
    await button(p,'拆解目标').click()
    const dialog=p.getByRole('dialog')
    await button(dialog,'生成拆解草案').click()
    await button(dialog,'预览分工').click()
    await button(dialog,/确认创建/).waitFor()
    return dialog
  }
  const initial=await draft()
  await button(initial,'取消').click()
  await initial.waitFor({state:'hidden'})
  assert.deepEqual(writes,[])
  const next=await draft()
  assert.deepEqual(writes,[])
  await button(next,/确认创建/).click()
  await button(next,'重试同一清单').click()
  await next.waitFor({state:'hidden'})
  assert.deepEqual(writes.map(b=>b.action),['plan','plan'])
  assert.deepEqual(writes[0],writes[1])
  const b=writes[0]
  assert.deepEqual([b.project,b.issue,b.version],[1,1,7])
  assert.ok(b.command?.trim())
  assert.ok(b.items.length>=3)
  assert.ok(b.items.every(p=>p.criteria.trim()&&p.title.trim()))
  assert.ok(b.items.flatMap(i=>i.needs).length>=2)
  for(const i of b.items)for(const n of i.needs){
    assert.ok(n.reason.trim()&&i.key!==n.provider&&b.items.some(j=>j.key===n.provider))
  }
})
