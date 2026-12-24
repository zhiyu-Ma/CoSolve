import type {Item} from './model'
const parse=(v:any)=>{try{return typeof v==='string'?JSON.parse(v):v||{}}catch{return {}}}
// A failed attempt is historical. An unresolved write still needs its own
// reconciliation even when a separate merge is visible.
export function publication(state:Item,target?:Item,receipt?:Item){
 if(!target||receipt&&receipt.stage!=='failed')return
 if(target.relation==='included')return {kind:'included',title:'已合入',text:'团队当前版本已包含这份提交，无需再次写入。'}
 if(target.relation==='unavailable')return {kind:'unavailable',title:'目标待核实',text:'暂时无法核对团队版本。请检查目标连接，恢复后会自动更新。'}
 if(target.relation!=='diverged')return
 const linked=state.events?.find((e:Item)=>e.kind==='child'&&parse(e.result).integration===target.artifact&&
   state.issues.some((i:Item)=>i.id===e.issue_id&&i.state!=='terminated'))
 if(linked)return {kind:'assigned',title:'已安排整合',task:linked.issue_id,text:'请在整合任务中查看进展和新结果。'}
 return {kind:'diverged',title:'需要重新整合',text:'团队版本和这份成果各有新内容。助手可以保留两边的工作，整合并验证后再交给你。'}
}
export function targetName(env:Item){
 const branch=env?.branch?.replace(/^refs\/heads\//,'')
 const role=branch==='main'||branch==='master'?'主干分支 ':branch?'独立分支 ':'分支待核对'
 return role+(branch||'')+'（'+(env?.location||'目标未知')+'）'
}
export function deliveryStage(state:Item,issueId:number):string{
 const issue=state.issues?.find((i:Item)=>i.id===issueId)
 if(issue?.state!=='resolved'||issue.resolved_rev!==issue.definition_rev)return ''
 const proposal=state.notes?.filter((n:Item)=>n.issue_id===issueId&&n.kind==='artifact').sort((a:Item,b:Item)=>b.id-a.id)[0]
 if(!proposal)return ''
 const r=state.requests?.find((r:Item)=>r.kind==='adoption'&&r.issue_id===issueId&&parse(r.details).artifact===proposal.id)
 if(proposal.handoff)return handoffStage(proposal)
 if(!r)return '已交接'
 if(r.decision==='decline_result')return '未采用'
 const target=state.snapshots?.find((s:Item)=>s.artifact===proposal.id)
 if(!r.decision){
   const v=state.events?.filter((e:Item)=>e.issue_id===issueId&&['verify_queued','verify_result','verify_finished'].includes(e.kind)&&target&&parse(e.result).artifact===proposal.id&&parse(e.result).oid===target.oid).sort((a:Item,b:Item)=>b.id-a.id)[0]
   const check=parse(v?.result).stage
   return check==='passed'?'复验通过 · 待验收':check==='queued'?'等待自动复验':check==='failed'?'复验未通过':check==='running'?'复验中':check==='interrupted'?'复验中断':'已交接 · 待验收'
 }
 if(r.decision!=='adopt')return '已关闭'
 if(!target)return '已采用'
 const receipt=state.applications?.filter((a:Item)=>a.artifact_id===proposal.id).sort((a:Item,b:Item)=>b.id-a.id)[0]
 const live=publication(state,target,receipt)
 if(live)return live.title
 if(receipt)return ({pending:'写入中',failed:'写入失败',applied:'已写入 · 上线待核实'} as Item)[receipt.stage]||'写入待核查'
 const env=state.environments?.find((e:Item)=>e.id===target.environment&&!e.retired_at)
 if(!env?.branch)return '已采用 · 目标待核实'
 const grant=state.grants?.some((g:Item)=>g.issue_id===(r.to_issue_id||issueId)&&g.environment_id===env.id&&g.operation==='apply'&&g.resource===env.branch&&g.valid&&(!g.artifact||g.artifact===proposal.id))
 return grant?'已采用 · 待写入':'已采用 · 待授权'
}

export function handoffStage(n:Item){
 const label=({queued:'等待复验',running:'复验中',passed:'复验通过',failed:'复验未通过',interrupted:'复验中断',unconfigured:'未配置复验'} as Item)[n.check]
 return label?'项目内交接 · '+label:'项目内交接'
}
export function handoffsFor(state:Item,note:Item){
 const children=new Set<number>()
 for(const i of state.issues||[])if(i.parent_id===note.issue_id)children.add(i.id)
 for(const d of state.deps||[])if(d.consumer_id===note.issue_id)children.add(d.provider_id)
 const sources:Item[]=parse(state.events?.find((e:Item)=>e.id===note.event_id)?.result).sources||[]
 for(const s of sources)children.add(s.provider)
 return (state.notes||[]).filter((n:Item)=>n.handoff&&children.has(n.issue_id))
 .map((n:Item):Item=>({...n,included:sources.some(s=>s.provider===n.issue_id&&s.artifact===n.id&&s.oid===n.evidence_ref)})) as Item[]
}
