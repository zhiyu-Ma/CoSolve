import {test} from 'node:test'
import assert from 'node:assert/strict'
import {opening,timeline,knowledge,statusOf,personal} from '../web/reading.ts'
import {api,matchingGrants,writerFor,applicationStep} from '../web/model.ts'

test('summary preserves limitations and never quotes a misleading prefix',()=>{
 assert.equal(opening('可以使用。\n日志见 build.txt'),'可以使用。')
 for(const body of ['可以使用。仅限 v3','结果，','PASS','只有日志','']) assert.equal(opening(body),'')
 assert.equal(opening('可以使用。'+'说明。'.repeat(80)+'尚未上线。'),'可以使用。尚未上线。（完整说明见原文）')
 assert.match(opening('仅限本地。'.repeat(50)+'仍需确认'.repeat(60)),/展开原文/)
})

function history(){
 const notes=['初步判断。','初步判断。','有新发现。','候选方案。'].map((body,i)=>({
  id:10+i,event_id:i+1,issue_id:1,kind:i===3?'artifact':'overview',body,note_key:'a'
 }))
 const events=notes.map(n=>({id:n.event_id,issue_id:1,created_at:n.event_id,kind:'save_note'}))
 return {issues:[{id:1,state:'resolved',title:'目标'},{id:2}],notes,events,
  snapshots:[{artifact:13,oid:'new'}],selections:[],applications:[]}
}
test('timeline deduplicates a series and ties checks and writes to the specific result',()=>{
 const s=history()
 const add=(id,kind,oid)=>s.events.unshift({id,created_at:id,issue_id:1,kind,result:JSON.stringify({artifact:13,oid,stage:'passed'})})
 add(5,'adopt')
 add(6,'verify_finished','old')
 add(7,'verify_finished','new')
 add(8,'apply')
 add(9,'apply')
 add(10,'resolve')
 s.applications.push({event_id:8,artifact_id:13,stage:'applied',finished_at:11},{event_id:9,artifact_id:13,stage:'pending'})
 const changes=timeline(s)
 assert.deepEqual(changes.map(c=>c.label),['新发现','结论更新','提交方案','已采用','验证通过','本项完成','已写入'])
 assert.equal(changes[1].before,'初步判断。')
 assert.equal(changes[4].id,7)
 assert.equal(changes.at(-1).note,13)
})
test('progress only links visible providers and filters other projects',()=>{
 const events=['阻塞于 #2：等待输入','阻塞于 #3：等待确认','已恢复推进 · 收到材料','正在核对','日志','其他项目'].map((reason,id)=>({
  id,reason,kind:'report_progress',created_at:1,issue_id:1,project_id:id===5?2:1
 }))
 const changes=timeline({...history(),project:{id:1},events})
 assert.deepEqual(changes.map(c=>[c.tone,c.provider]),[['attention',2],['attention',undefined],['done',undefined],['note',undefined]])
})
test('historical hits retain the latest overview and distinguish reopened judgments',()=>{
 const s=history()
 s.events.push({id:5,issue_id:1,kind:'resolve',reason:'可以交付。'})
 const [result]=knowledge(s,' 初步 ')
 assert.equal(result.text,'有新发现。')
 assert.equal(result.hits.length,2)
 assert.deepEqual(knowledge(s,'不存在'),[])
 assert.equal(statusOf(s,result.notes[0]),'解决判断')
 s.issues[0].state='active'
 assert.equal(statusOf(s,result.notes[0]),'历史判断')
 const n=s.notes.at(-1)
 assert.equal(statusOf(s,n),'候选成果')
 s.selections.push({artifact:13,decision:'adopt'})
 assert.equal(statusOf(s,n),'已采用 · 尚未确认写入')
 s.applications.push({artifact_id:13,stage:'applied'})
 assert.match(statusOf(s,n),/上线情况未核实/)
})
const executor={id:1,state:'active',owner_id:2,decision_person_id:3,owner_epoch:1}
const env={id:7,branch:'main'}
const grant={issue_id:1,environment_id:7,resource:'main',operation:'apply',valid:true}
function state(){
 return {me:3,issues:[executor],members:[{id:2,kind:'agent'},{id:3,name:'甲'}],grants:[],requests:[
  {id:1,kind:'adoption',issue_id:1,decision:'adopt',details:'{"artifact":9}',to_person_id:3},
  {...grant,id:2,kind:'grant',details:'{"artifact":9}',recipient_id:3,stage:'open'}
 ]}
}
test('writer and grant depend on the selected artifact, executor and branch',()=>{
 const s=state()
 assert.equal(writerFor(s,executor,9),3)
 assert.equal(writerFor(s,executor,8),undefined)
 const step=stage=>applicationStep(s,executor,env,stage&&{stage},9)
 assert.match(step(),/甲 审批/)
 s.grants=[{}, {artifact:9},{artifact:8},{resource:'dev'},{valid:false},{issue_id:2}].map((g,id)=>({...grant,id,...g}))
 assert.deepEqual(matchingGrants(s,1,7,'main',9).map(g=>g.id),[1,0])
 assert.match(step(),/甲 确认写入/)
 assert.match(step('pending'),/等待回执/)
 assert.match(step('unknown'),/请勿重复/)
 assert.match(step('applied'),/已有写入回执/)
})
test('inbox keeps stable distinct links and ignores stale runs and duplicate escalations',()=>{
 const s=state()
 s.issues=[executor,{id:2,owner_id:3,state:'resolved',definition_rev:2,resolved_rev:1}]
 s.runs=[{id:4,issue_id:1,owner_epoch:1,agent_id:2,phase:'failed'}]
 const follow=[{id:9,executor,env,mine:true}]
 const ids=()=>personal(s,follow).map(q=>q.id)
 assert.deepEqual(ids(),[2,-18,-9])
 s.grants=[grant]
 s.requests.push({id:3,kind:'escalation',stage:'processing',issue_id:1,recipient_id:3})
 assert.deepEqual(ids(),[3,2,-36,-9])
 s.requests=[]
 s.runs[0].owner_epoch=0
 assert.deepEqual(ids(),[-36,-9])
})
test('API passes JSON and preserves the error status for conflict recovery',async t=>{
 t.mock.method(globalThis,'fetch',async(url,init)=>{
  assert.equal(url,'/api/update')
  assert.equal(init.method,'POST')
  assert.deepEqual(JSON.parse(init.body),{version:1})
  return Response.json({error:'已更新'},{status:409})
 })
 await assert.rejects(api('update',{version:1}),{status:409,message:'已更新'})
 globalThis.fetch.mock.mockImplementation(async()=>Response.json({version:2}))
 assert.deepEqual(await api("state"),{version:2})
})
