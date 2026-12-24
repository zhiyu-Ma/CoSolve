import {type Item,recent,find} from './model'

// Only quote a complete, short opening. Mixed or technical text stays intact in the source.
const technical=/[{}`]|(?:^|\s)[$>#]|#\d|\b(?:git|sha\w*|diff|commit|refs|head|npm|node|python\d*|go test|cosolve-check|json|v\d+|[a-f\d]{7,64})\b|\w+_\w+|[\w-]+\.[a-z]{1,10}\b|\/[\w.-]+\/|--\w|分支|提交号|命令|代码差异|日志|复验通过|文件树|版本号|基线|构建|事件号|第\s*\d+\s*版|测试全过|测试通过|回归通过|通过全部测试|[a-z]+:\/\/|\b(?:PASS|FAIL|stderr|stdout|docker|curl|make|pytest|pnpm|yarn)\b/i
export function opening(value?:string){
 const first=value?.trim().split(/\r?\n/)[0]||''
 return first.length<=120&&!technical.test(first)&&/[\u3400-\u9fff]/.test(first)?first:''
}

export function knowledge(state:Item,query:string){
 const grouped=new Map<number,Item[]>()
 // Issues can have an explicit conclusion even when no overview was saved.
 const conclusions=recent(state.events||[]).filter(e=>['resolve','confirm_resolution'].includes(e.kind))
 for(const e of conclusions){
   if(!grouped.has(e.issue_id))grouped.set(e.issue_id,[])
   grouped.get(e.issue_id)!.push({id:-e.id,event_id:e.id,issue_id:e.issue_id,kind:'conclusion',body:e.reason})
 }
 for(const n of recent(state.notes||[])){
   if(!grouped.has(n.issue_id))grouped.set(n.issue_id,[])
   grouped.get(n.issue_id)!.push(n)
 }
 const term=query.trim().toLowerCase()
 return [...grouped].flatMap(([id,notes])=>{
   notes.sort((a,b)=>b.event_id-a.event_id)
   const issue=find(state.issues,id)!
   if(!issue)return []
   const hits=notes.filter(n=>[issue.title,n.body,n.context,n.evidence_ref,n.note_key].join(' ').toLowerCase().includes(term))
   if(!hits.length)return []
   const overview=notes.find(n=>n.kind==='overview')
   const proposal=notes.find(n=>n.kind==='artifact')
   // Never substitute a historical search hit for the current overview.
   const conclusion=notes.find(n=>n.kind==='conclusion')
   const current=overview||(issue.state==='resolved'&&conclusion)||proposal||notes[0]
   return [{issue,current,proposal,hits,notes}]
 })
}

export function statusOf(state:Item,n:Item){
 if(n.kind==='conclusion')return find(state.issues,n.issue_id)?.state==='resolved'?'解决判断':'历史判断'
 if(n.kind!=='artifact')return n.kind==='overview'?'认知概览':'记录'
 const decision=state.selections.find((s:Item)=>s.artifact===n.id)?.decision
 if(decision==='decline_result')return '已放弃'
 if(decision!=='adopt')return '候选成果'
 if(state.applications.some((a:Item)=>a.artifact_id===n.id&&a.stage==='applied'))return '已写入 · 上线情况未核实'
 return state.snapshots.some((s:Item)=>s.artifact===n.id)?'已采用 · 尚未确认写入':'已采用'
}

// Positive IDs are preserved for existing request URLs. Other entries have stable,
// disjoint IDs so closing an item never redirects its link to the next decision.
export function personal(state:Item,follow:Item[]){
 const issues:Item[]=state.issues||[]
 const open=recent(state.requests||[]).filter(r=>['open','processing'].includes(r.stage))
 const rank=(r:Item)=>r.stage==='processing'?2:r.kind==='escalation'?1:0
 const items=open.filter(r=>{
   if(r.recipient_id!==state.me)return false
   const target=find(issues,r.to_issue_id)
   return !r.to_issue_id||target&&target.owner_id===state.me&&['active','resolved'].includes(target.state)
 }).sort((a,b)=>rank(b)-rank(a))
 for(const f of follow){
   const i=f.executor
   if(!f.mine||!['active','resolved'].includes(i.state))continue
   const matches=(g:Item)=>g.issue_id===i.id&&g.operation==='apply'&&g.environment_id===f.env.id&&g.resource===f.env.branch
   // While permission is outstanding only its recipient can move this forward.
   if(!f.unknown&&!f.writing&&!state.grants.some((g:Item)=>g.valid&&matches(g))&&open.some(r=>r.kind==='grant'&&matches(r)))continue
   items.push({id:-4*f.id,issue_id:i.id,kind:'continuation',follow:f})
 }
 const runs=new Map<number,Item>()
 for(const r of state.runs||[])runs.set(r.issue_id,r)
 for(const i of issues){
   if(i.state==='resolved'&&i.owner_id===state.me&&i.resolved_rev&&i.resolved_rev!==i.definition_rev)
     items.push({id:-4*i.id-1,issue_id:i.id,kind:'recheck'})
   const r=runs.get(i.id)
   const parent=find(issues,i.parent_id)
   const supervisor=i.parent_id?(parent&&['active','resolved'].includes(parent.state)&&parent.owner_id):i.decision_person_id
   if(i.state==='active'&&supervisor===state.me&&r&&r.owner_epoch===i.owner_epoch&&
     r.agent_id===i.owner_id&&['failed','unknown'].includes(r.phase)&&
     !items.some(q=>q.issue_id===i.id&&q.kind==='escalation'))
     items.push({id:-4*r.id-2,issue_id:i.id,kind:'incident',run:r})
 }
 return items
}
