import {strict as assert} from 'node:assert'

// Drop responses only after the server has persisted its commands. The start
// endpoint is intercepted before it reaches the engine, so CI needs no Codex.
export async function verifyDelegation({a,url,act,api,shot}) {
 const state=()=>api(a,'state',{project:1})
 await act(a,'agent',0,{name:'开发助手',ref:'fixture'})
 const agent=(await state()).members.find(m=>m.kind==='agent')
 const name='修复移动端消息遮挡'
 const path=url+'/#1/1/1/0/0'
 const actions=[]
 const d=a.locator('.dev-dialog')
 const button=name=>d.getByRole('button',{name,exact:true})
 const intercept=async route=>{
   const data=route.request().postDataJSON()
   actions.push(data)
   if(data.action==='start'){
     await route.fulfill({status:409,json:{error:'演练中暂停启动'}})
     return
   }
   assert(['workspace','child'].includes(data.action))
   const response=await route.fetch({timeout:200000})
   assert(response.ok(),await response.text())
   if(actions.filter(c=>c.action===data.action).length===1)await route.abort('failed')
   else await route.fulfill({response})
 }
 await a.setViewportSize({width:390,height:844})
 await a.goto(path)
 await a.getByRole('button',{name:'委派开发'}).click()
 await d.getByLabel('开发任务').fill(name)
 await d.getByLabel('解决标准').fill('切换项目后手机详情可以点开，保留当前项目的错误。')
 await d.getByLabel('范围与约束').fill('修改页面并验证。')
 await shot(a,'25-delegate')
 assert.equal(await d.evaluate(el=>el.scrollWidth<=el.clientWidth),true)
 await a.route('**/api/do',intercept)
 try{
   const retry=button('继续原任务')
   await button('确认委派并启动').click()
   await d.getByRole('alert').waitFor()
   assert.equal(actions.length,1)
   assert(await d.getByLabel('开发任务').isDisabled())
   await retry.click()
   await d.getByRole('alert').filter({hasText:'已创建'}).waitFor({timeout:220000})
   assert.equal(actions.length,3)
   assert.deepEqual(actions[0],actions[1])
   await retry.click()
   await d.getByText(/演练中暂停启动/).waitFor()
   const s=await state()
   const children=s.issues.filter(i=>i.title===name)
   assert.equal(children.length,1)
   const child=children[0]
   assert.equal(child.owner_id,agent.id)
   assert.equal(child.parent_id,1)
   assert.equal(s.workspaces.filter(w=>w.issue===child.id&&w.environment===1&&w.mode==='write').length,1)
   assert.deepEqual(actions.map(c=>c.action),['child','child','workspace','start'])
   assert.equal(actions[3].version,child.version)
   assert.equal(actions[3].issue,child.id)
   await button('查看子问题').click()
   await a.getByRole('heading',{name,exact:true}).waitFor()
   console.log('PASS delegation: lost child and workspace replies, a single task and checkout, intercepted start')
 }finally{
   await a.unroute('**/api/do',intercept)
 }
}
