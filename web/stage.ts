import type {Item} from './model'
const parse=(v:any)=>{try{return typeof v==='string'?JSON.parse(v):v||{}}catch{return {}}}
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
 if(!r)return '已交接'
 if(r.decision==='decline_result')return '未采用'
 const target=state.snapshots?.find((s:Item)=>s.artifact===proposal.id)
 if(!r.decision){
   const v=state.events?.filter((e:Item)=>e.issue_id===issueId&&['verify_result','verify_finished'].includes(e.kind)&&target&&parse(e.result).artifact===proposal.id&&parse(e.result).oid===target.oid).sort((a:Item,b:Item)=>b.id-a.id)[0]
   const check=parse(v?.result).stage
   return check==='passed'?'复验通过 · 待验收':check==='failed'?'复验未通过':check==='running'?'复验中':check==='interrupted'?'复验中断':'已交接 · 待验收'
 }
 if(r.decision!=='adopt')return '已关闭'
 if(!target)return '已采用'
 const receipt=state.applications?.filter((a:Item)=>a.artifact_id===proposal.id).sort((a:Item,b:Item)=>b.id-a.id)[0]
 if(receipt)return ({pending:'写入中',failed:'写入失败',applied:'已写入 · 上线待核实'} as Item)[receipt.stage]||'写入待核查'
 const env=state.environments?.find((e:Item)=>e.id===target.environment&&!e.retired_at)
 if(!env?.branch)return '已采用 · 目标待核实'
 const grant=state.grants?.some((g:Item)=>g.issue_id===(r.to_issue_id||issueId)&&g.environment_id===env.id&&g.operation==='apply'&&g.resource===env.branch&&g.valid)
 return grant?'已采用 · 待写入':'已采用 · 待授权'
}
