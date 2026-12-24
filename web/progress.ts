import type {Item} from './model'

export function currentRuns(state:Item,issue:Item){
 return (state.runs||[]).filter((r:Item)=>r.issue_id===issue.id&&r.owner_epoch===issue.owner_epoch&&r.agent_id===issue.owner_id).sort((a:Item,b:Item)=>b.id-a.id) as Item[]
}

export function myWork(state:Item){
 const issues:Item[]=state.issues||[]
 const byId=new Map(issues.map(i=>[i.id,i]))
 const latest=new Map<number,Item>()
 for(const run of state.runs||[]){
   const i=byId.get(run.issue_id)
   if(!i||i.owner_epoch!==run.owner_epoch||i.owner_id!==run.agent_id||i.state==='terminated')continue
   if((i.parent_id?byId.get(i.parent_id)?.owner_id:i.decision_person_id)!==state.me)continue
   if((latest.get(i.id)?.id||0)<run.id)latest.set(i.id,run)
 }
 return [...latest.values()].sort((a,b)=>Number(!!a.ended_at)-Number(!!b.ended_at)||b.id-a.id).map(run=>({run,issue:byId.get(run.issue_id)!}))
}

export function elapsed(n:number){
 if(!Number.isFinite(n)||n<0)return '时间待核对'
 return (n>=3600?Math.floor(n/3600)+' 小时 ':'')+(n>=60?Math.floor(n/60)%60+' 分 ':'')+Math.floor(n%60)+' 秒'
}

export function progress(state:Item,issue:Item,run:Item){
 const notes=new Map<number,Item>()
 for(const n of state.notes||[])if(n.issue_id===issue.id)notes.set(n.event_id,n)
 const events:Item[]=(state.events||[]).filter((e:Item)=>e.issue_id===issue.id).sort((a:Item,b:Item)=>a.id-b.id)
 // The launch notice is emitted by the system and has no actor or run_id.
 const connected=events.find(e=>e.kind==='running'&&!e.actor_id&&e.reason==='运行 #'+run.id&&e.created_at>=run.started_at&&(!run.ended_at||e.created_at<=run.ended_at))
 const rows:{time:number,title:string,text:string}[]=[]
 const add=(time:number,title:string,text='')=>rows.push({time,title,text})
 add(run.started_at,'已提交任务')
 if(connected)add(connected.created_at,'助手已连接')
 const results:Item[]=[]
 let report='',reported=0,overview:Item|undefined
 for(const e of events){
   if(e.run_id!==run.id||e.actor_id&&e.actor_id!==run.agent_id)continue
   if(e.kind==='report_progress'||e.kind==='resolve'){
     report=e.reason
     reported=e.created_at
     add(reported,e.kind==='resolve'?'已提交结论':'进展',report)
   }
   const n=notes.get(e.id)
   if(e.kind!=='save_note'||!n)continue
   if(n.kind==='overview')overview=n
   if(n.kind==='artifact'){results.unshift(n);add(e.created_at,'已交付结果')}
 }
 if(run.ended_at)add(run.ended_at,phase(run,results.length))
 const signal=run.phase==='running'&&!run.ended_at?run.signal:null
 const activity=({working:'助手调用了工具',editing:'助手正在编辑文件',received:'助手已收到任务',activity:'助手有执行活动'} as Item)[signal?.kind]
 const last=rows.at(-1)!
 return {rows,results,report,overview,reported,phase:phase(run,results.length),
   lastAt:activity&&signal.at>last.time?signal.at:last.time,activity:activity&&signal.at>last.time?activity:''}
}

export function phase(run:Item,count=0){
 if(run.phase==='failed')return '运行失败'
 if(run.phase==='unknown')return '运行状态待核对'
 if(run.phase==='stopping')return '正在停止'
 if(run.ended_at)return run.exit_reason==='已确认停止'?'已停止':count?'已交付':'运行结束'
 if(run.phase==='starting')return '等待启动'
 return '运行中'
}
