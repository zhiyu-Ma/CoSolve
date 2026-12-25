import test from 'node:test'
import assert from 'node:assert/strict'
import {dependencyStatus,indexProject,progressAction,providerOptions} from '../web/relations.ts'

const a = {id:1, owner_id:4, state:'active', project_id:7}
const b = {...a, id:2, definition_rev:2}
const edge = {consumer_id:1, provider_id:2, reason:'阻塞于 #2：仅为建边说明'}
const link = {id:10, issue_id:1, kind:'depend'}
const report = {...link, id:12, actor_id:4, kind:'report_progress', reason:'阻塞于 #2：等待验收结果'}
const base = {project:{id:7}, issues:[a,b], deps:[edge], events:[report,link], deliveries:[]}
const status = patch => dependencyStatus({...base,...patch})(1,2)
const cases = [
  ['仅有关联、订阅和退出',{events:[link], subscriptions:[{receiver_id:1,mode:'wake'}],runs:[{issue_id:1,ended_at:5}]},'pending'],
  ['解除',{deps:[]},'removed'],
  ['未知快照',{deps:undefined},'check'],
  ['缺端点',{issues:[a]},'check'],
  ['项目隔离',{issues:[a,{...b,project_id:8}]},'check'],
  ['暂停',{issues:[a,{...b,state:'paused'}]},'check'],
  ['终止',{issues:[a,{...b,state:'terminated'}]},'check'],
  ['需要方已解决',{issues:[{...a,state:'resolved'},b]},'check'],
  ['旧结论',{issues:[a,{...b,state:'resolved',resolved_rev:1}]},'check'],
  ['无版本',{issues:[a,{...b,state:'resolved',definition_rev:undefined}]},'check'],
  ['当前结论',{issues:[a,{...b,state:'resolved',resolved_rev:2}]},'resolved'],
  ['非现负责人',{events:[link,{...report,actor_id:7}]},'pending'],
  ['否定',{events:[link,{...report,reason:'未阻塞于 #2：已绕开'}]},'pending'],
  ['不同编号',{events:[link,{...report,reason:'阻塞于 #20：其他'}]},'pending'],
  ['已唤醒',{deliveries:[{receiver_id:1,event_id:13,mode:'wake'}]},'pending'],
  ['普通通知',{deliveries:[{receiver_id:1,event_id:13,mode:'notify'}]},'blocked'],
  ['旧报告',{events:[{...report,id:15,reason:'已恢复'},report,link]},'pending'],
  ['重新建边',{events:[report,{...link,id:14}]},'pending'],
  ['改要求',{events:[report,link,{id:14,issue_id:2,kind:'redefine'}]},'pending'],
  ['换人后转回',{events:[link,report,{...link,id:15,kind:'assign'}]},'pending']
]
for (const [title,patch,expected] of cases)
  test(title,()=>assert.equal(status(patch).kind,expected))
test('明确阻塞仅限指定方向和对端，保留依据',()=>{
  const read = dependencyStatus({...base,issues:[a,b,{...b,id:3}],
    deps:[edge,{...edge,provider_id:3},{consumer_id:2,provider_id:1}]})
  assert.equal(read(1,2).kind,'blocked')
  assert.equal(read(1,2).event,12)
  assert.equal(read(1,2).reason,'等待验收结果')
  assert.equal(read(1,3).kind,'pending')
  assert.equal(read(2,1).kind,'pending')
})

test('only the active consumer owner can report or update this edge',()=>{
 const model=indexProject(base)
 assert.deepEqual(providerOptions(model,model.byId.get(1)),[])
 assert.deepEqual(providerOptions(model,model.byId.get(2)).map(n=>n.id),[1])
 assert.equal(progressAction(model,4,1,2),'更新进展')
 assert.equal(progressAction(model,5,1,2),'')
 assert.equal(progressAction(model,4,2,1),'')
 assert.equal(progressAction(indexProject({...base,events:[link]}),4,1,2),'报告阻塞')
})
