import assert from 'node:assert/strict'
import {test} from 'node:test'
import {decision,resultWrapUp} from '../web/brief.ts'
import {deliveryStage,targetName,handoffsFor} from '../web/stage.ts'
import {invalidPlan,template} from '../web/plan.ts'

function fixture(){
 const body='新的成员可以绑定账号。'+'业务细节。'.repeat(18)+'已在本地验证，尚未上线。'
 const notes=['旧版结论','第一批','完全无关','旧版技术细节',''+body,'未连接真实租户。','交付正文','下一轮概览'].map((body,i)=>({
  body,id:i+1,issue_id:2,event_id:i+1,kind:['overview','artifact','overview','detail','overview','detail','artifact','overview'][i]}))
 const events=notes.map(n=>({id:n.id,actor_id:2,issue_id:2,run_id:n.id<5?1:2,kind:'save_note'}))
 return {issues:[{id:1},{id:2,parent_id:1,state:'resolved',resolved_rev:1,definition_rev:1}],notes,events,requests:[{issue_id:2,to_issue_id:1,kind:'adoption',details:'{"artifact":7}'}],
 snapshots:[{artifact:7,environment:9,oid:'selected',diff:'diff --git a/web/sample.vue b/web/sample.vue'}],environments:[{id:9,branch:'refs/heads/main',location:'team'}],applications:[],grants:[]}
}
test('closing statement belongs to a single delivery from the same run',()=>{
 const s=fixture(), note=s.notes[6]
 const end={id:9,issue_id:2,run_id:2,actor_id:2,kind:'resolve',reason:'已完成。'}
 s.events.push({...end,id:3},{...end,id:10,issue_id:8},{...end,id:11,actor_id:5},{...end,id:12,run_id:3})
 assert.equal(resultWrapUp(s,note),undefined)
 s.events.push(end)
 s.notes[7].kind='detail'
 assert.deepEqual(resultWrapUp(s,note),{conclusion:'已完成。',details:[s.notes[7]],overview:undefined})
 assert.equal(resultWrapUp(s,s.notes[1]),undefined)
 assert.equal(resultWrapUp(s,{...note,event_id:99}),undefined)
 s.notes.push({...note,id:13,event_id:13})
 s.events.push({...end,id:13,kind:'save_note'})
 assert.equal(resultWrapUp(s,note),undefined)
})
test('a late overview and untested scope stay with this delivery',()=>{
 const s=fixture(), note=s.notes[6]
 s.notes[7].body='可以打开随包指南。尚未应用到项目。'
 s.events.push({id:9,issue_id:2,run_id:2,actor_id:2,kind:'resolve',reason:'普通账号登录未测。'})
 const d=decision(s,note)
 assert.equal(d.overview.id,8)
 assert.match(d.text,/随包指南/)
 assert.match(d.warning,/普通账号登录未测/)
 assert.ok(d.more)
 assert.ok(d.warnings.includes('未连接真实租户。'))
})
test('summary reads the right run, includes the last limitation, and cannot inherit a different check',()=>{
 const s=fixture()
 s.events.push({id:9,kind:'verify_finished',issue_id:2,result:JSON.stringify({artifact:7,oid:'old',stage:'passed'})})
 const result=decision(s,s.notes[6])
 assert.match(result.text,/绑定账号/)
 assert.match(result.warning,/尚未上线/)
 assert.match(result.warning,/未连接真实租户/)
 assert.deepEqual(result.files,['web/sample.vue'])
 assert.deepEqual(result.details.map(r=>r.id),[6])
 assert(!result.check)
 for(const length of [120,121,122,900]){
   s.notes[4].body='绑定成功。'+'甲'.repeat(length-11)+'。尚未上线。'
   assert.equal(s.notes[4].body.length,length)
   const r=decision(s,s.notes[6])
   assert.match(r.text,/绑定成功/)
   assert.match(r.warning,/尚未上线/)
 }
})
test('handoff, review, permission and writes do not imply a deployment',()=>{
 const s=fixture()
 const status=()=>deliveryStage(s,2)
 assert.match(status(),/待验收/)
 s.events.push({id:9,kind:'verify_finished',issue_id:2,result:JSON.stringify({artifact:7,oid:'selected',stage:'passed'})})
 assert.match(status(),/复验通过/)
 s.requests[0].decision='adopt'
 assert.match(status(),/待授权/)
 s.grants.push({issue_id:1,operation:'apply',valid:true,resource:'refs/heads/other',environment_id:9})
 assert.match(status(),/待授权/)
 s.grants[0].resource='refs/heads/main'
 assert.match(status(),/待写入/)
 s.applications.push({artifact_id:7,stage:'unknown'})
 assert.match(status(),/核查/)
 s.applications[0].stage='applied'
 assert.match(status(),/上线待核实/)
 s.issues[1].definition_rev++
 assert.equal(status(),'')
 assert.match(targetName(s.environments[0]),/主干分支 main/)
 assert.doesNotMatch(targetName({...s.environments[0],branch:'refs/heads/bootstrap'}),/主干/)
})
test('live ancestry replaces old failures but never settles an uncertain write',()=>{
 const s=fixture()
 s.requests[0].decision='adopt'
 const receipt={id:1,artifact_id:7,stage:'failed'}
 s.applications.push(receipt)
 const status=relation=>{
   s.snapshots[0].relation=relation
   return deliveryStage(s,2)
 }
 assert.equal(status('diverged'),'需要重新整合')
 assert.equal(status('included'),'已合入')
 assert.equal(status('unavailable'),'目标待核实')
 assert.equal(receipt.stage,'failed')
 receipt.stage='unknown'
 assert.match(status('included'),/待核查/)
 receipt.stage='pending'
 assert.equal(status('included'),'写入中')
})
test('draft accepts edited dependencies, refuses loops and handles non-IM subjects',()=>{
 const opts={objects:'飞书、企业微信',scope:'权限',criteria:'实测',exclude:'换绑',prepare:'测试租户'}
 const parts=template('支持接入各种 IM',opts)
 assert.equal(parts.length,5)
 assert.equal(invalidPlan(parts),'')
 assert.match(parts[2].scope,/不包含：换绑/)
 parts[0].needs=[{provider:'accept',reason:'回环'}]
 assert.match(invalidPlan(parts),/循环/)
 const general=template('降低回访时延',{...opts,objects:''})
 assert(!JSON.stringify(general).includes('飞书'))
 assert.equal(invalidPlan(general),'')
})
test('122 characters survive sentence breaks, longer text and technical conditions stay reviewable',()=>{
 const s=fixture(),note=s.notes[6]
 s.notes=s.notes.slice(0,2)
 note.body='可查看记录。'.repeat(20)+'好。'
 note.context='内测成员可用。'
 const show=()=>decision(s,note)
 assert.equal(show().text,note.body)
 assert.equal(show().warning,note.context)
 note.body+='补充。'
 assert.equal(show().text.length,122)
 assert.ok(show().text.endsWith('…'))
 note.body='可导出。git diff 仅限本人。'
 note.context=''
 assert.equal(show().text,'可导出。')
 assert.ok(show().more)
 assert.ok(show().warnings.includes('git diff 仅限本人。'))
 note.body='git diff'
 assert.doesNotMatch(show().text,/git/)
})
test('brief and map follow only the latest exact check, including interrupted retries',()=>{
 const s=fixture()
 function append(stage,artifact=7,oid='selected',issue_id=2){
  s.events.push({id:s.events.length+1,kind:stage==='running'?'verify_result':'verify_finished',issue_id,result:JSON.stringify({artifact,oid,stage})})
 }
 append('passed',2)
 append('passed',7,'different')
 append('passed',7,'selected',1)
 const brief=()=>decision(s,s.notes[6])
 assert.equal(brief().verification,'尚未独立复验')
 for(const [stage,word] of [['running','复验中'],['failed','未通过'],['passed','通过'],['running','复验中'],['interrupted','中断']]){
  append(stage)
  assert.ok(brief().verification.includes(word))
  assert.ok(deliveryStage(s,2).includes(word))
 }
})

test('internal versions stay visible even when only one is included',()=>{
 const state=fixture()
 state.notes=[{id:5,issue_id:2,handoff:true,kind:'artifact',evidence_ref:'old'},
 {id:6,issue_id:2,handoff:true,kind:'artifact',evidence_ref:'new',check:'failed'}]
 state.events=[{id:8,result:JSON.stringify({sources:[{provider:2,artifact:5,oid:'old'}]})}]
 assert.equal(deliveryStage(state,2),'项目内交接 · 复验未通过')
 assert.deepEqual(handoffsFor(state,{issue_id:1,event_id:8}).map(s=>s.included),[true,false])
})
