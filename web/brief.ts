import type {Item} from './model'
const split=(s?:string)=>(s||'').split(/(?<=[。！？])|\r?\n/).map(x=>x.trim()).filter(Boolean)
const boundary=/未测|未部署|未实测|未接|未连|未上|未验证|未在|尚未|暂未|不支持|不包含|不包括|仅限|仅在|仍在|仍需|前提|除外|无法|不适用|未覆盖|未实现|不能|仅支持|必须|只有|受限|限制|待确认|仅供|只限|只支持|暂不|例外|只在|尚需|仅通过|仍由|尚无|但|除非|需要在/
const technical=/\b(?:git|npm|diff|sha|commit|refs|node|docker|curl|go test|pytest|python|PASS|FAIL|[a-f0-9]{7,64})\b|[{}\x60]|[\w-]+\.[a-z]{1,9}\b|--\w|https?:\/\/|[\\/][\w.-]+[\\/]|日志|命令|提交号|文件树|基线/i
const historical=/^(原来|以前|此前|过去|之前|原先|旧版|原本)/
const human=(p:string)=>/[一-鿿]/.test(p)&&!technical.test(p)

// A run's closing statement has no artifact ID. Show it only if the run
// submitted just this result. Older versions keep their own summary.
export function resultWrapUp(state:Item,note:Item){
 const events:Item[]=(state.events||[]).filter((e:Item)=>e.issue_id===note.issue_id)
 const source=events.find(e=>e.id===note.event_id)
 if(!source?.run_id||!source.actor_id)return
 const run=events.filter(e=>e.run_id===source.run_id&&e.actor_id===source.actor_id)
 const end=run.filter(e=>e.kind==='resolve'&&e.id>note.event_id).sort((a,b)=>b.id-a.id)[0]
 if(!end)return
 const ids=new Set(run.map(e=>e.id))
 const notes:Item[]=state.notes.filter((n:Item)=>n.issue_id===note.issue_id&&ids.has(n.event_id))
 if(notes.some(n=>n.kind==='artifact'&&n.id!==note.id))return
 const details=notes.filter(n=>n.kind==='detail'&&n.event_id>note.event_id&&n.event_id<end.id)
 const overview=notes.find(n=>n.kind==='overview'&&n.event_id>note.event_id&&n.event_id<end.id)
 return {conclusion:end.reason?.trim(),details,overview}
}
function shorten(s:string,max:number){
 const chars=Array.from(s)
 return chars.length<=max?s:chars.slice(0,max-1).join('')+'…'
}
// Bind evidence to this submission window. Don't silently reuse a summary
// from a later revision or another run of the same issue.
export function decision(state:Item,note:Item){
 const events:Item[]=state.events||[]
 const history:Item[]=(state.notes||[]).filter((n:Item)=>n.issue_id===note.issue_id&&n.event_id<note.event_id).sort((a:Item,b:Item)=>b.event_id-a.event_id)
 const start=history.find(n=>n.kind==='artifact')?.event_id||0
 const source=events.find(e=>e.id===note.event_id)
 const related=history.filter(n=>{
   const e=events.find(e=>e.id===n.event_id)
   return n.event_id>start&&e&&source&&source.actor_id&&source.actor_id===e.actor_id&&source.run_id===e.run_id
 })
 const wrap=resultWrapUp(state,note)
 const overview=wrap?.overview||related.find(n=>n.kind==='overview')
 const details=[...related.filter(n=>n.kind==='detail'),...(wrap?.details||[])]
 const abstract=split(overview?.body).filter(human)
 const content=split(note.body).filter(human)
 const summary=(abstract.length?abstract:content).filter(t=>!historical.test(t))
 const title=state.issues.find((i:Item)=>i.id===note.issue_id)
 const context=events.filter(e=>e.issue_id===title?.parent_id&&e.kind==='report_progress').sort((a,b)=>b.id-a.id)[0]
 const snap=state.snapshots?.find((s:Item)=>s.artifact===note.id)
 const check=snap&&events.filter(e=>e.issue_id===note.issue_id&&['verify_queued','verify_result','verify_finished'].includes(e.kind)).sort((a,b)=>b.id-a.id).map(e=>{
   try{return JSON.parse(e.result)}catch{return {}}
 }).find(r=>r.artifact===note.id&&r.oid===snap.oid)
 const verification=({queued:'等待自动复验',passed:'独立复验通过',failed:'独立复验未通过',running:'独立复验中',interrupted:'独立复验中断'} as Item)[check?.stage]||(snap?'尚未独立复验':'')
 const evidence=[overview,note,...details].filter((n):n is Item=>!!n)
 const warnings=[...new Set(evidence.flatMap(n=>[...split(n.body).filter(t=>boundary.test(t)),...split(n.context)]))]
 for(const line of split(wrap?.conclusion))if(boundary.test(line)&&!warnings.includes(line))warnings.push(line)
 const current=warnings.filter(t=>!historical.test(t))
 const safe=current.filter(t=>human(t)&&!/(?:verification token|encrypt key|webhook|sdk|[a-z]+_id)\b/i.test(t))
 const rank=(s:string)=>/未在|无法|仍需|未测/.test(s)?4:/未上|未连|未接|未验证/.test(s)?3:/未实现|不支持|仍在|仍由/.test(s)?2:1
 const restrictions=safe.sort((a,b)=>rank(b)-rank(a))
 const intro=summary.filter(s=>!restrictions.includes(s)).join('')||summary[0]
 const text=shorten(intro||title?.title||'请核对交付说明',122)
 const compact=restrictions.filter(t=>!text.includes(t)&&!restrictions.some(other=>other!==t&&other.endsWith(t)))
 // When several records describe the same risk, give the next kind of
 // limitation space too. All original wording stays in the evidence panel.
 const preview=compact.length>2?[compact[0],compact.find(t=>rank(t)!==rank(compact[0]))||compact[1]]:compact
 const warning=preview.map(t=>shorten(t,96)).join(' ')
 const more=current.length>safe.length||compact.length>2||compact.some(s=>s.length>96)
 const files:string[]=[]
 for(const line of (snap?.diff||'').split('\n')){
   const match=line.match(/^diff --git a\/(.*?) b\/(.*)$/)
   if(match)files.push(match[2])
 }
 return {text,warning,more,warnings,overview,details,context,verification,files,check}
}
