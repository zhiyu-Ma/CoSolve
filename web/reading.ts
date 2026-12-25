import {type Item,recent,find,covers} from './model.ts'
import {handoffStage,publication} from './stage.ts'

// Quote verbatim. Only drop a technical suffix at a sentence or line boundary.
const technical=/[{}`]|(?:^|\s)[$>#]|#\d|\b(?:git|sha\w*|diff|commit|refs|head|npm|node|python\d*|go test|cosolve-check|json|v\d+|[a-f\d]{7,64})\b|\w+_\w+|[\w-]+\.[a-z]{1,10}\b|\/[\w.-]+\/|--\w|分支|提交号|命令|代码差异|日志|复验通过|文件树|版本号|基线|构建|事件号|第\s*\d+\s*版|测试全过|测试通过|回归通过|通过全部测试|[a-z]+:\/\/|\b(?:PASS|FAIL|stderr|stdout|docker|curl|make|pytest|pnpm|yarn)\b/i
const qualification=/但|仅限|只限|前提|条件|除外|除非|如果|否则|然而|仍|尚|未|无法|不支持|例外|限制|暂时|仅在|只有|失败|不能|不适用|并非|其余|依赖于/
export function opening(value?:string){
 const source=value?.trim()
 if(!source)return ''
 const parts=source.split(/(?<=[。！？])|\r?\n/).filter(Boolean)
 const boundary=parts.findIndex(part=>technical.test(part))
 const tail=boundary<0?'':parts.slice(boundary).join('')
 // A technical sentence can itself qualify the claim. In doubt leave it in the original.
 if(qualification.test(tail))return ''
 const business=boundary<0?parts:parts.slice(0,boundary)
 const quote=business.join('\n').replace(/([。！？])\n/g,'$1').trim()
 if(!quote||!/[一-鿿]/.test(quote)||/[，、：；]$/.test(quote))return ''
 if(quote.length<=170)return quote
 const key=business.filter(line=>qualification.test(line))
 const summary=[...new Set([business[0],...key])].join('')
 return summary.length<=230?summary+'（完整说明见原文）':'有较长的结论和适用条件，请展开原文核对。'
}

export type Change={
 id:number, time:number, issue:number, label:string, text:string,
 tone:'note'|'done'|'attention', before?:string, context?:string, provider?:number, note?:number
}

// Read-only projection. A previous conclusion must come from the same series,
// and a check or a write belongs to the exact sealed result it refers to.
export function timeline(state:Item):Change[]{
 const local=(v:Item)=>v.project_id==null||v.project_id===state.project?.id
 const rows=(k:string):Item[]=>(state[k]||[]).filter(local)
 const issues=new Set(rows('issues').map(i=>i.id))
 const notes=rows('notes').filter(n=>issues.has(n.issue_id))
 const byEvent=new Map(notes.map(n=>[n.event_id,n]))
 const byId=new Map(notes.map(n=>[n.id,n]))
 const versions=new Map(rows('snapshots').map(s=>[s.artifact,s.oid]))
 const writes=new Map(rows('applications').map(a=>[a.event_id,a]))
 const series=new Map<string,string>()
 const changes:Change[]=[]
 for(const e of rows('events').sort((a,b)=>a.id-b.id)){
   const issue=e.issue_id
   if(!issues.has(issue)||!e.created_at)continue
   const point:Change={id:e.id,time:e.created_at,issue,label:'',text:'',tone:'note'}
   const reason=opening(e.reason)
   if(e.kind==='save_note'){
     const note=byEvent.get(e.id)
     if(!note||note.issue_id!==issue||!['overview','artifact'].includes(note.kind))continue
     point.note=note.id
     point.text=opening(note.body)
     point.context=opening(note.context)
     if(note.context?.trim()&&!point.context)point.context='另有适用条件，请查阅原文。'
     if(note.kind==='overview'){
       const key=JSON.stringify([issue,note.note_key])
       const summary=[point.text,point.context].filter(Boolean).join(' ')
       const prior=series.get(key)
       series.set(key,summary)
       if(!point.text||summary===prior)continue
       point.before=prior||undefined
       point.label=prior?'结论更新':'新发现'
     }else{
       point.label='提交方案'
       point.text||='有一份新方案可供查看。'
     }
   }else if(e.kind==='report_progress'){
     const block=/^阻塞于 #([1-9]\d*)[：:]\s*(.+)$/u.exec(e.reason?.trim())
     if(block){
       point.label='报告阻塞'
       point.tone='attention'
       if(issues.has(Number(block[1])))point.provider=Number(block[1])
       point.text=opening(block[2])||'具体原因见当时的进展记录。'
     }else if(e.reason?.startsWith('已恢复推进 · ')){
       point.label='恢复推进'
       point.tone='done'
       point.text=opening(e.reason.slice('已恢复推进 · '.length))
     }else{
       if(!reason)continue
       point.label='进展'
       point.text=reason
     }
   }else if(e.kind==='apply'){
     const a=writes.get(e.id), n=byId.get(a?.artifact_id)
     if(!a||!n||a.stage==='pending')continue
     point.issue=n.issue_id
     point.note=n.id
     point.time=a.finished_at||e.created_at
     point.label=a.stage==='applied'?'已写入':a.stage==='failed'?'写入失败':'写入待核查'
     point.tone=a.stage==='applied'?'done':'attention'
     point.text=a.stage==='applied'?'已更新团队共用版本，是否上线需另行确认。':'请核对写入记录后再决定下一步。'
   }else if(e.kind==='adopt'||e.kind==='verify_finished'){
     const result=JSON.parse(e.result||'{}')
     const n=byId.get(result.artifact)
     if(!n||n.issue_id!==issue||n.kind!=='artifact')continue
     point.note=n.id
     if(e.kind==='adopt'){
       point.label='已采用'
       point.text=opening(n.body)||'已选定这一方案。'
       point.context='采用只记录选择。'
       point.tone='done'
     }else{
       if(!result.oid||versions.get(n.id)!==result.oid)continue
       point.label=result.stage==='passed'?'验证通过':result.stage==='failed'?'验证未通过':'验证中断'
       point.tone=result.stage==='passed'?'done':'attention'
       point.text=result.stage==='passed'?'这份方案通过了独立检查。':'可在该任务的验证记录中核对原因。'
     }
   }else{
     const labels:Record<string,string>={goal:'新建目标',redefine:'要求调整',resolve:'本项完成',confirm_resolution:'结论已复核',reopen:'重新打开',pause:'已暂停',resume:'继续推进',terminate:'已终止'}
     point.label=labels[e.kind]
     if(!point.label)continue
     point.text=reason
     if(['resolve','confirm_resolution','resume'].includes(e.kind))point.tone='done'
     if(['redefine','pause','reopen','terminate'].includes(e.kind))point.tone='attention'
   }
   changes.push(point)
 }
 return changes.sort((a,b)=>a.time-b.time||a.id-b.id)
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
   const conclusion=issue.state==='resolved'?notes.find(n=>n.kind==='conclusion'):undefined
   const adopted=notes.find(n=>n.kind==='artifact'&&state.selections.some((d:Item)=>d.artifact===n.id&&d.decision==='adopt'))
   // An older overview or an unselected proposal never replaces the latest judgment.
   const current=[overview,conclusion,adopted].find(n=>opening(n?.body))
   const text=opening(current?.body)
   return [{issue,current,text,hits,notes}]
 }).sort((a,b)=>b.notes[0].event_id-a.notes[0].event_id)
}

export function statusOf(state:Item,n:Item){
 if(n.kind==='conclusion')return find(state.issues,n.issue_id)?.state==='resolved'?'解决判断':'历史判断'
 if(n.kind!=='artifact')return n.kind==='overview'?'结论概览':'记录'
 if(n.handoff)return handoffStage(n)
 const decision=state.selections.find((s:Item)=>s.artifact===n.id)?.decision
 if(decision==='decline_result')return '已放弃'
 if(decision!=='adopt')return '候选成果'
 const live=publication(state,state.snapshots.find((s:Item)=>s.artifact===n.id),recent(state.applications).find(a=>a.artifact_id===n.id))
 if(live)return live.title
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
   const matches=(g:Item)=>covers(g,f.id)&&g.issue_id===i.id&&g.operation==='apply'&&g.environment_id===f.env.id&&g.resource===f.env.branch
   // While permission is outstanding only its recipient can move this forward.
   if(!f.live&&!f.unknown&&!f.writing&&!state.grants.some((g:Item)=>g.valid&&matches(g))&&open.some(r=>r.kind==='grant'&&matches(r)))continue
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
