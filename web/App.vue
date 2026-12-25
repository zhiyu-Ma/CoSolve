<script setup lang="ts">
import {ref,computed,onMounted,nextTick,watch,defineAsyncComponent} from 'vue'
import {opening,knowledge,statusOf,personal,type Change} from './reading'
import ReviewPanel from "./ReviewPanel.vue"
import Replay from './Replay.vue'
import GoalRecap from "./GoalRecap.vue"
import DevelopDialog from './DevelopDialog.vue'
import DecisionBrief from './DecisionBrief.vue'
import ScopePreview from './ScopePreview.vue'
import PlanDraft from './PlanDraft.vue'
import RunPulse from './RunPulse.vue'
import Delegations from './Delegations.vue'
import ResultReader from './ResultReader.vue'
import MessageChannels from './MessageChannels.vue'
import {myWork} from './progress'
import {deliveryStage,targetName,publication} from './stage'
import './human.css'
import Dependencies from './Dependencies.vue'
import {indexProject,progressAction,matches as matchesIssue,providerOptions} from './relations'
import {Bot,ArrowRight,ChevronDown,Waypoints,ClipboardCheck,Inbox,Settings2,Layers,ChevronRight,UserRound,Clock3,Plus,LogOut,CheckCircle2,ArrowUpRight,X,History,BookOpen,FolderGit2,Activity} from 'lucide-vue-next'
import {applicationStep,covers,matchingGrants,writerFor,type Item,api,makeId,label,dt,parse,find,recent,permissions,forms,fields} from './model'
import './style.css'
const RelationView=defineAsyncComponent(()=>import('./RelationView.vue'))
const nav=[{page:0,name:'待我处理',icon:Inbox},{page:5,name:'我的委派',icon:Activity},{page:4,name:'关系图',icon:Waypoints}]
const tabs=['当前进展','说明与依据','活动记录','环境与订阅'],tabIcons=[Activity,BookOpen,History,FolderGit2]
const page=ref(0),tab=ref(0),sel=ref(0),rid=ref(0),pid=ref(0),search=ref(''),busy=ref(false),loading=ref(true)
const s=ref<Item>({}),auth=ref({user:'',password:''}),err=ref(''),msg=ref(''),op=ref(''),form=ref<Item>({}),hint=ref('')
const all=(k:string):Item[]=>s.value[k]||[]
const awaitingProject=computed(()=>!!pid.value&&s.value.project?.id!==pid.value)
const projectFailure=ref('')
const placeholders:Record<string,string>={
 title:'例如，让成员在常用聊天工具里收到待办',criteria:'谁在什么场景下操作，看到什么结果？',
 scope:'先覆盖哪些人或渠道？什么必须保留？哪些事情暂时不做？',
 reason:'说明判断依据或操作原因',context:'在哪些条件下可以复用这个结论？',description:'说明擅长的任务和使用限制'
}
const who=(id:number)=>find(all('members'),id)?.name||'待分配'
const issue=(id:number)=>find(all('issues'),id)
const me=computed(()=>s.value.me)
const can=(key:string)=>me.value===s.value.project?.creator_id||all('permissions').some(r=>r.person_id===me.value&&r.action===key)
const open=(r:Item)=>['open','processing'].includes(r.stage)
const pending=computed(()=>personal(s.value,follow.value))
const decisionGroups=computed(()=>{
 const sets=new Map<string,Item[]>()
 for(const r of pending.value){
   const key=r.decision_group||(['adoption','evaluation'].includes(r.kind)?'delivery'+r.issue_id:'request'+r.id)
   if(!sets.has(key))sets.set(key,[])
   sets.get(key)!.push(r)
 }
 return [...sets.values()].map(group=>group.sort((a,b)=>Number(a.kind==='evaluation')-Number(b.kind==='evaluation')))
})
const earlier=computed(()=>pending.value.filter(r=>r.kind==='adoption'&&r.issue_id===req.value?.issue_id&&r.id<req.value?.id))
const batch=computed(()=>decisionGroups.value.find(g=>g.some(r=>r.id===req.value?.id))||[])
const adoptionWait=computed(()=>{
 if(req.value?.kind!=='adoption'||!reviewSnapshot.value)return ''
 const e=all('events').filter(r=>r.issue_id===req.value!.issue_id&&['verify_queued','verify_result','verify_finished'].includes(r.kind))
  .filter(r=>{const d=parse(r.result);return d.artifact===reviewSnapshot.value.artifact&&d.oid===reviewSnapshot.value.oid})
 if(!e.some(r=>r.kind==='verify_queued'))return ''
 const {stage,detail}=parse(recent(e)[0].result)
 if(stage==='interrupted')return (detail||'复验中断')+'。可在「原文与技术详情」中重新复验。'
 return stage==='passed'?'':stage==='running'||stage==='queued'?'系统会自动复验，完成后再确认采用。':'复验尚未通过，请展开「原文与技术详情」核对原因并重新复验，或请负责人修订。'
})
const delegated=computed(()=>myWork(s.value))
const inspecting=ref(0)
const resultNote=computed(()=>all('notes').find(n=>n.id===inspecting.value&&n.kind==='artifact'))
function seeResult(id:number){inspecting.value=id}
watch([pid,()=>s.value.me],()=>{inspecting.value=0})
const projectMenu=ref<HTMLDetailsElement>()
const inspect=ref(false)
const req=computed(()=>page.value===0?(rid.value?find(pending.value,rid.value):decisionGroups.value[0]?.[0]):undefined)
const expired=computed(()=>page.value===0&&!!rid.value&&!req.value)
const previous=computed(()=>all('requests').find(r=>r.id===rid.value&&r.recipient_id===me.value))
const requestLabel=(r:Item)=>({
 recheck:'复核旧结论',incident:'运行异常',continuation:r.follow?.title,adoption:'是否采用这一版？',evaluation:'目标达到了吗？'
} as Item)[r.kind]||label(r.kind)
function option(r:Item){
 const n=r.follow?.note||artifact(r)
 const peers=pending.value.filter(x=>x.issue_id===r.issue_id&&x.kind===r.kind)
 const index=peers.length>1?'选项 '+(peers.indexOf(r)+1)+' · ':''
 return index+requestLabel(r)+' · '+(opening(n?.body)||issue(n?.issue_id||r.issue_id)?.title)
}
const mine=computed(()=>all('issues').filter(i=>i.owner_id===me.value))
const current=computed(()=>issue(req.value?.issue_id||sel.value)||(page.value===0?mine.value[0]:all('issues')[0]))
const i=computed<Item>(()=>current.value||{})
const owner=computed(()=>i.value.owner_id===me.value&&['active','resolved'].includes(i.value.state))
const canDevelop=computed(()=>owner.value&&all('members').some(m=>m.kind==='agent'&&m.enabled)&&all('environments').some(e=>!e.retired_at))
async function followDevelopment(id:number,run:number){
 form.value.confirmed=true
 op.value=''
 const project=form.value.project,from=location.hash
 if(pid.value!==project)return
 try{
   await refresh()
   if(project!==pid.value||from!==location.hash||!issue(id))return
   goFromGraph(id,0)
   if(run)msg.value='已委派。可在「我的委派」查看进展。'
 }
 catch{err.value='已创建子问题 #'+id+'，请刷新核对。'}
}
const upper=computed(()=>i.value.parent_id?issue(i.value.parent_id)?.owner_id===me.value:i.value.decision_person_id===me.value)
const manage=computed(()=>i.value.parent_id?upper.value:can('manage_goals'))
const related=(k:string)=>recent(all(k).filter(r=>r.issue_id===i.value.id))
const run=computed(()=>related('runs')[0])
const ws=computed(()=>all('workspaces').find(r=>r.issue===i.value.id))
const notes=computed(()=>related('notes'))
const invitation=computed(()=>related('requests').find(r=>r.kind==='invite'&&open(r)))
const adopted=computed(()=>all('selections').filter(r=>r.decision==='adopt').map(r=>r.artifact))
const model=computed(()=>{
 const data=indexProject(s.value)
 for(const node of data.ordered)node.stage=deliveryStage(s.value,node.id)
 return data
})
const selectedNode=computed(()=>model.value.byId.get(i.value.id))
const providerSearch=ref('')
const candidates=computed(()=>selectedNode.value?providerOptions(model.value,selectedNode.value):[])
// 即使切回同一项目，也忽略上一次访问时发出的刷新。
let projectEpoch=0
watch(pid,()=>{
 projectEpoch++
 projectFailure.value=err.value=msg.value=''
 search.value='';inspect.value=false
},{flush:'sync'})
function graph(id:number,net=false,sample=0){go(4,id,net?1:0,sample)}
const anchor=ref(0)
function showSource(point:Change){
 // Browser Back should return to the selected moment, including older revisions.
 history.replaceState(history.state,'','#'+[pid.value,4,point.issue,tab.value,0,point.id].join('/'))
 go(1,point.issue,point.note?1:2,point.note||point.id)
}
watch(()=>[page.value,tab.value,rid.value,sel.value,awaitingProject.value].join('/'),()=>{
 if(page.value===1&&rid.value&&[1,2].includes(tab.value))
   nextTick(()=>document.querySelector('.source-hit')?.scrollIntoView({block:'center'}))
})
function goFromGraph(id:number,t=0){go(1,id,t)}
const groups=computed(()=>{
 const rows=knowledge(s.value,search.value)
 const main=rows.filter(row=>row.text||search.value.trim())
 const other=rows.filter(row=>!row.text&&!search.value.trim())
 return [{fold:false,rows:main},{fold:true,rows:other}].filter(group=>group.rows.length)
})
const env=(id:number)=>find(all('environments'),id)?.location
const snap=(id:number):any=>all('snapshots').find(r=>r.artifact===id)
const artifact=(r:Item):any=>find(all('notes'),parse(r.details).artifact)
const location=window.location
const notice=(e:number)=>find(all('events'),e)
const actions=computed(()=>{
 let a:string[]=[]
 if(owner.value)a.push('report_progress',...(i.value.state==='active'?['resolve']:['reopen']),...(i.value.resolved_rev&&i.value.resolved_rev!==i.value.definition_rev?['confirm_resolution']:[]),'child')
 a.push('send_feedback')
 if(i.value.state!=='terminated'){
 if(manage.value)a.push(invitation.value?'withdraw':'assign','redefine')
 if(upper.value)a.push(...(i.value.state==='active'?['pause']:i.value.state==='paused'?['resume']:[]),'terminate')
 if((upper.value||can('manage_agents'))&&find(all('members'),i.value.owner_id)?.kind==='agent')a.push(run.value&&!run.value.ended_at?'stop':'start')
 }
 return a
})
function go(p:number,id=0,t=0,r=0){
 moreOpen.value=false;if(projectMenu.value)projectMenu.value.open=false
 location.hash=[pid.value,p,id,t,r].join('/')
}
const moreOpen=ref(false)
const checking=ref(false),applying=ref(false),elapsed=ref(0)
const pendingWrite=computed(()=>all('applications').some(a=>a.stage==='pending'))

const blocked=computed(()=>applying.value||pendingWrite.value)
let previewId=0
let timer:number
watch(msg,v=>{clearTimeout(timer);if(v)timer=window.setTimeout(()=>msg.value='',4200)})
const children=computed(()=>all('issues').filter(r=>r.parent_id===i.value.id))
const feedback=computed(()=>related('events').filter(e=>['report_progress','send_feedback'].includes(e.kind)).slice(0,4))
const requests=computed(()=>recent(all('requests')).filter(r=>r.issue_id===i.value.id||r.to_issue_id===i.value.id))
const review=computed(()=>req.value?.kind==='adoption'&&artifact(req.value))
const reviewSnapshot=computed(()=>review.value&&snap(review.value.id))
const agent=computed(()=>find(all('members'),i.value.owner_id)?.kind==='agent')
const primary=computed(()=>{
 const order=agent.value?['stop',...(run.value?.ended_at&&i.value.state==='resolved'?['send_feedback']:[]),...(!ws.value&&all('environments').length&&!run.value?['workspace']:[]),'start','send_feedback']:['confirm_resolution','resume','report_progress','assign','send_feedback']
 return order.find(k=>k==='workspace'&&upper.value||actions.value.includes(k))!
})
const shortcuts=computed(()=>[primary.value,...(owner.value?['child']:[])])
const extra=computed(()=>actions.value.filter(k=>!shortcuts.value.includes(k)))
const selectedCode=ref(0),justApplied=ref(0)
function resetSelection(){
 inspect.value=false
 justApplied.value=0
 selectedCode.value=page.value===1?rid.value:0
}
const results=computed(()=>{
 const ids=all('requests').filter(r=>r.decision==='adopt'&&(r.to_issue_id||r.issue_id)===i.value.id)
   .map(r=>({id:artifact(r)?.id,event:r.close_event_id}))
 for(const a of all('applications'))if(a.executor_id===i.value.id)ids.push({id:a.artifact_id,event:a.event_id})
 return [...new Set(ids.sort((a,b)=>b.event-a.event).map(r=>r.id))].filter(snap).map(id=>find(all('notes'),id)!)
})
const latest=computed(()=>{
 const map=new Map<number,Item>()
 for(const a of all('applications'))map.set(a.artifact_id,a)
 return map
})
const liveFor=(id:number)=>publication(s.value,snap(id),latest.value.get(id))
const handled=(id:number)=>latest.value.get(id)?.stage==='applied'||['included','assigned'].includes(liveFor(id)?.kind||'')
const outstanding=computed(()=>results.value.filter(n=>!handled(n.id)))
const chosen=computed(()=>find(results.value,selectedCode.value)||outstanding.value[0]||results.value[0])
const liveChosen=computed(()=>liveFor(chosen.value?.id))
const receipt=computed(()=>latest.value.get(chosen.value?.id))
const writingChosen=computed(()=>applying.value&&form.value.project===pid.value&&form.value.artifact===chosen.value?.id)
const step=computed(()=>writingChosen.value?'正在写入，请等待回执':
 applicationStep(s.value,i.value,find(all('environments'),snap(chosen.value.id).environment)!,receipt.value,chosen.value.id))
const showContinuation=computed(()=>chosen.value&&(liveChosen.value||outstanding.value.length>0||justApplied.value===chosen.value.id))
const versions=computed(()=>recent(all('notes')).filter(n=>snap(n.id)))
const replay=computed(()=>rid.value?find(versions.value,rid.value):versions.value.find(n=>n.issue_id===i.value.id)||versions.value[0])
function playback(id:number){
 const n=find(versions.value,id)
 go(1,n?.issue_id||i.value.id,4,id)
}
const follow=computed(()=>recent(all('requests')).flatMap(r=>{
 if(r.decision!=='adopt')return []
 const executor=issue(r.to_issue_id||r.issue_id)
 const id=parse(r.details).artifact
 const env=find(all('environments'),snap(id)?.environment)
 const a=latest.value.get(id)
 if(!executor||!env||handled(id))return []
 const live=liveFor(id)
 const writing=applying.value&&form.value.project===pid.value&&form.value.artifact===id
 const step=writing?'正在写入，请等待回执':live?.title||((a?.stage==='failed'?'写入失败 · ':'')+applicationStep(s.value,executor,env,a,id))
 const title=live?.title||(a?.stage==='unknown'?'写入待核查':a?.stage==='failed'?'写入失败':writing||a?.stage==='pending'?'正在写入':step.startsWith('待应用')?'待应用':'待授权')
 return [{id,executor,env,note:artifact(r),title,live,unknown:a?.stage==='unknown',writing:writing||a?.stage==='pending',mine:writerFor(s.value,executor,id)===me.value,step,check:a?.stage==='unknown'||a?.stage==='failed'}]
}).sort((a,b)=>Number(b.mine)-Number(a.mine)||Number(b.check)-Number(a.check)))
watch(()=>req.value?.id,id=>{
 if(page.value===0&&form.value.issue&&op.value)op.value=''
})
watch([pid,()=>i.value.id,()=>req.value?.id,rid,page],resetSelection,{immediate:true})
const pairedGoal=computed(()=>{
 if(!review.value||i.value.parent_id||i.value.state!=='resolved'||i.value.definition_rev!==i.value.resolved_rev)return
 if(batch.value.filter(r=>r.kind==='adoption').length!==1)return
 const events=related('events'),event=events.find(e=>e.id===review.value.event_id)
 if(!event||related('notes').some(n=>n.kind==='artifact'&&n.event_id>event.id))return
 const done=events.find(e=>['resolve','reopen','confirm_resolution'].includes(e.kind))
 if(done?.kind!=='resolve'||done.id<=event.id||done.actor_id!==event.actor_id||done.run_id!==event.run_id)return
 if(events.some(e=>e.id>event.id&&e.id<done.id&&['assign','reopen','redefine'].includes(e.kind)))return
 return batch.value.find(r=>r.kind==='evaluation'&&r.source_event_id===done.id&&parse(r.details).revision===i.value.definition_rev)
})
const taskNote=computed(()=>req.value?.follow?.note||review.value||(req.value?.kind==='grant'&&artifact(req.value)))
const summary=computed(()=>{
 const r=req.value!
 if(r.kind==='incident')return r.run.phase==='failed'?'助手运行失败，请核对原因后决定是否重新启动。':'暂时无法确认助手是否仍在运行，请先核查。'
 if(r.kind==='recheck')return '要求已调整，请复核之前的结论。'+(opening(i.value.criteria)||'')
 if(r.kind==='grant'){
   const related=follow.value.find(f=>covers(r,f.id)&&f.executor.id===r.issue_id&&f.env.id===r.environment_id&&r.operation==='apply'&&f.env.branch===r.resource)
   if(related)return opening(related.note.body)||issue(related.note.issue_id)?.title
 }
 if(taskNote.value)return issue(taskNote.value.issue_id)?.title
 return opening(r.reason)||opening(i.value.criteria)||'请展开原文核对具体要求。'
})
function feedbackOn(id:number){
 go(1,id)
 window.addEventListener('hashchange',()=>nextTick(()=>{if(page.value===1&&i.value.id===id)show('send_feedback')}),{once:true})
}
const impact:Record<string,string>={
 invite:'接受后由你负责推进这个问题。',adoption:'采用后，后续工作以这版为候选。放弃会关闭这条待办，保留记录。',grant:'授予后可在指定范围内执行操作。',reminder:'报告后更新反馈期限，问题仍需单独解决。',evaluation:'只记录目标是否达成。即使认可目标，采用和写入也要另行确认。',escalation:'你的判断会作为上层意见留档。'
}
const reviewSection=ref<HTMLElement>()
function viewResult(){
 if(reviewSection.value)(reviewSection.value as HTMLDetailsElement).open=true
 reviewSection.value?.scrollIntoView({block:'start'})
}
const scopedNote=computed(()=>find(all('notes'),form.value.forNote))
function applyStep(n:Item){
 if(writerFor(s.value,i.value,n.id)!==me.value||!snap(n.id)||liveFor(n.id))return
 show('scopePreview',{forNote:n.id})
}
function scopeFingerprint(data:Item,id:number,executor:number){
 const target=data.snapshots.find((r:Item)=>r.artifact===id)
 const env=find(data.environments,target?.environment)
 const actor=find(data.issues,executor)
 if(!env||env.retired_at||!env.branch||!actor||writerFor(data,actor,id)!==data.me||
    !['active','resolved'].includes(actor.state)||
    !data.requests.some((r:Item)=>r.kind==='adoption'&&r.decision==='adopt'&&
      (r.to_issue_id||r.issue_id)===executor&&parse(r.details).artifact===id))return ''
 const receipt=recent(data.applications).find(a=>a.artifact_id===id)
 if(receipt&&receipt.stage!=='failed'||publication(data,target,receipt))return ''
 const grants=matchingGrants(data,executor,env.id,env.branch,id)
 const canGrant=data.project.creator_id===data.me||data.permissions.some((p:Item)=>p.person_id===data.me&&p.action==='grant_resources')
 return JSON.stringify([data.project.id,data.me,actor.version,target.oid,env.id,env.location,env.branch,canGrant,grants,receipt?.id])
}
async function confirmScope(renew=false){
 if(busy.value||op.value!=='scopePreview')return
 const original=form.value
 const key=scopeFingerprint(s.value,original.forNote,original.issue)
 busy.value=true
 try{
   if(!await refreshInBackground()||op.value!=='scopePreview'||form.value!==original)return
   if(!key||i.value.id!==original.issue||key!==scopeFingerprint(s.value,original.forNote,original.issue)){
     op.value='';err.value='目标或权限发生变化，请重新查看授权范围。';return
   }
   const environment=snap(original.forNote).environment
   const branch=find(all('environments'),environment)!.branch
   const grants=matchingGrants(s.value,original.issue,environment,branch,original.forNote)
   const scope={environment,forNote:original.forNote}
   if(grants.length&&!renew)show('apply',{...scope,artifact:original.forNote,grant:grants[0].id})
   else {
     const v=await api('preview',{project:pid.value,issue:original.issue,environment})
     if(op.value!=='scopePreview'||form.value!==original||v.branch!==branch||!v.head)return
     show(can('grant_resources')?'grant':'request_grant',{...scope,artifact:original.forNote,expected:v.head})
   }
 }catch(e:any){op.value='';err.value=e.message||'无法核对目标，请稍后重试'}finally{busy.value=false}
}
async function finishPlan(){
 form.value.confirmed=true
 const {project,issue}=form.value
 op.value=''
 if(project===pid.value&&await refreshInBackground()&&project===pid.value)graph(issue)
}
const graphProgress=computed(()=>op.value==='报告阻塞'||op.value==='更新进展')
function route(){
 inspecting.value=0
 if(graphProgress.value||form.value.forNote||op.value==='plan')op.value=''
 moreOpen.value=false;inspect.value=false
 window.scrollTo(0,0)
 document.querySelector('main')?.scrollTo(0,0)
 const [project,p,id,t,r,moment]=location.hash.slice(1).split('/').map(Number)
 anchor.value=moment||0
 page.value=p||0;sel.value=id||0;tab.value=t||0;rid.value=r||0
 if(project!==pid.value&&project){op.value='';pid.value=project;refreshInBackground()}
}
window.addEventListener('hashchange',route)
let refreshSequence=0,acceptedSequence=0
async function refresh(){
 const epoch=projectEpoch,sequence=++refreshSequence
 try{
   const data=await api('state',{project:pid.value})
   if(epoch!==projectEpoch||sequence<acceptedSequence)return false
   acceptedSequence=sequence
   if(projectFailure.value===err.value)err.value=''
   projectFailure.value=''
   data.receivedAt=Math.floor(Date.now()/1000)
   s.value=data;pid.value=data.project?.id||0
   return true
 }catch(e:any){
   if(epoch!==projectEpoch||sequence<acceptedSequence)return false
   acceptedSequence=sequence
   if(e.status===401&&s.value.user){
     op.value='';pid.value=0;s.value={};err.value='登录已过期，请重新登录。'
     return false
   }
   projectFailure.value=e.message
   if(e.status===409&&pid.value){
     // Discard the old project's controls and data when access is revoked.
     s.value={user:s.value.user,projects:all('projects').filter(p=>p.id!==pid.value)}
     op.value=''
   }
   throw e
 }
}
async function firstProject(){
 pid.value=0
 if(await refreshInBackground())go(0)
}
function refreshInBackground(){
 return refresh().catch(e=>{err.value=e.message})
}
// Keep edits bound to the version that opened the dialog. Refresh verification
// events only. A full state replacement could retarget an open decision.
let polling=false
async function refreshVerification(){
 const ref=s.value,project=pid.value,epoch=projectEpoch
 if(polling||!op.value||!ref.snapshots?.length)return
 polling=true
 try{
   const fresh=await api('state',{project})
   if(epoch!==projectEpoch||ref!==s.value||!op.value||fresh.me!==ref.me||fresh.project?.id!==project)return
   const known=new Set(ref.events.map((e:Item)=>e.id))
   const updates=fresh.events.filter((e:Item)=>{
     if(known.has(e.id)||!['verify_queued','verify_result','verify_finished'].includes(e.kind))return false
     const v=parse(e.result)
     return ref.snapshots.some((sn:Item)=>sn.artifact===v.artifact&&sn.oid===v.oid&&find(ref.notes,sn.artifact)?.issue_id===e.issue_id)
   })
   if(updates.length)ref.events=[...ref.events,...updates].sort((a,b)=>a.id-b.id)
 }catch(e:any){
   if(epoch===projectEpoch&&ref===s.value&&(e.status===401||e.status===409))await refreshInBackground()
 }finally{polling=false}
}
watch(op,(current,prior)=>{
 if(prior&&!current&&!busy.value&&!applying.value&&s.value.user&&(!['plan','develop'].includes(prior)||!form.value.confirmed))refreshInBackground()
})
onMounted(async()=>{
 try{if(await refresh())route()}catch{}finally{loading.value=false}
 setInterval(()=>{
   if(!s.value.user||busy.value)return
   if(!op.value)refreshInBackground()
   else refreshVerification()
 },6000)
})
async function login(){
 busy.value=true;err.value=''
 try{await api('login',auth.value);auth.value.password='';if(await refresh())route()}catch(e:any){err.value=e.message}finally{busy.value=false}
}
async function logout(){await api('logout');pid.value=0;location.hash='';s.value={};msg.value='';err.value=''}
const admin=['project','member','disable','permission','agent','default','settings','preaccept','register','external','goal']
function show(k:string,more:Item={}){
 if(blocked.value){err.value='正在应用成果，请稍后再提交操作。你可以继续浏览。';return}
 previewId++;checking.value=false
 providerSearch.value=''
 moreOpen.value=false
 op.value=k;err.value='';msg.value='';hint.value=''
 const base=graphProgress.value?issue(more.issue):admin.includes(k)?{}:i.value
 if(!base){op.value="";return}
 if(graphProgress.value){
   if(!progressAllowed(k,more)){op.value='';return}
   more={provider:more.provider,providerVersion:issue(more.provider)?.version}
 }
 form.value={action:k,project:pid.value,issue:base.id||0,version:base.version||0,command:makeId(),...more}
 const f=form.value
 if(k==='adopt')f.closeEarlier=[]
 if(k==='withdraw')f.request=invitation.value?.id
 if(k==='redefine')Object.assign(f,{title:base.title,criteria:base.criteria,scope:base.scope})
 if(k==='goal'||k==='child'){f.person=me.value;if(k==='goal')f.decision=me.value}
 if(k==='save_note'){f.kind='overview';f.key='overview'}
 if(k==='artifact'){f.key='code';f.kind='artifact';f.git=ws.value?1:0;f.action='save_note'}
 if(k==='subscribe'){f.source='issue';f.once=1;f.mode='notify';f.event_kind='resolve'}
 if(k==='workspace')f.mode='write'
 if(['grant','approve_grant'].includes(k))f.delegate=0
 if(k==='settings')f.seconds=s.value.project.feedback_seconds
 if(k==='grant'||k==='request_grant'){f.operation='apply';f.resource=find(all('environments'),more.environment??all('environments')[0]?.id)?.branch||''}
 if(k==='apply'||k==='preview'||k==='workspace'||k==='grant'||k==='request_grant')f.environment=more.environment??all('environments')[0]?.id
 if(k==='grant'&&can('grant_resources'))f.grant=0
 if(more.forNote&&['grant','request_grant'].includes(k)){
   const until=new Date(Date.now()+30*60*1000)
   f.until=new Date(until.getTime()-until.getTimezoneOffset()*60000).toISOString().slice(0,16)
 }
 if(k==='send_feedback')f.origin=0
 if(k==='apply')preview()
 nextTick(()=>document.querySelector<HTMLElement>('dialog input,dialog textarea,dialog select')?.focus())
}
async function preview(){
 const id=++previewId
 checking.value=true;hint.value='';err.value=''
 try{const result=await api('preview',form.value)
 if(id!==previewId||!op.value)return
 hint.value=result.branch+' · '+result.head+'\n'+(result.diff||'')
 const bound=find(all('grants'),form.value.grant)
 if(op.value==='apply'&&bound?.expected&&bound.expected!==result.head){
   delete form.value.expected
   err.value='目标已变化，请返回核对页，重新申请单次授权。'
 }else form.value.expected=result.head
 }catch(e:any){if(id===previewId&&op.value)err.value=e.message}
 finally{if(id===previewId)checking.value=false}
}
const keys=computed(()=> (forms[op.value]||'reason').split(' ').filter(k=>{
 const f=form.value
 if(f.forNote&&['grant','request_grant','apply'].includes(op.value)&&['operation','environment','artifact','grant','delegate'].includes(k))return false
 if(op.value==='approve_grant'&&k==='delegate'&&req.value?.details&&parse(req.value.details).artifact)return false
 if(op.value!=='subscribe')return true
 if(k==='provider')return f.source==='issue'
 if(k==='ref')return f.source==='external'
 if(k==='next'||k==='period')return f.source==='timer'&&(k!=='period'||!f.once)
 return true
}))
const opts=(k:string):any[][]|undefined=>{
 const codes=(names:string[])=>names.map(v=>[v,label(v)])
 switch(k){
 case 'person':case 'decision':return [...all('members').filter(m=>m.enabled&&(k!=='decision'&&op.value!=='permission'||m.kind==='human')).map(m=>[m.id,m.name+(m.is_default?' · 默认':'')]),...(['goal','child'].includes(op.value)?[[0,'暂不分配']]:[])]
 case 'permission':return codes(permissions)
 case 'kind':return codes(['overview','detail'])
 case 'git':return [[0,'报告或实验结论'],[1,'Git 提交']]
 case 'provider':
   if(op.value==='depend')return candidates.value.filter(n=>matchesIssue(n,providerSearch.value)).map(n=>[n.id,'#'+n.id+' '+n.title+' · '+n.name+(n.root!==selectedNode.value?.root?' · 跨目标':'')])
   return all('issues').filter(r=>r.id!==i.value.id).map(r=>[r.id,'#'+r.id+' '+r.title])
 case 'origin':return [[0,'以本人名义'],...mine.value.filter(r=>r.id!==i.value.id).map(r=>[r.id,'#'+r.id+' '+r.title])]
 case 'mode':return op.value==='workspace' ? [['write','独立可写'],['read','只读快照']]:codes(['notify','wake','record'])
 case 'once':return [[1,'仅一次'],[0,'持续']]
 case 'delegate':case 'on':return [[0,'否'],[1,'是']]
 case 'source':return codes(['issue','timer','external'])
 case 'environment':return all('environments').map(r=>[r.id,targetName(r)])
 case 'artifact':return all('notes').filter(r=>adopted.value.includes(r.id)&&snap(r.id)?.environment===form.value.environment&&!liveFor(r.id)&&(!latest.value.has(r.id)||latest.value.get(r.id)?.stage==='failed')).map(r=>[r.id,'#'+r.id+' '+r.note_key+' v'+r.rev+' · '+r.evidence_ref])
 case 'grant':return [...(op.value==='grant'?[[0,'直接授予']]:[]),...all('grants').filter(g=>g.valid&&(op.value==='grant'?g.can_delegate:g.issue_id===i.value.id&&(op.value!=='apply'||g.operation==='apply'&&g.environment_id===form.value.environment&&g.resource===find(all('environments'),form.value.environment)?.branch))).map(g=>[g.id,'#'+g.id+' · '+g.operation+' '+g.resource])]
 }
}
function change(k:string){
 if(k==='kind')form.value.key=form.value.kind==='overview'?'overview':''
 if(k==='environment'&&form.value.operation==='apply')form.value.resource=find(all('environments'),form.value.environment)?.branch||''
 if(k==='environment'&&op.value==='apply'){delete form.value.grant;delete form.value.artifact;delete form.value.expected;preview()}
 if(k==='source')for(const key of ['provider','ref','next','period'])delete form.value[key]
}
async function submitApply(f:Item){
 applying.value=true;elapsed.value=0;op.value=''
 const start=Date.now()
 const timer=window.setInterval(()=>elapsed.value=Math.floor((Date.now()-start)/1000),1000)
 try{
   const result=await api('do',f)
   err.value=''
   if(pid.value===f.project&&i.value.id===f.issue){
     selectedCode.value=f.artifact
     if(result.stage==='applied')justApplied.value=f.artifact
   }
   if(result.stage==='applied')msg.value=find(all('grants'),f.grant)?.artifact?'已写入，单次授权已自动收回':'已写入团队共用内容'
   else err.value=result.detail||'写入未确认，请核对应用记录。'
 }catch(e:any){
   err.value=e instanceof TypeError||e instanceof SyntaxError?'连接中断，写入结果待核对。请先查看应用记录，勿重复提交。':e.message
 }finally{
   clearInterval(timer)
   applying.value=false
   try{await refresh()}catch{err.value='无法刷新应用记录，请重新连接后核对，勿重复提交。'}
 }
}
function progressAllowed(action:string,f:Item){
 return page.value===4&&!rid.value&&action===progressAction(model.value,me.value,f.issue,f.provider)
}
async function submit(){
 if(busy.value||blocked.value||checking.value)return
 busy.value=true;err.value=''
 try{
 if(op.value==='preview'){await preview();return}
 const f={...form.value}
 if(op.value==='goal'&&!f.criteria?.trim())f.criteria='先说明计划，交付可查看的结果，列明验证情况和仍需确认的事项。'
 if(f.forNote&&['grant','request_grant'].includes(op.value)&&(!f.until||Date.parse(f.until)<=Date.now())){
   err.value='请选择未来的到期时间。';return
 }
 delete f.forNote
 if(op.value==='apply'){await submitApply(f);return}
 if(graphProgress.value){
   const action=op.value
   const reason=f.reason?.trim().replace(/[\r\n]+/g,' ')
   if(!reason)return
   // Background refresh pauses while a dialog is open. Recheck both ends
   // without silently rebasing the report onto a newer version.
   if(!await refresh()||op.value!==action||form.value.command!==f.command)return
   if(f.project!==pid.value||issue(f.issue)?.version!==f.version||
      issue(f.provider)?.version!==f.providerVersion||!progressAllowed(action,f)){
     err.value='依赖、问题或负责人已变化，请取消后重新核对。'
     return
   }
   f.action='report_progress'
   f.reason=action==='报告阻塞'?'阻塞于 #'+f.provider+'：'+reason:'已恢复推进 · '+reason
   delete f.provider
   delete f.providerVersion
 }
 for(const k of ['next','until'])if(f[k])f[k]=Math.floor(Date.parse(f[k])/1000)
 for(const k of ['seconds','period'])if(f[k])f[k]=Number(f[k])
 const result=await api('do',f)
 if(op.value==='project')pid.value=result.project
 msg.value=result.detail||label(op.value)+' · 已记录'
 if(result.stage&&result.stage!=='applied'){err.value=msg.value;msg.value=''}
 op.value='';if(!await refresh())return
 const decision=f.action==='adopt'?find(all('requests'),f.request):undefined
 if(decision&&snap(artifact(decision)?.id)&&pending.value.some(r=>r.follow?.id===artifact(decision).id))go(0,0,0,-4*artifact(decision).id)
 else if(page.value===0&&f.issue&&f.action!=='goal')go(0)
 else if(result.issue&&page.value===4)graph(result.issue)
 else if(result.issue)go(1,result.issue)
 if(f.action==='project')go(0)
 }catch(e:any){err.value=e.message;await refreshInBackground()}finally{busy.value=false}
}
const answer:Record<string,string[]>={invite:['accept','reject'],adoption:['adopt','decline_result'],grant:['approve_grant','decline_grant'],reminder:['report_progress'],evaluation:['evaluate'],escalation:['evaluate']}
const info:Record<string,string>={child:'选择 Codex 等智能助手后，可进入子问题准备独立环境并启动。',workspace:'修改代码请选择独立可写。这里的修改不会自动进入公共分支。',grant:'授权给当前问题。请核对目标、操作和分支，授权后还需单独应用。',adopt:'仅记录选择，不会授权或写入。',approve_grant:'仅授予本次范围内的权限，写入仍须单独操作。',apply:'请核对已采用版本、所选授权和公共分支。确认后将实际执行快进写入。',terminate:'终止后停止订阅和催问，历史记录保留。',recycle:'请先核对差异。回收会移除工作区中尚未保存的内容。',report_progress:'报告进展会重新计算反馈期限。解决问题需要单独操作。',assign:'邀请人后需待本人接受。分配 Agent 后另行启动。',preaccept:'为本项目预先接受发给自己的负责邀请。'}
</script>
<style scoped>
.older-choices{margin-top:14px;padding:14px;background:#f5f7fc;border-radius:10px}
.older-choices small{display:block}
.older-choices label{font-weight:400;margin-top:8px;overflow-wrap:anywhere}
.older-choices input{vertical-align:middle;width:16px;height:16px;margin:0 8px 2px 0;accent-color:var(--blue)}
</style>
<template>
<div v-if="loading" class="empty">正在连接项目…</div>
<div v-else-if="!s.user" class="login"><form @submit.prevent="login" class="sheet">
 <div class="line logo"><span class="mark"><Layers/></span>CoSolve</div>
 <h1>登录协作空间</h1><p class="sub">和团队、Codex 一起推进项目。</p>
 <label>本机账号<input autocomplete="username" v-model="auth.user" required></label>
 <label>密码<input type="password" autocomplete="current-password" v-model="auth.password" required></label>
 <p class="error" v-if="err">{{err}}</p><button class="primary" :disabled="busy">登录</button>
</form><div class="art" aria-hidden="true"><div class="orbit"><div><Layers/></div><span><Bot/></span><span><UserRound/></span><span><CheckCircle2/></span></div><h2>从目标到成果</h2><p>拆分问题　 /　 委派任务　 /　 审阅成果</p></div></div>
<div v-else class="shell" @keydown.esc="moreOpen=false">
<header><div class="line top"><div class="line logo"><span class="mark"><Layers/></span><b class="brand">CoSolve</b></div>
 <select aria-label="当前项目" v-if="s.project||awaitingProject" :value="pid" @change="location.hash=($event.target as HTMLSelectElement).value+'/0/0/0/0'"><option v-if="awaitingProject&&!find(all('projects'),pid)" :value="pid" disabled>项目 #{{pid}}</option><option v-for="p in s.projects" :value="p.id">{{p.name}}</option></select>
 <details class="project-menu" ref="projectMenu"><summary aria-label="项目菜单"><ChevronDown/></summary>
 <div class="menu"><button @click="projectMenu!.open=false;show('project')"><Plus/>新建项目</button><button v-if="s.project&&!awaitingProject" @click="go(3)"><Settings2/>项目设置</button></div></details>
 <nav v-if="s.project&&!awaitingProject"><button v-for="{page:p,name,icon} in nav" :class="{selected:p===page||p===4&&(page===1||page===2)}" @click="go(p,p===4?i.id:0)"><component :is="icon"/>{{name}}<em v-if="p===0&&pending.length">{{decisionGroups.length}}</em></button></nav>
<div class="spacer"/><span class="avatar">{{s.user.slice(0,1).toUpperCase()}}</span><b>{{s.user}}</b><button class="icon" title="退出" @click="logout"><LogOut/></button></div>
</header>
<div v-if="blocked" class="writing" role="status">
 <span class="spin"/>正在写入团队共用内容<span v-if="applying"> · 已等待 {{elapsed}} 秒</span>
 <small>可继续浏览，完成后会自动更新。请勿重复提交。</small>
</div>
<div class="toast" role="status" v-if="!op&&(err||msg)" :class="{error:err}" @click="err=msg=''">{{err||msg}} <X/></div>
<section v-if="awaitingProject" class="empty project-transition">
 <template v-if="projectFailure"><Layers/><h2>暂时无法打开项目 #{{pid}}</h2><p>{{projectFailure}}</p>
 <button class="primary" @click="firstProject">查看可访问的项目</button></template>
 <span v-else role="status">正在打开项目…</span>
</section>
<section v-else-if="!s.project" class="empty"><Layers/><h2>创建第一个项目</h2><p>在项目中邀请成员、设定目标和共享证据。</p><button class="primary" @click="show('project')">新建项目</button></section>
<main v-else-if="page===5" class="work-desk">
 <Delegations :key="pid" :state="s" @open="go(1,$event)" @result="seeResult" @graph="graph($event)"/>
</main>
<div v-else-if="page<2" class="layout">
<main v-if="page?current:all('issues').length||expired" :class="{inbox:!page}">
 <template v-if="tab===4&&page===1">
  <h1>版本回放</h1>
  <select v-if="versions.length" aria-label="选择封存成果" :value="replay?.id||0" @change="playback(Number(($event.target as HTMLSelectElement).value))">
    <option disabled value="0">成果不可用</option>
    <option v-for="n in versions" :key="n.id" :value="n.id">#{{n.id}} · {{issue(n.issue_id)?.title}} · {{n.note_key}} v{{n.rev}} · {{snap(n.id).oid.slice(0,12)}}</option>
  </select>
  <Replay v-if="replay" :key="replay.id" :note="replay" :snapshot="snap(replay.id)" :state="s" @go="go" @refresh="refreshInBackground"/>
  <p v-else>暂无可回放的封存成果。</p>
 </template>
 <template v-else>
 <section v-if="!page" class="priority">
  <div class="heading desk-heading" v-if="pending.length"><strong><Inbox/> 待我处理 · {{decisionGroups.length}} 项</strong>
   <select v-if="pending.length>1||expired&&pending.length" aria-label="切换待办" :value="req?.id||0" @change="go(0,0,0,Number(($event.target as HTMLSelectElement).value))">
    <option v-if="expired" disabled value="0">选择其他待办</option>
    <template v-for="g in decisionGroups" :key="g[0].id">
      <option v-if="g.length===1" :value="g[0].id">{{option(g[0])}}</option>
      <optgroup v-else :label="issue(g[0].issue_id)?.title+' · '+g.length+' 个选择'">
       <option v-for="r in g" :key="r.id" :value="r.id">{{option(r)}}</option>
      </optgroup>
    </template>
   </select>
  </div>
  <div class="expired" v-if="expired">
   <b>{{previous&&!open(previous)?label(previous.stage):'已失效或不可办理'}} · 只读</b>
   <template v-if="previous">
    <h2>{{issue(previous.issue_id)?.title}}</h2>
    <p>{{previous.decision==='adopt'?'已采用':previous.decision==='decline_result'?'已放弃':requestLabel(previous)}}　{{opening(artifact(previous)?.body)||opening(previous.outcome)}}</p>
    <details v-if="artifact(previous)"><summary>原文与决定依据</summary><p>{{artifact(previous).body}}</p><p>{{previous.outcome}}</p></details>
    <button v-if="snap(artifact(previous)?.id)" @click="playback(artifact(previous).id)">查看成果历史</button>
    <button v-if="previous.decision==='adopt'&&snap(artifact(previous)?.id)" @click="go(1,previous.to_issue_id||previous.issue_id,0,artifact(previous).id)">查看采用后续</button>
    <button v-else @click="go(1,previous.issue_id,2)">查看问题记录</button>
   </template>
   <button @click="go(0)">前往待办</button>
  </div>
  <div v-if="!req&&!expired" class="clear desk-empty"><CheckCircle2/><h2>暂无待办</h2><p>需要你决定的事情会出现在这里。</p>
   <button v-if="delegated.length" @click="go(5)">查看委派进展 <ArrowRight/></button>
   <button v-else-if="can('manage_goals')" class="primary" @click="show('goal')"><Plus/>新建目标</button>
  </div>
 </section>
 <template v-if="page||req">
 <div v-if="!req" class="line crumb"><button class="link" @click="go(1,i.parent_id||i.id)">{{i.parent_id?issue(i.parent_id)?.title:'项目目标'}} <ArrowUpRight/></button><ChevronRight/> #{{i.id}}<em :class="i.state">{{label(i.state)}}</em></div>
 <div class="heading"><h1>{{req?.follow?issue(req.follow.note.issue_id)?.title:i.title}}</h1>
 <div v-if="!req" class="buttons actions">
 <button v-for="k in shortcuts" :class="{primary:k===primary&&k!=='stop'}" @click="show(k)"><Plus v-if="k==='child'"/>{{k==='start'?'启动 '+who(i.owner_id):label(k)}}</button>
 <button v-if="owner" @click="show('plan')"><Waypoints/>拆解目标</button>
 <button v-if="canDevelop" @click="show('develop')"><Bot/>委派开发</button>
 <button v-if="extra.length" @click="moreOpen=!moreOpen" :aria-expanded="moreOpen">更多<ChevronDown/></button>
 <div v-if="moreOpen" class="dismiss" @click="moreOpen=false"></div><div v-if="moreOpen" class="menu"><button v-for="k in extra" :class="{danger:k==='terminate'}" @click="show(k)">{{label(k)}}</button></div>
 </div></div>
 <div v-if="!req" class="meta"><span><Bot v-if="agent"/><UserRound v-else/>{{who(i.owner_id)}}{{i.owner_id===me?'（我）':''}}</span><span v-if="run&&tab!==0&&tab!==2"><Activity/>{{run.phase==='exited'?'运行结束':label(run.phase)}}</span><span v-if="i.next_feedback_at&&i.state==='active'"><Clock3/>下次反馈 {{dt(i.next_feedback_at)}}</span>
 </div>
 <RunPulse v-if="page&&(tab===0||tab===2)&&run" :key="i.id" :state="s" :issue="i" @result="seeResult"/>
 <p class="warn" v-if="page&&i.resolved_rev&&i.resolved_rev!==i.definition_rev">要求已调整，旧结论待复核</p>
 <section class="continuation" v-if="page&&tab===0&&chosen&&showContinuation" aria-label="采用后续">
 <div class="heading"><b>已采用 · 后续 {{outstanding.length}} 项</b>
 <button class="link" @click="seeResult(chosen.id)">查看结果</button>
 <button class="link" @click="viewResult">核对原文 ↗</button></div>
 <select v-if="results.length>1" aria-label="切换已采用成果" :value="chosen.id" @change="selectedCode=Number(($event.target as HTMLSelectElement).value)">
 <option v-for="n in results" :key="n.id" :value="n.id">{{handled(n.id)?'历史':'跟进'}} · {{results.indexOf(n)+1}} · {{opening(n.body)||issue(n.issue_id)?.title}}</option></select>
 <small>{{opening(chosen.body)||issue(chosen.issue_id)?.title}}</small>
 <div v-if="liveChosen" class="heading">
 <strong role="status">{{liveChosen.title}}</strong>
 <button v-if="liveChosen.task" @click="go(1,liveChosen.task)">查看整合任务</button>
 <button v-else-if="liveChosen.kind==='diverged'&&canDevelop" class="primary" @click="show('develop',{forNote:chosen.id})">交给助手整合</button>
 </div>
 <small v-if="liveChosen">{{liveChosen.text}}{{liveChosen.kind==='diverged'&&!canDevelop?'请先确认负责人并配置可用助手。':''}}</small>
 <div v-else class="heading">
 <strong role="status">{{receipt?.stage==='failed'?'写入失败 · ':receipt?.stage==='applied'?'已应用 · ':''}}{{receipt?.stage==='applied'?'已完成写入':step.replace('分支','')}}</strong>
 <button v-if="writerFor(s,i,chosen.id)===me&&(!receipt||receipt.stage==='failed')" class="primary" @click="applyStep(chosen)">核对授权与应用 <ArrowRight/></button>
 </div>
 <button class="link" v-if="receipt?.stage==='applied'&&outstanding.length" @click="selectedCode=outstanding[0].id">继续核对下一项 →</button>

 </section>
 <details v-if="page===1&&tab===0&&selectedNode" :key="i.id" class="local-map">
 <summary>局部关系与进展</summary>
 <GoalRecap :key="[s.project.id,me,i.id].join('.')" :state="s" :model="model" :root="selectedNode.root" :focus="i.id" :follow="follow" @go="go"/>
 </details>
 <details v-if="page&&tab===0" :key="[i.id,rid].join('.')" ref="reviewSection" class="technical" @toggle="inspect=($event.target as HTMLDetailsElement).open">
 <summary>技术详情与版本回放</summary>
 <button class="link" @click="playback(chosen?.id||0)">版本回放</button>
 <section v-if="inspect&&chosen"  :class="receipt?['receipt',receipt.stage]:'decision'">
 <label v-if="results.length>1&&!showContinuation">核对已采用成果
 <select v-model="selectedCode"><option disabled :value="0">最近处理 · #{{results[0]?.id}}</option>
 <option v-for="n in results" :key="n.id" :value="n.id">#{{n.id}} · {{env(snap(n.id).environment)}} · {{n.note_key}} v{{n.rev}}</option></select></label>
 <details :key="chosen.id" class="submission">
 <summary>{{receipt?.stage==='applied'?'历史写入回执':'已采用'}} · 查看成果说明</summary>
 <p>{{chosen.body}}</p><p v-if="chosen.context">{{chosen.context}}</p>
 </details>
 <button class="link" @click="playback(chosen.id)">回放成果 #{{chosen.id}} ↗</button>
 <ReviewPanel :key="chosen.id" :snapshot="snap(chosen.id)" :state="s" @refresh="refreshInBackground"/>
 </section>
 </details>
 <div class="decision" :class="{audit:reviewSnapshot,continuation:req.follow}" v-if="req" :key="req.id">
  <h3><strong>{{requestLabel(req)}}</strong> · {{req.actor_id?who(req.actor_id):req.follow?who(issue(taskNote.issue_id)?.owner_id):who(i.owner_id)}} <small v-if="batch.length>1">同一任务 · {{batch.length}} 项判断</small></h3>
  <p class="goal-line" v-if="i.criteria&&['evaluation','adoption'].includes(req.kind)"><b>你的要求</b>{{i.criteria}}</p>
  <DecisionBrief v-if="taskNote" :key="taskNote.id" :state="s" :note="taskNote"/>
  <p v-else class="brief">{{summary}}</p>
  <small v-if="req.follow?.live">{{req.follow.live.text}}{{req.follow.live.kind==='diverged'&&!canDevelop?'请先配置可用助手。':''}}</small>
  <small v-else-if="req.follow">{{req.follow.writing?'正在写入，请等待回执':req.follow.title==='写入待核查'?'请先核对实际结果，勿重复写入。':req.follow.title==='待授权'?'授权后仍需单独确认写入。':'确认写入会改变团队共用的内容。'}}</small>
  <small v-else>{{adoptionWait||impact[req.kind]}}<template v-if="reviewSnapshot&&!adoptionWait"> 写入项目还要单独授权和确认。</template></small>
  <p v-if="req.kind==='grant'&&parse(req.details).artifact" class="scope-explain">仅授权成果 #{{parse(req.details).artifact}} 写入一次，不可下放，使用后自动收回。</p>
  <p v-if="req.kind==='recheck'">{{opening(notes.find(n=>n.kind==='overview')?.body)||opening(related('events').find(e=>e.kind==='resolve')?.reason)}}</p>
  <p v-if="req.stage==='processing'">邀请已逾期，请及时处理。</p>
  <div class="buttons">
   <button v-if="taskNote" @click="seeResult(taskNote.id)"><BookOpen/>查看结果</button>
   <template v-if="req.follow">
    <button v-if="req.follow.live?.kind==='diverged'&&canDevelop" class="primary" @click="show('develop',{forNote:taskNote.id})">交给助手整合</button>
    <button v-else-if="!req.follow.live&&!req.follow.writing&&req.follow.title!=='写入待核查'" class="primary" @click="applyStep(taskNote)">核对授权与应用 <ArrowRight/></button>
    <button v-else @click="viewResult">核对写入记录</button>
   </template>
   <template v-else-if="req.kind==='recheck'">
    <button class="primary" @click="show('confirm_resolution')">确认复核</button><button @click="show('reopen')">重新打开</button>
   </template>
   <button v-else-if="req.kind==='incident'" class="primary" @click="go(1,i.id,2)">核查运行</button>
   <button v-else v-for="(k,index) in answer[req.kind]" :class="{primary:!index}" @click="show(k,{request:req.id})">{{label(k)}}</button>
   <button class="link" @click="go(1,i.id,0,req.follow?.id)">进入问题 ↗</button>
  </div>
  <details :key="i.id" ref="reviewSection" class="technical" @toggle="inspect=($event.target as HTMLDetailsElement).open">
   <summary>原文与技术详情</summary>
   <template v-if="inspect">
    <template v-if="taskNote&&snap(taskNote.id)">
     <button class="link" @click="playback(taskNote.id)">版本回放</button>
     <ReviewPanel :key="taskNote.id" :snapshot="snap(taskNote.id)" :state="s" :request="review?req:undefined" @refresh="refreshInBackground"/>
    </template>
    <details v-if="taskNote" class="submission"><summary>提交说明</summary><p>{{taskNote.body}}</p><p>{{taskNote.context}}</p><small>{{taskNote.note_key}} · {{taskNote.evidence_ref}}</small></details>
    <template v-if="req.kind==='recheck'"><p>{{related('revisions').find(v=>v.rev===i.resolved_rev)?.criteria}}</p><p>{{related('events').find(e=>e.kind==='resolve')?.reason}}</p></template>
    <p>{{req.reason}}</p><p>{{i.criteria}}</p>
    <p v-if="req.kind==='grant'">{{env(req.environment_id)}} · {{req.operation}} · {{req.resource}} · {{dt(req.requested_until)}}</p>
    <button class="link" @click="go(1,taskNote?.issue_id||i.id,1)">查看问题证据 ↗</button>
   </template>
  </details>
 </div>
 <template v-if="page">
 <template v-if="tab!==0">
 <button class="list" v-for="r in requests.filter(q=>open(q)&&q.recipient_id===me)" @click="go(0,r.issue_id,0,r.id)"><ClipboardCheck/>待我处理 · {{requestLabel(r)}}<ChevronRight/></button>
 </template>
 <p class="warn" v-if="!req&&agent&&!run&&upper">{{ws?'已准备工作区，可以启动':'先准备工作环境，再启动'}} {{who(i.owner_id)}}。<button v-if="!ws" class="link" @click="go(1,i.id,3)">查看环境</button></p>
 <p v-if="invitation&&req?.id!==invitation.id" class="warn">已邀请 {{who(invitation.to_person_id)}} · 待本人接受</p>
 <nav class="tabs"><button v-for="(n,k) in tabs" :class="{selected:k===tab}" @click="go(page,i.id,k,req?.id)"><component :is="tabIcons[k]"/>{{n}}</button></nav>
 <template v-if="tab===0">
 <details :key="i.id" open class="standards"><summary>解决标准</summary><p>{{i.criteria}}</p><p v-if="i.scope"><b>范围与约束　</b>{{i.scope}}</p>
 <details v-if="i.definition_rev>1"><summary>定义历史 · {{i.definition_rev}} 版</summary><p v-for="v in recent(all('revisions').filter(r=>r.issue_id===i.id))">v{{v.rev}} · {{v.title}} · {{v.criteria}} · {{v.scope}}<br>{{v.reason}} · {{who(v.author_id)}}</p></details>
 </details>
 <details v-if="feedback.length"><summary>最近反馈 · {{feedback.length}}</summary>
 <article v-for="e in feedback"><b>{{who(e.actor_id)}} · {{label(e.kind)}}</b><p>{{e.reason}}</p><small>{{dt(e.created_at)}}</small></article>
 </details>
 <details v-if="children.length"><summary>子问题 · {{children.length}}</summary><button class="list" v-for="r in children" @click="go(1,r.id)">#{{r.id}}　<b>{{r.title}}</b><span class="spacer"/>{{who(r.owner_id)}} <em :class="r.state">{{label(r.state)}}</em><ChevronRight/></button>
 </details>
 <details v-if="selectedNode?.incoming.length||selectedNode?.outgoing.length||owner"><summary>问题依赖</summary>
 <div class="line dep-heading"><h3>问题依赖</h3><div class="spacer"/><button class="link" @click="graph(i.id,true)"><Waypoints/>关系图</button>
 <button v-if="owner" @click="show('depend')"><Plus/>建立依赖</button></div>
 <Dependencies v-if="selectedNode" :model="model" :node="selectedNode" :editable="owner" @select="goFromGraph" @unlink="show('unlink',{provider:$event})"/>
 </details>
 <details v-if="requests.length"><summary>相关请求 · {{requests.length}}</summary><p v-for="r in requests">#{{r.id}} · {{label(r.kind)}} · {{who(r.recipient_id)}} · {{label(r.stage)}} {{r.outcome}}</p></details>
 </template>
 <template v-if="tab===1">
 <div class="buttons" v-if="owner"><button class="primary" @click="show('save_note')">补充说明</button><button @click="show('artifact')">提交成果</button></div>
 <p v-if="!notes.length">还没有说明或依据。</p>
 <article v-for="n in notes" :key="n.id" :class="{'source-hit':rid===n.id}"><h3>{{n.note_key}} · v{{n.rev}} <em v-if="adopted.includes(n.id)">已采用</em></h3><p>{{n.body}}</p><p>{{n.context}}</p><small>#{{n.id}} · {{n.evidence_ref}} · 事件 #{{n.event_id}}</small>
 <button class="link" v-if="snap(n.id)" @click="playback(n.id)">回放成果 #{{n.id}} ↗</button>
 <ReviewPanel compact v-if="snap(n.id)" :snapshot="snap(n.id)" :state="s" @refresh="refreshInBackground"/>
 </article>
 </template>
 <template v-if="tab===2">
 <article v-for="r in related('runs')">运行 #{{r.id}} · {{label(r.phase)}} · {{r.exit_reason}} · 交接序号 {{r.owner_epoch}}</article>
 <article :class="{'source-hit':rid===e.id}" v-for="e in recent(all('events')).filter(e=>[e.origin_issue_id,e.issue_id].includes(i.id))"><small>#{{e.id}} · {{dt(e.created_at)}} {{e.run_id?' · 运行 #'+e.run_id:''}}</small><h3>{{e.actor_id?who(e.actor_id):'系统'}} · {{label(e.kind)}}</h3><p>{{e.reason}}</p><details v-if="e.result"><summary>技术详情</summary><pre>{{e.result}}</pre></details></article>
 </template>
 <template v-if="tab===3">
 <h3>执行环境</h3><p>{{ws?env(ws.environment)+' · '+(ws.mode==='read'?'只读快照':'独立可写')+' · '+ws.base:'尚无独立工作区'}}</p>
 <div class="buttons"><button @click="show('preview')">核对分支和差异</button><button v-if="owner||upper" @click="show(ws?'recycle':'workspace')">{{ws?'回收工作区':'创建独立环境'}}</button></div>
 <h3>资源授权</h3><article v-for="g in related('grants')">#{{g.id}} · {{env(g.environment_id)}} · {{g.operation}} {{g.resource}} · {{g.valid?'有效':'已失效'}} · {{g.artifact?'仅成果 #'+g.artifact+' 一次':'可重复使用'}} · {{g.source_grant_id?'来源 #'+g.source_grant_id:'初授'}} · {{g.expires_at?dt(g.expires_at):'长期'}} <button v-if="g.valid&&(can('grant_resources')||g.source_grant_id)" @click="show('revoke',{grant:g.id})">撤回</button></article>
 <div class="buttons"><button v-if="owner" @click="show('request_grant')">申请权限</button><button v-if="can('grant_resources')||all('grants').some(g=>g.can_delegate&&g.valid&&issue(g.issue_id)?.owner_id===me)" @click="show('grant')">授予权限</button><button v-if="owner" @click="show('apply')">应用已采用版本</button><button v-if="owner" @click="show('manual')">记录人工操作</button></div>
 <p v-for="r in all('applications').filter(r=>r.executor_id===i.id)">应用 #{{r.id}} · 成果 #{{r.artifact_id}} · 授权 #{{r.grant_id}} · {{label(r.stage)}} {{r.detail}}</p>
 <h3>事件订阅</h3><article v-for="r in all('subscriptions').filter(r=>r.receiver_id===i.id)">#{{r.id}} · {{label(r.source_kind)}} {{r.source_id||r.external_ref}} · {{label(r.event_kind)}} · {{label(r.mode)}} · {{r.disabled_at?'已结束':r.once_only?'一次':'持续'}} <button v-if="owner" @click="show('unsubscribe',{subscription:r.id})">移除</button></article>
 <button v-if="owner" @click="show('subscribe')">添加订阅</button>
 <h3>接收记录</h3><article v-for="r in all('deliveries').filter(r=>r.receiver_id===i.id)">#{{r.event_id}} {{label(r.mode)}} · {{notice(r.event_id)?.reason}} · {{r.handled_at?'已处理':r.delivered_at?'已送达':'已保存'}} <button v-if="owner&&!r.handled_at" @click="show(r.delivered_at?'handle':'receive',{event:r.event_id})">{{r.delivered_at?'标为已处理':'确认送达'}}</button></article>
 </template>

</template></template></template>

</main>
<main v-else class="empty"><CheckCircle2/><h2>{{all('issues').length?'暂无待处理请求':'先创建一个目标'}}</h2><p>目标与根问题共用一个工作页，可以直接推进，也可以继续拆分。</p><button v-if="can('manage_goals')" class="primary" @click="show('goal')">新建目标</button><button v-else @click="go(1)">查看管理树</button></main>
</div>
<div v-else-if="page===4||page===2" class="graph-shell">
<RelationView :anchor="anchor" @source="showSource" :inert="page===2" @evidence="go(2,i.id,tab)" :key="pid" :state-data="s" :project="s.project.name" :model="model" :me="me" :id="i.id||0" :sample="rid" :net="tab===1" :can-create="can('manage_goals')"
  @navigate="graph" @open="goFromGraph" @action="show"/>
<div v-if="page===2" class="history-shade" @click.self="graph(i.id,tab===1)" @keydown.esc="graph(i.id,tab===1)">
<main class="wide evidence-search">
<div class="line"><h2>查找依据</h2><span class="spacer"/><button class="link" @click="graph(i.id,tab===1)">返回关系图 <X/></button></div>
<details class="glossary"><summary>第一次使用？看一个从目标到上线的例子</summary>
 <p>比如接入聊天工具，可以拆成确定范围、接收消息和实际验证。每一项都是一个子问题，需要别人先交付的内容就是依赖。</p>
 <p>负责人交接成果后，独立复验会在隔离环境再检查一次。通过只说明这些检查成功，真实送达还需要在目标环境验证。</p>
 <p>采用是选定方案，授权是允许写入，应用才会改动团队共用版本。只有完成部署并核实，才算上线。这里保留项目的结论、条件与依据。</p>
</details>
<input type="search" aria-label="搜索依据" v-model="search" placeholder="搜索问题、判断、条件或原始依据">
<component v-for="group in groups" :is="group.fold?'details':'div'" :key="String(group.fold)" class="readings">
<summary v-if="group.fold">其他记录（{{group.rows.length}}）</summary>
<section class="insight" v-for="{issue:q,current:n,text,hits,notes:history} in group.rows" :key="q.id">
 <em v-if="q.state==='terminated'">已终止</em>
 <em v-if="q.resolved_rev&&q.resolved_rev!==q.definition_rev">旧结论需复核</em>
 <p v-if="n"><b>{{n.kind==='artifact'?'已采用的内容':n.kind==='conclusion'?'解决判断':n.kind==='overview'&&q.state==='resolved'?'当前结论':'任务说明'}}</b>{{text}}</p>
 <small v-if="!q.parent_id&&q.criteria">要达到 · {{q.criteria}}</small>
 <button class="link hit" @click="go(1,q.id,1)">{{q.title}} <ArrowUpRight/></button>
 <details :key="search"><summary>{{search?'匹配 '+hits.length+' 条 · ':''}}历次判断、条件与原文</summary>
 <article v-for="item in history" :key="item.id">
 <b>{{item.kind==='overview'&&history.find(v=>v.kind==='overview')!==item?'此前判断':statusOf(s,item)}}</b> <em v-if="search&&hits.includes(item)">匹配</em>
 <small>{{item.note_key}} · {{dt(notice(item.event_id)?.created_at)}} · {{who(notice(item.event_id)?.actor_id)}}</small>
 <p>{{item.body}}</p><p v-if="item.context">适用条件　{{item.context}}</p><small>{{item.evidence_ref}}</small>
 <button class="link" v-if="snap(item.id)" @click="playback(item.id)">版本回放</button>
 </article>
 <button @click="feedbackOn(q.id)">发送反馈</button>
 </details>
</section></component><p v-if="!groups.length">暂无匹配记录</p>
</main>
</div></div>
<main v-else class="wide"><small class="build">CoSolve · {{s.version}}</small><h1>项目设置</h1>
<MessageChannels :key="pid+'-'+s.me" :project="pid" />
<h3>团队与智能助手</h3><p v-if="!all('members').some(m=>m.kind==='agent')">未配置 Agent，可先由人负责问题。</p>
<article class="line" v-for="m in all('members').filter(m=>m.enabled)"><b>{{m.name}}</b> <em>{{m.kind==='human'?'成员':m.is_default?'默认 Agent':'Agent'}}</em><small>{{parse(m.settings).description}} {{all('permissions').filter(r=>r.person_id===m.id).map(r=>label(r.action)).join('、')}}</small><span class="spacer"/>
<button v-if="m.kind==='agent'&&can('manage_agents')&&!m.is_default" @click="show('default',{person:m.id})">设为默认</button>
<button v-if="m.id!==s.project.creator_id&&can(m.kind==='human'?'manage_members':'manage_agents')" @click="show('disable',{person:m.id})">停用</button></article>
<div class="buttons"><button v-if="can('manage_members')" @click="show('member')">添加成员</button><button v-if="can('manage_agents')" @click="show('agent')">登记 Agent</button><button v-if="s.project.creator_id===me" @click="show('permission')">管理权限</button><button @click="show('preaccept')">接受偏好</button></div>
<h3>反馈与公共环境</h3><p>默认反馈期限 {{s.project.feedback_seconds}} 秒 · 项目 #{{pid}}</p><p v-for="e in all('environments')">#{{e.id}} {{e.location}}</p>
<div class="buttons" v-if="can('manage_settings')"><button v-for="k in ['settings','register','external']" @click="show(k)">{{label(k)}}</button></div>
</main>
</div>
<ResultReader v-if="resultNote&&!op&&!awaitingProject" :key="pid+'-'+resultNote.id" :note="resultNote" :state="s" @close="inspecting=0"/>
<ScopePreview v-if="op==='scopePreview'&&scopedNote" :state="s" :note="scopedNote" :executor="i" @close="op=''" @proceed="confirmScope"/>
<PlanDraft v-else-if="op==='plan'" :state="s" :issue="i" @close="op=''" @done="finishPlan"/>
<DevelopDialog v-else-if="op==='develop'" :state="s" :issue="i" :integration="snap(form.forNote)" @close="op=''" @done="followDevelopment"/>
<div v-else-if="op" class="overlay" @keydown.esc="op=''">
<dialog open aria-modal="true" :aria-label="label(op)"><form @submit.prevent="submit"><div class="line"><h2>{{label(op)}}</h2><span class="spacer"/><button type="button" class="icon" @click="op=''" aria-label="关闭"><X/></button></div>
 <div v-if="graphProgress||op==='depend'||op==='unlink'" class="link-preview">
   <div><small>依赖方 · #{{form.issue}}</small><b>{{issue(form.issue)?.title}}</b></div>
   <ArrowRight/>
   <div><small>成果提供方 {{form.provider?'· #'+form.provider:''}}</small><b>{{issue(form.provider)?.title||'请选择问题'}}</b></div>
 </div>
 <p v-else-if="form.issue">#{{form.issue}} · {{i.title}}</p>
 <p v-if="op==='goal'" class="scope-explain">写一句目标即可。未填解决标准时，默认先说明计划，再交付可查看的结果和验证说明。可按需补充限制。</p>
 <p v-if="op==='start'" class="scope-explain">将启动一次新的工作。说明可留空，已有交付请先点「查看结果」。</p><p v-if="info[op]&&!form.forNote" class="warn">{{info[op]}}</p>
 <p class="scope-explain" v-if="form.forNote&&['grant','request_grant','apply'].includes(op)">
  {{targetName(find(all('environments'),form.environment)!)}} · 成果 #{{form.forNote}} · {{op==='apply'?'此步将写入团队共用内容，不会自动上线。':'仅可写入一次，使用后自动收回。默认 30 分钟，不可下放。写入前还需单独确认。'}}
 </p>
 <p v-if="graphProgress" class="warn">
   {{op==='报告阻塞'?'此报告将替换依赖方此前的阻塞标记。':'确认后撤下阻塞标记，保留依赖。'}}
   本次进展将按项目期限重新计算下次反馈时间，并办结该问题当前的待反馈提醒。
 </p>
 <p v-if="op==='depend'" class="sub">{{candidates.length?'选择当前问题需要依赖的成果提供方。依赖不会改变双方的管理权限。':'没有其他可选问题。请先新建问题，或查看已建立的依赖。'}}</p>
 <input v-if="op==='depend'&&candidates.length>5" type="search" aria-label="筛选提供方" placeholder="按编号、标题或负责人筛选提供方" v-model.trim="providerSearch" @input="form.provider=undefined">
 <p v-if="op==='unlink'" class="warn">将解除对 #{{form.provider}} {{issue(form.provider)?.title}} 的依赖，并移除附属订阅。历史记录会保留。</p>
 <p v-if="op==='apply'&&form.artifact">{{issue(find(all('notes'),form.artifact)?.issue_id)?.title}} · {{snap(form.artifact)?.oid}}</p>
 <p v-if="req?.kind==='grant'&&form.request===req.id">{{env(req.environment_id)}} · {{req.operation}} · {{req.resource}}<br>{{req.reason}}<br>{{req.requested_until?'申请至 '+dt(req.requested_until):'未指定结束时间'}}</p>
 <template v-if="req?.kind==='adoption'&&form.request===req.id">
 <DecisionBrief :state="s" :note="artifact(req)" :key="artifact(req).id"/>
 <div class="also-confirm" v-if="op==='adopt'&&pairedGoal">
   <label><input type="checkbox" v-model="form.confirmGoal" :true-value="pairedGoal.id" :false-value="null"/>同时确认目标已达成</label>
   <p>{{i.criteria}}</p><small>不勾选可稍后单独评价。两项决定均不会授权或写入。</small>
 </div>
 <div v-if="op==='adopt'&&earlier.length" class="older-choices">
   <b>一起放弃旧版（可选）</b><small>未勾选的版本仍待处理。保留完整历史。</small>
   <label v-for="r in earlier" :key="r.id"><input type="checkbox" v-model="form.closeEarlier" :value="r.id"/>#{{artifact(r).id}}　{{opening(artifact(r).body)||'查看原文后决定'}}</label>
 </div>
 <p v-if="op==='adopt'&&adoptionWait" class="warn">{{adoptionWait}}</p>

 </template>
 <label v-for="k in keys" :key="k">{{k==='reason'&&(['adopt','apply','grant','approve_grant'].includes(op)||op==='request_grant'&&form.forNote)?'补充说明（可选）':graphProgress?(op==='报告阻塞'?'阻塞原因':'恢复进展'):op==='subscribe'&&k==='next'?'触发时间':op==='permission'&&k==='person'?'成员':op==='depend'&&k==='reason'?'依赖原因':fields[k]}}
 <select v-if="opts(k)" :disabled="!!form.forNote&&['environment','artifact','delegate'].includes(k)" v-model="form[k]" @change="change(k)"><option disabled :value="undefined">请选择</option><option v-for="v in opts(k)" :value="v[0]">{{v[1]}}</option></select>
 <textarea v-else-if="['reason','scope','criteria','body','context','description'].includes(k)" v-model="form[k]" :placeholder="op==='depend'?'例如，重试请求需要依靠计费去重，避免重复扣款。':placeholders[k]" rows="3"></textarea>
 <input v-else :readonly="!!form.forNote&&['resource','operation','expected'].includes(k)" :placeholder="placeholders[k]" :type="['next','until'].includes(k)?'datetime-local':['period','seconds'].includes(k)?'number':'text'" v-model="form[k]">
 </label>
 <pre v-if="hint">{{hint}}</pre><p class="error" v-if="err">{{err}}</p>
 <div class="buttons">
 <button class="primary" :disabled="busy||checking||blocked||(op==='adopt'&&!!adoptionWait)||(graphProgress&&!form.reason?.trim())||(op==='apply'&&!form.expected)||(op==='depend'&&(!form.provider||!form.reason?.trim()))">
 <span v-if="checking||busy" class="spin"/>{{checking?'正在核对分支…':busy?'正在处理…':op==='preview'?'读取差异':op==='adopt'&&form.confirmGoal?'确认采用并验收目标':'确认'+label(op).replace('确认','')}}
 </button>
 <button v-if="op==='apply'&&!checking&&!form.expected" type="button" @click="preview">重新核对</button>
 <button type="button" @click="op='';err=''">取消</button></div>
</form></dialog></div>
</template>
