<script setup lang="ts">
import {ref,computed,onMounted,nextTick,watch,defineAsyncComponent} from 'vue'
import ReviewPanel from "./ReviewPanel.vue"
import Replay from './Replay.vue'
import GoalRecap from "./GoalRecap.vue"
import DevelopDialog from './DevelopDialog.vue'
import Dependencies from './Dependencies.vue'
import {indexProject,matches as matchesIssue,pathTo,providerOptions,treeRows} from './relations'
import {Bot,GitCommitHorizontal,ArrowRight,ChevronDown,Target,Waypoints,PanelLeft,ClipboardCheck,Inbox,Network,Search,Settings2,Layers,ChevronRight,UserRound,Clock3,Plus,LogOut,CheckCircle2,ArrowUpRight,X,History,BookOpen,FolderGit2,Activity} from 'lucide-vue-next'
import {applicationStep,type Item,api,makeId,label,dt,parse,find,recent,permissions,forms,fields} from './model'
import './style.css'
const RelationView=defineAsyncComponent(()=>import('./RelationView.vue'))
const nav=['待我处理','目标与问题','认知检索','项目设置','关系图'],icons=[Inbox,Target,Search,Settings2,Waypoints]
const tabs=['当前进展','认知与证据','活动记录','环境与订阅'],tabIcons=[Activity,BookOpen,History,FolderGit2]
const page=ref(0),tab=ref(0),sel=ref(0),rid=ref(0),pid=ref(0),term=ref(''),search=ref(''),busy=ref(false),loading=ref(true)
const s=ref<Item>({}),auth=ref({user:'',password:''}),err=ref(''),msg=ref(''),op=ref(''),form=ref<Item>({}),hint=ref(''),version=ref('')
const all=(k:string):Item[]=>s.value[k]||[]
const awaitingProject=computed(()=>!!pid.value&&s.value.project?.id!==pid.value)
const projectFailure=ref('')
const who=(id:number)=>find(all('members'),id)?.name||'待分配'
const issue=(id:number)=>find(all('issues'),id)
const me=computed(()=>s.value.me)
const can=(key:string)=>me.value===s.value.project?.creator_id||all('permissions').some(r=>r.person_id===me.value&&r.action===key)
const open=(r:Item)=>['open','processing'].includes(r.stage)
// Surface overdue invitations and escalations before routine requests of equal urgency.
const urgency=(r:Item)=>r.stage==='processing'?2:r.kind==='escalation'?1:0
const pending=computed(()=>recent(all('requests').filter(r=>r.recipient_id===me.value&&open(r)))
 .sort((a,b)=>urgency(b)-urgency(a)))
const req=computed(()=>page.value===0?(rid.value?find(pending.value,rid.value):pending.value[0]):undefined)
const expired=computed(()=>page.value===0&&!!rid.value&&!req.value)
const previous=computed(()=>all('requests').find(r=>r.id===rid.value&&r.recipient_id===me.value))
const requestLabel=(r:Item)=>r.kind==='adoption'?'成果 #'+parse(r.details).artifact+' · 成果取舍':label(r.kind)
watch(()=>req.value?.id,id=>{
 if(form.value.request&&form.value.request!==id)op.value=''
})
const mine=computed(()=>all('issues').filter(i=>i.owner_id===me.value))
const current=computed(()=>issue(req.value?.issue_id||sel.value)||(page.value===0?mine.value[0]:all('issues')[0]))
const i=computed<Item>(()=>current.value||{})
const owner=computed(()=>i.value.owner_id===me.value&&['active','resolved'].includes(i.value.state))
const canDevelop=computed(()=>owner.value&&all('members').some(m=>m.kind==='agent'&&m.enabled)&&all('environments').some(e=>!e.retired_at))
async function followDevelopment(id:number,run:number){
 op.value=''
 const project=form.value.project
 if(pid.value!==project)return
 try{if(!await refresh())return;goFromGraph(id,run?2:0);if(run)msg.value='子问题 #'+id+' · 已登记运行 #'+run}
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
const model=computed(()=>indexProject(s.value))
const selectedNode=computed(()=>model.value.byId.get(i.value.id))
const providerSearch=ref('')
const candidates=computed(()=>selectedNode.value?providerOptions(model.value,selectedNode.value):[])
const folded=ref(new Set<number>())
const tree=computed(()=>treeRows(model.value,folded.value,term.value).rows)
// 即使切回同一项目，也忽略上一次访问时发出的刷新。
let projectEpoch=0
watch(pid,()=>{
 projectEpoch++
 projectFailure.value=err.value=msg.value=''
 folded.value.clear();term.value=''
},{flush:'sync'})
watch(()=>i.value.id,id=>{
 for(const n of pathTo(model.value,id).slice(0,-1))folded.value.delete(n.id)
})
function graph(id:number,net=false,sample=0){go(4,id,net?1:0,sample)}
function goFromGraph(id:number,t=0){term.value='';go(1,id,t)}
const matches=computed(()=>recent(all('notes')).filter(n=>([n.body,n.evidence_ref,n.context,n.note_key,issue(n.issue_id)?.title].join(' ')).toLowerCase().includes(search.value.toLowerCase())))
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
 expanded.value=false;moreOpen.value=false
 location.hash=[pid.value,p,id,t,r].join('/')
}
const expanded=ref(false),moreOpen=ref(false)
const checking=ref(false),applying=ref(false),elapsed=ref(0)
const pendingWrite=computed(()=>all('applications').some(a=>a.stage==='pending'))

const blocked=computed(()=>applying.value||pendingWrite.value)
let previewId=0
let timer:number
watch(msg,v=>{clearTimeout(timer);if(v)timer=window.setTimeout(()=>msg.value='',4200)})
const children=computed(()=>all('issues').filter(r=>r.parent_id===i.value.id))
const feedback=computed(()=>related('events').filter(e=>['report_progress','send_feedback'].includes(e.kind)).slice(0,4))
const requests=computed(()=>recent(all('requests')).filter(r=>r.issue_id===i.value.id||r.to_issue_id===i.value.id))
const review=computed(()=>req.value&&artifact(req.value))
const reviewSnapshot=computed(()=>review.value&&snap(review.value.id))
const agent=computed(()=>find(all('members'),i.value.owner_id)?.kind==='agent')
const primary=computed(()=>{
 const order=agent.value?['stop',...(!ws.value&&all('environments').length&&!run.value?['workspace']:[]),'start','send_feedback']:['confirm_resolution','resume','report_progress','assign','send_feedback']
 return order.find(k=>k==='workspace'&&upper.value||actions.value.includes(k))!
})
const shortcuts=computed(()=>[primary.value,...(owner.value?['child']:[])])
const extra=computed(()=>actions.value.filter(k=>!shortcuts.value.includes(k)))
const selectedCode=ref(0),justApplied=ref(0)
watch([pid,()=>i.value.id,()=>req.value?.id,rid,page],()=>{
 justApplied.value=0
 selectedCode.value=page.value===1?rid.value:0
},{immediate:true})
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
const outstanding=computed(()=>results.value.filter(n=>latest.value.get(n.id)?.stage!=='applied'))
const chosen=computed(()=>find(results.value,selectedCode.value)||outstanding.value[0]||results.value[0])
const receipt=computed(()=>latest.value.get(chosen.value?.id))
const writingChosen=computed(()=>applying.value&&form.value.project===pid.value&&form.value.artifact===chosen.value?.id)
const step=computed(()=>writingChosen.value?'正在写入，请等待回执':
 applicationStep(s.value,i.value,find(all('environments'),snap(chosen.value.id).environment)!,receipt.value))
const showContinuation=computed(()=>chosen.value&&(outstanding.value.length>0||justApplied.value===chosen.value.id))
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
 if(!executor||!env||a?.stage==='applied')return []
 const writing=applying.value&&form.value.project===pid.value&&form.value.artifact===id
 const step=writing?'正在写入，请等待回执':(a?.stage==='failed'?'写入失败 · ':'')+applicationStep(s.value,executor,env,a)
 return [{id,executor,mine:executor.owner_id===me.value,step,check:a?.stage==='unknown'||a?.stage==='failed'}]
}).sort((a,b)=>Number(b.mine)-Number(a.mine)||Number(b.check)-Number(a.check)))
const pulse=computed(()=>{
 const ordered=recent(all('issues'))
 const live=new Set(all('runs').filter(r=>!r.ended_at).map(r=>r.issue_id))
 const completed=recent(all('events')).filter(e=>e.kind==='resolve').map(e=>issue(e.issue_id))
   .filter((i,k,list)=>i?.state==='resolved'&&list.indexOf(i)===k)
 return [
  {name:'运行中',icon:Activity,items:ordered.filter(i=>live.has(i.id))},
  {name:'推进中 · 未运行',icon:Clock3,items:ordered.filter(i=>i.state==='active'&&!live.has(i.id))},
  {name:'已解决',icon:CheckCircle2,items:completed}
 ]
})
const impact:Record<string,string>={
 invite:'接受后由你负责推进这个问题。',adoption:'取舍只记录选择，写入还需单独授权和应用。',grant:'授予后可在指定范围内执行操作。',reminder:'报告后更新反馈期限，问题仍需单独解决。',evaluation:'评价将记录对根问题的判断。',escalation:'你的判断会作为上层意见留档。'
}
const reviewSection=ref<HTMLElement>()
function viewResult(){
 reviewSection.value?.scrollIntoView({block:'start'})
}
function applyStep(n:Item){
 const environment=snap(n.id).environment
 const resource=find(all('environments'),environment)?.branch
 const grants=related('grants').filter(g=>g.valid&&g.operation==='apply'&&g.environment_id===environment&&g.resource===resource)
 if(grants.length)show('apply',{environment,artifact:n.id,grant:grants.length===1?grants[0].id:undefined})
 else show(can('grant_resources')?'grant':'request_grant',{environment})
}
function route(){
 expanded.value=moreOpen.value=false
 window.scrollTo(0,0)
 document.querySelector('main')?.scrollTo(0,0)
 const [project,p,id,t,r]=location.hash.slice(1).split('/').map(Number)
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
onMounted(async()=>{
 version.value=(await (await fetch('/health')).json()).version
 try{if(await refresh())route()}catch{}finally{loading.value=false}
 setInterval(()=>{if(s.value.user&&!op.value&&!busy.value)refreshInBackground()},6000)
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
 const base=admin.includes(k)?{}:i.value
 form.value={action:k,project:pid.value,issue:base.id||0,version:base.version||0,command:makeId(),...more}
 const f=form.value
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
 form.value.expected=result.head
 }catch(e:any){if(id===previewId&&op.value)err.value=e.message}
 finally{if(id===previewId)checking.value=false}
}
const keys=computed(()=> (forms[op.value]||'reason').split(' ').filter(k=>{
 const f=form.value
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
 case 'environment':return all('environments').map(r=>[r.id,r.location])
 case 'artifact':return all('notes').filter(r=>adopted.value.includes(r.id)&&snap(r.id)?.environment===form.value.environment).map(r=>[r.id,'#'+r.id+' '+r.note_key+' v'+r.rev+' · '+r.evidence_ref])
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
   if(result.stage==='applied')msg.value='成果 #'+f.artifact+' 已应用到公共分支'
   else err.value=result.detail||'请核对应用记录'
 }catch(e:any){
   err.value=e instanceof TypeError||e instanceof SyntaxError?'连接中断，写入结果待核对。请先查看应用记录，勿重复提交。':e.message
 }finally{
   clearInterval(timer)
   applying.value=false
   try{await refresh()}catch{err.value='无法刷新应用记录，请重新连接后核对，勿重复提交。'}
 }
}
async function submit(){
 if(busy.value||blocked.value||checking.value)return
 busy.value=true;err.value=''
 try{
 if(op.value==='preview'){await preview();return}
 const f={...form.value}
 if(op.value==='apply'){await submitApply(f);return}
 for(const k of ['next','until'])if(f[k])f[k]=Math.floor(Date.parse(f[k])/1000)
 for(const k of ['seconds','period'])if(f[k])f[k]=Number(f[k])
 const result=await api('do',f)
 if(op.value==='project')pid.value=result.project
 msg.value=result.detail||label(op.value)+' · 已记录'
 if(result.stage&&result.stage!=='applied'){err.value=msg.value;msg.value=''}
 op.value='';if(!await refresh())return
 const decision=f.action==='adopt'?find(all('requests'),f.request):undefined
 if(decision&&snap(artifact(decision)?.id))go(1,decision.to_issue_id||decision.issue_id,0,artifact(decision).id)
 else if(result.issue&&page.value===4)graph(result.issue)
 else if(result.issue)go(1,result.issue)
 if(f.action==='project')go(1)
 }catch(e:any){err.value=e.message;await refreshInBackground()}finally{busy.value=false}
}
const answer:Record<string,string[]>={invite:['accept','reject'],adoption:['adopt','decline_result'],grant:['approve_grant','decline_grant'],reminder:['report_progress'],evaluation:['evaluate'],escalation:['evaluate']}
const placeholders:Record<string,string>={title:'例如，修复回放中的重复计费',criteria:'怎样判断已解决？写下可验证的结果',scope:'限定可修改的文件、资源或处理范围',reason:'简要说明判断依据或操作原因',context:'在哪些条件下可以复用这个结论？',description:'说明擅长的任务和使用限制'}
const info:Record<string,string>={child:'选择 Codex 等智能助手后，可进入子问题准备独立环境并启动。',workspace:'修改代码请选择独立可写。这里的修改不会自动进入公共分支。',grant:'授权给当前问题。请核对目标、操作和分支，授权后还需单独应用。',adopt:'仅记录所选版本，不改变状态或公共分支。',approve_grant:'仅授予本次范围内的权限，写入仍须单独操作。',apply:'请核对已采用版本、所选授权和公共分支。确认后将实际执行快进写入。',terminate:'终止后停止订阅和催问，历史记录保留。',recycle:'请先核对差异。回收会移除工作区中尚未保存的内容。',report_progress:'报告进展会重新计算反馈期限。解决问题需要单独操作。',assign:'邀请人后需待本人接受。分配 Agent 后另行启动。',preaccept:'为本项目预先接受发给自己的负责邀请。'}
</script>
<template>
<div v-if="loading" class="empty">正在连接项目…</div>
<div v-else-if="!s.user" class="login"><form @submit.prevent="login" class="sheet">
 <div class="line logo"><span class="mark"><Layers/></span>CoSolve</div>
 <h1>登录协作空间</h1><p class="sub">和团队、Codex 一起推进项目。</p>
 <label>本机账号<input autocomplete="username" v-model="auth.user" required></label>
 <label>密码<input type="password" autocomplete="current-password" v-model="auth.password" required></label>
 <p class="error" v-if="err">{{err}}</p><button class="primary" :disabled="busy">登录</button><small>CoSolve · {{version}}</small>
</form><div class="art" aria-hidden="true"><div class="orbit"><div><Layers/></div><span><Bot/></span><span><UserRound/></span><span><CheckCircle2/></span></div><h2>从目标到成果</h2><p>拆分问题　 /　 委派任务　 /　 审阅成果</p></div></div>
<div v-else class="shell" @keydown.esc="moreOpen=expanded=false">
<header><div class="line top"><div class="line logo"><span class="mark"><Layers/></span><b class="brand">CoSolve</b></div>
 <select aria-label="当前项目" v-if="s.project||awaitingProject" :value="pid" @change="location.hash=($event.target as HTMLSelectElement).value+'/0/0/0/0'"><option v-if="awaitingProject&&!find(all('projects'),pid)" :value="pid" disabled>项目 #{{pid}}</option><option v-for="p in s.projects" :value="p.id">{{p.name}}</option></select>
 <button class="icon" @click="show('project')" title="新建项目"><Plus/></button>
  <nav v-if="s.project&&!awaitingProject"><button v-for="p in [0,1,4,2,3]" :class="{selected:p===page}" @click="go(p,p===4?i.id:p===1?sel:0)"><component :is="icons[p]"/>{{nav[p]}}<em v-if="p===0&&pending.length">{{pending.length}}</em></button></nav>
<div class="spacer"/><span class="avatar">{{s.user.slice(0,1).toUpperCase()}}</span><b>{{s.user}}</b><button class="icon" title="退出" @click="logout"><LogOut/></button></div>
</header>
<div v-if="blocked" class="writing" role="status">
 <span class="spin"/>正在应用成果到公共分支<span v-if="applying"> · 已等待 {{elapsed}} 秒</span>
 <small>可继续浏览，完成后会自动更新。请勿重复提交。</small>
</div>
<div class="toast" role="status" v-if="!op&&(err||msg)" :class="{error:err}" @click="err=msg=''">{{err||msg}} <X/></div>
<section v-if="awaitingProject" class="empty project-transition">
 <template v-if="projectFailure"><Layers/><h2>暂时无法打开项目 #{{pid}}</h2><p>{{projectFailure}}</p>
 <button class="primary" @click="firstProject">查看可访问的项目</button></template>
 <span v-else role="status">正在打开项目…</span>
</section>
<section v-else-if="!s.project" class="empty"><Layers/><h2>创建第一个项目</h2><p>在项目中邀请成员、设定目标和共享证据。</p><button class="primary" @click="show('project')">新建项目</button></section>
<div v-else-if="page<2" class="layout">
<button class="toggle" @click="expanded=!expanded"><PanelLeft/>{{page?'切换目标与问题':'待办与我的问题'}}<span class="spacer"/><ChevronDown/></button>
<aside :class="{expanded}">

<template v-if="page===0">
 <h4>待我决定 <small>{{pending.length}} 项</small></h4>
 <p v-if="!pending.length" class="sub">目前没有待处理的请求</p>
 <button v-for="r in pending" class="row" :class="{chosen:r.id===req?.id}" @click="go(0,r.issue_id,0,r.id)">
 <div class="line"><em :class="r.kind">{{requestLabel(r)}}</em><small>{{dt(r.created_at).split(' ')[1]}}</small></div>
 <b>{{issue(r.issue_id)?.title}}</b><small>{{who(r.actor_id)}} · #{{r.issue_id}}</small></button>
 <h4>我负责的 <small>{{mine.length}} 项</small></h4><button v-for="r in mine" class="row" @click="go(1,r.id)"><div class="line"><Target/>{{r.title}}</div><small>#{{r.id}} · {{label(r.state)}}</small></button>
 <details><summary>已处理</summary><button v-for="r in recent(all('requests')).filter(q=>q.recipient_id===me&&!open(q))" class="row" @click="snap(artifact(r)?.id)?playback(artifact(r).id):go(1,r.issue_id,2)">{{requestLabel(r)}} · {{label(r.decision)}}<small>{{r.outcome}}</small></button></details>
</template>
<template v-else>
 <h4>目标与问题<button v-if="can('manage_goals')" class="link" @click="show('goal')"><Plus/>新建目标</button></h4>
 <div class="map-launch"><button @click="graph(i.id)"><Network/>管理树</button><button @click="graph(i.id,true)"><Waypoints/>依赖网</button></div>
 <input v-model.trim="term" placeholder="按标题、编号或负责人筛选">
 <div v-for="r in tree" :key="r.id" class="outline-node" :class="{chosen:i.id===r.id,branch:r.depth}" :style="{marginLeft:Math.min(6,r.depth)*16+'px','--branch':r.color}">
   <button v-if="r.children.length&&!term" class="icon outline-fold" :aria-expanded="!folded.has(r.id)" :title="(folded.has(r.id)?'展开':'折叠')+' #'+r.id" @click="folded.has(r.id)?folded.delete(r.id):folded.add(r.id)"><ChevronRight v-if="folded.has(r.id)"/><ChevronDown v-else/></button>
   <span v-else class="outline-fold"><Target v-if="!r.parent"/><i v-else/></span>
   <button class="outline-title" @click="go(1,r.id)"><b>{{r.title}}</b><small>#{{r.id}} · <Bot v-if="r.agent"/>{{r.name}} · {{label(r.state)}}</small></button>
 </div>
</template>
<p class="sub" v-if="page&&term&&!tree.length">没有找到匹配的问题</p>
</aside>
<main v-if="current||(!page&&all('issues').length)">
 <nav class="modes" aria-label="工作视图">
   <button :class="{selected:page===1&&tab!==4}" @click="go(1,tab===4?replay?.issue_id:i.id)"><Network/>任务地图</button>
   <button :class="{selected:!page}" @click="go(0)"><ClipboardCheck/>只看决定</button>
   <button :class="{selected:tab===4}" @click="tab!==4&&playback(reviewSnapshot?.artifact||chosen?.id||0)"><History/>版本回放</button>
 </nav>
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
  <div class="heading"><strong>{{pending.length?'待你决定 · '+pending.length+' 项':follow.some(f=>f.mine||f.check)?'有采用后续需跟进':'暂无待你处理的事项'}}</strong>
   <select v-if="pending.length>1||expired&&pending.length" aria-label="切换待办" :value="req?.id||0" @change="go(0,0,0,Number(($event.target as HTMLSelectElement).value))">
    <option v-if="expired" disabled value="0">选择其他待办</option>
    <option v-for="r in pending" :key="r.id" :value="r.id">{{requestLabel(r)}} · #{{r.issue_id}} {{issue(r.issue_id)?.title}}</option>
   </select>
  </div>
  <div class="expired" v-if="expired">
   <b>请求 #{{rid}} · {{previous&&!open(previous)?label(previous.stage):'已失效或不可办理'}} · 只读</b>
   <template v-if="previous">
    <p>{{requestLabel(previous)}} · {{previous.outcome||label(previous.stage)}}</p>
    <button v-if="snap(artifact(previous)?.id)" @click="playback(artifact(previous).id)">查看成果历史</button>
    <button v-if="previous.decision==='adopt'&&snap(artifact(previous)?.id)" @click="go(1,previous.to_issue_id||previous.issue_id,0,artifact(previous).id)">查看采用后续</button>
    <button v-else @click="go(1,previous.issue_id,2)">查看问题记录</button>
   </template>
   <button @click="go(0)">前往待办</button>
  </div>
  <template v-if="follow.length">
   <button class="next-write" @click="go(1,follow[0].executor.id,0,follow[0].id)">采用后续 {{follow.length}} · 成果 #{{follow[0].id}} · {{follow[0].step}} ↗</button>
   <details v-if="follow.length>1"><summary>其他后续 · {{follow.length-1}}</summary>
    <button class="next-write" v-for="f in follow.slice(1)" @click="go(1,f.executor.id,0,f.id)">成果 #{{f.id}} · {{f.executor.title}} · {{f.step}} ↗</button>
   </details>
  </template>
  <template v-if="!req&&!expired">
   <p v-if="!follow.length">可以离开，普通反馈保留在任务地图中。</p>
   <div class="pulse">
    <div class="balance"><span v-for="group in pulse" :style="{flex:group.items.length}"/></div>
    <template v-for="group in pulse">
     <button v-if="group.items.length" @click="go(1,group.items[0]!.id)">
      <component :is="group.icon"/><b>{{group.name}} · {{group.items.length}}</b>
      <span>{{group.items[0]!.title}}</span><ChevronRight/>
     </button>
    </template>
   </div>
   <h3>项目目标</h3>
   <button v-for="id in model.roots" class="list" @click="go(1,id)"><Target/>{{issue(id)?.title}}<span class="spacer"/>{{label(issue(id)?.state)}}<ChevronRight/></button>
  </template>
 </section>
 <template v-if="page||req">
 <div v-if="!req" class="line crumb"><button class="link" @click="go(1,i.parent_id||i.id)">{{i.parent_id?issue(i.parent_id)?.title:'项目目标'}} <ArrowUpRight/></button><ChevronRight/> #{{i.id}}<em :class="i.state">{{label(i.state)}}</em></div>
 <div class="heading"><h1>{{i.title}}</h1>
 <div v-if="!req" class="buttons actions">
 <button v-for="k in shortcuts" :class="{primary:k===primary}" @click="show(k)"><Plus v-if="k==='child'"/>{{k==='start'?'启动 '+who(i.owner_id):label(k)}}</button>
 <button v-if="canDevelop" @click="show('develop')"><Bot/>委派开发</button>
 <button v-if="extra.length" @click="moreOpen=!moreOpen" :aria-expanded="moreOpen">更多<ChevronDown/></button>
 <div v-if="moreOpen" class="dismiss" @click="moreOpen=false"></div><div v-if="moreOpen" class="menu"><button v-for="k in extra" :class="{danger:k==='terminate'}" @click="show(k)">{{label(k)}}</button></div>
 </div></div>
 <div v-if="!req" class="meta"><span><Bot v-if="agent"/><UserRound v-else/>{{who(i.owner_id)}}{{i.owner_id===me?'（我）':''}}</span><span v-if="run"><Activity/>{{run.phase==='exited'?'运行结束':label(run.phase)}}</span><span v-if="i.next_feedback_at&&i.state==='active'"><Clock3/>下次反馈 {{dt(i.next_feedback_at)}}</span>
 </div>
 <p class="warn" v-if="i.resolved_rev&&i.resolved_rev!==i.definition_rev">按第 {{i.resolved_rev}} 版已解决 · 第 {{i.definition_rev}} 版待复核</p>
 <section class="continuation" v-if="!req&&tab===0&&chosen&&showContinuation" aria-label="采用后续">
 <div class="heading"><b>已采用 · 后续 {{outstanding.length}} 项</b>
 <button class="link" @click="viewResult">核对成果 #{{chosen.id}} ↗</button></div>
 <select v-if="results.length>1" aria-label="切换已采用成果" :value="chosen.id" @change="selectedCode=Number(($event.target as HTMLSelectElement).value)">
 <option v-for="n in results" :key="n.id" :value="n.id">{{latest.get(n.id)?.stage==='applied'?'历史':'跟进'}} · #{{n.id}} · 问题 #{{n.issue_id}} · {{n.note_key}} v{{n.rev}}</option></select>
 <small>问题 #{{chosen.issue_id}} · {{env(snap(chosen.id).environment)}} · {{chosen.note_key}} v{{chosen.rev}} · {{chosen.evidence_ref.slice(0,12)}}</small>
 <div class="heading">
 <strong role="status">{{receipt?.stage==='failed'?'写入失败 · ':receipt?.stage==='applied'?'已应用 · ':''}}{{step}}</strong>
 <button v-if="owner&&(!receipt||receipt.stage==='failed')" class="primary" @click="applyStep(chosen)">核对授权与应用 <ArrowRight/></button>
 </div>
 <button class="link" v-if="receipt?.stage==='applied'&&outstanding.length" @click="selectedCode=outstanding[0].id">继续核对成果 #{{outstanding[0].id}} →</button>
 <small v-if="receipt?.stage==='failed'">{{receipt.detail}}</small>
 </section>
 <GoalRecap v-if="page===1&&tab===0&&selectedNode" :key="[s.project.id,me,i.id].join('.')" :state="s" :model="model" :root="selectedNode.root" :focus="i.id" :follow="follow" @go="go"/>
 <section ref="reviewSection" v-if="!req&&tab===0&&chosen" :class="receipt?['receipt',receipt.stage]:'decision'">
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
 <div class="decision" :class="{audit:reviewSnapshot}" v-if="req">
 <div class="line"><span class="tile"><ClipboardCheck/></span><div><h3>{{req.kind==='adoption'?'成果 #'+review?.id+' · 审核成果':label(req.kind)}} · {{req.actor_id?who(req.actor_id):'系统提醒'}}</h3><small>{{dt(req.created_at)}} 提交</small></div><span class="spacer"/><em>等待你决定</em></div>
 <small>{{impact[req.kind]}}</small>
 <button class="link" @click="go(1,i.id)">进入问题 ↗</button>
 <small v-if="!req.actor_id"> · 负责人 {{who(i.owner_id)}}</small>
 <button class="link" @click="go(1,i.id,1)">查看问题证据 ↗</button>
 <button v-if="reviewSnapshot" class="link" @click="playback(review.id)">回放成果 #{{review.id}} ↗</button>
 <p v-if="!reviewSnapshot">{{req.reason||'请核对该问题的要求和负责人安排。'}}</p>
 <p v-if="req.kind==='grant'">{{env(req.environment_id)}} · {{req.operation}} · {{req.resource}} · {{req.requested_until?dt(req.requested_until):'未指定期限'}}</p>
 <p v-if="req.stage==='processing'">邀请已逾期，请及时处理。</p>
 <template v-if="review">
 <p class="brief">{{review.body}}</p>
 </template>
 <div class="buttons"><button v-for="(k,index) in answer[req.kind]" :class="{primary:!index}" @click="show(k,{request:req.id})">{{label(k)}}</button><small v-if="review&&snap(review.id)">采用只记录选择，公共分支保持不变。</small></div>
 <template v-if="review&&reviewSnapshot">
 <ReviewPanel :key="review.id" :snapshot="reviewSnapshot" :state="s" :request="req" @refresh="refreshInBackground"/>
 <details class="submission"><summary>提交说明</summary><p>{{review.body}}</p><p>{{req.reason}}</p><p>{{review.context}}</p></details>
 </template>
 <article v-else-if="review"><b>{{review.note_key}} · v{{review.rev}}</b><p>{{review.body}}</p><p v-if="review.context">{{review.context}}</p>
 <small><GitCommitHorizontal/> {{review.evidence_ref}}</small></article>
</div>
 <template v-else-if="tab!==0">
 <button class="list" v-for="r in requests.filter(q=>open(q)&&q.recipient_id===me)" @click="go(0,r.issue_id,0,r.id)"><ClipboardCheck/>待我处理 · {{requestLabel(r)}}<ChevronRight/></button>
 </template>
 <p class="warn" v-if="!req&&agent&&!run&&upper">{{ws?'已准备工作区，可以启动':'如需修改代码，先创建独立可写环境，再启动'}} {{who(i.owner_id)}}。<button v-if="!ws" class="link" @click="go(1,i.id,3)">查看环境</button></p>
 <p v-if="invitation&&req?.id!==invitation.id" class="warn">已邀请 {{who(invitation.to_person_id)}} · 待本人接受</p>
 <nav class="tabs"><button v-for="(n,k) in tabs" :class="{selected:k===tab}" @click="go(page,i.id,k,req?.id)"><component :is="tabIcons[k]"/>{{n}}</button></nav>
 <template v-if="tab===0">
 <details :key="i.id"><summary>解决标准 <small>v{{i.definition_rev}}</small></summary><p>{{i.criteria}}</p><p v-if="i.scope"><b>范围与约束　</b>{{i.scope}}</p>
 <details v-if="i.definition_rev>1"><summary>定义历史 · {{i.definition_rev}} 版</summary><p v-for="v in recent(all('revisions').filter(r=>r.issue_id===i.id))">v{{v.rev}} · {{v.title}} · {{v.criteria}} · {{v.scope}}<br>{{v.reason}} · {{who(v.author_id)}}</p></details>
 </details>
 <details v-if="feedback.length"><summary>最近反馈 · {{feedback.length}}</summary>
 <article v-for="e in feedback"><b>{{who(e.actor_id)}} · {{label(e.kind)}}</b><p>{{e.reason}}</p><small>{{dt(e.created_at)}}</small></article>
 </details>
 <details v-if="children.length"><summary>子问题 · {{children.length}}</summary><button class="list" v-for="r in children" @click="go(1,r.id)">#{{r.id}}　<b>{{r.title}}</b><span class="spacer"/>{{who(r.owner_id)}} <em :class="r.state">{{label(r.state)}}</em><ChevronRight/></button>
 </details>
 <div class="line dep-heading"><h3>问题依赖</h3><div class="spacer"/><button class="link" @click="graph(i.id,true)"><Waypoints/>依赖网</button>
 <button v-if="owner" @click="show('depend')"><Plus/>建立依赖</button></div>
 <Dependencies v-if="selectedNode" :model="model" :node="selectedNode" :editable="owner" @select="goFromGraph" @unlink="show('unlink',{provider:$event})"/>
 <details v-if="requests.length"><summary>相关请求 · {{requests.length}}</summary><p v-for="r in requests">#{{r.id}} · {{label(r.kind)}} · {{who(r.recipient_id)}} · {{label(r.stage)}} {{r.outcome}}</p></details>
 </template>
 <template v-if="tab===1">
 <div class="buttons" v-if="owner"><button class="primary" @click="show('save_note')">保存认知</button><button @click="show('artifact')">提交成果</button></div>
 <p v-if="!notes.length">还没有认知或证据。</p>
 <article v-for="n in notes" :key="n.id"><h3>{{n.note_key}} · v{{n.rev}} <em v-if="adopted.includes(n.id)">已采用</em></h3><p>{{n.body}}</p><p>{{n.context}}</p><small>#{{n.id}} · {{n.evidence_ref}} · 事件 #{{n.event_id}}</small>
 <button class="link" v-if="snap(n.id)" @click="playback(n.id)">回放成果 #{{n.id}} ↗</button>
 <ReviewPanel compact v-if="snap(n.id)" :snapshot="snap(n.id)" :state="s" @refresh="refreshInBackground"/>
 </article>
 </template>
 <template v-if="tab===2">
 <article v-for="r in related('runs')">运行 #{{r.id}} · {{label(r.phase)}} · {{r.exit_reason}} · 交接序号 {{r.owner_epoch}}</article>
 <article v-for="e in recent(all('events')).filter(e=>[e.origin_issue_id,e.issue_id].includes(i.id))"><small>#{{e.id}} · {{dt(e.created_at)}} {{e.run_id?' · 运行 #'+e.run_id:''}}</small><h3>{{e.actor_id?who(e.actor_id):'系统'}} · {{label(e.kind)}}</h3><p>{{e.reason}}</p><details v-if="e.result"><summary>技术详情</summary><pre>{{e.result}}</pre></details></article>
 </template>
 <template v-if="tab===3">
 <h3>执行环境</h3><p>{{ws?env(ws.environment)+' · '+(ws.mode==='read'?'只读快照':'独立可写')+' · '+ws.base:'尚无独立工作区'}}</p>
 <div class="buttons"><button @click="show('preview')">核对分支和差异</button><button v-if="owner||upper" @click="show(ws?'recycle':'workspace')">{{ws?'回收工作区':'创建独立环境'}}</button></div>
 <h3>资源授权</h3><article v-for="g in related('grants')">#{{g.id}} · {{env(g.environment_id)}} · {{g.operation}} {{g.resource}} · {{g.valid?'有效':'已失效'}} · {{g.source_grant_id?'来源 #'+g.source_grant_id:'初授'}} · {{g.expires_at?dt(g.expires_at):'长期'}} <button v-if="g.valid&&(can('grant_resources')||g.source_grant_id)" @click="show('revoke',{grant:g.id})">撤回</button></article>
 <div class="buttons"><button v-if="owner" @click="show('request_grant')">申请权限</button><button v-if="can('grant_resources')||all('grants').some(g=>g.can_delegate&&g.valid&&issue(g.issue_id)?.owner_id===me)" @click="show('grant')">授予权限</button><button v-if="owner" @click="show('apply')">应用已采用版本</button><button v-if="owner" @click="show('manual')">记录人工操作</button></div>
 <p v-for="r in all('applications').filter(r=>r.executor_id===i.id)">应用 #{{r.id}} · 成果 #{{r.artifact_id}} · 授权 #{{r.grant_id}} · {{label(r.stage)}} {{r.detail}}</p>
 <h3>事件订阅</h3><article v-for="r in all('subscriptions').filter(r=>r.receiver_id===i.id)">#{{r.id}} · {{label(r.source_kind)}} {{r.source_id||r.external_ref}} · {{label(r.event_kind)}} · {{label(r.mode)}} · {{r.disabled_at?'已结束':r.once_only?'一次':'持续'}} <button v-if="owner" @click="show('unsubscribe',{subscription:r.id})">移除</button></article>
 <button v-if="owner" @click="show('subscribe')">添加订阅</button>
 <h3>接收记录</h3><article v-for="r in all('deliveries').filter(r=>r.receiver_id===i.id)">#{{r.event_id}} {{label(r.mode)}} · {{notice(r.event_id)?.reason}} · {{r.handled_at?'已处理':r.delivered_at?'已送达':'已保存'}} <button v-if="owner&&!r.handled_at" @click="show(r.delivered_at?'handle':'receive',{event:r.event_id})">{{r.delivered_at?'标为已处理':'确认送达'}}</button></article>
 </template>

</template></template>
</main>
<main v-else class="empty"><CheckCircle2/><h2>{{all('issues').length?'暂无待处理请求':'先创建一个目标'}}</h2><p>目标与根问题共用一个工作页，可以直接推进，也可以继续拆分。</p><button v-if="can('manage_goals')" class="primary" @click="show('goal')">新建目标</button><button v-else @click="go(1)">查看管理树</button></main>
</div>
<RelationView v-else-if="page===4" :key="pid" :project="s.project.name" :model="model" :me="me" :id="i.id||0" :sample="rid" :net="tab===1" :can-create="can('manage_goals')"
  @navigate="graph" @open="goFromGraph" @action="show"/>
<main v-else-if="page===2" class="wide">
<h1>认知检索</h1><p>跨目标检索结论、失败经验与原始证据。历史版本和已终止问题均可查阅。</p><input v-model="search" placeholder="搜索标题、判断、适用条件或提交号">
<button class="row hit" v-for="n in matches" @click="go(1,n.issue_id,1)"><b>#{{n.issue_id}} · {{issue(n.issue_id)?.title}} <ArrowUpRight/></b><p>{{n.body}}</p><small>{{n.note_key}} v{{n.rev}} · {{n.context}} · {{n.evidence_ref}}</small></button><p v-if="!matches.length">暂无匹配记录</p>
</main>
<main v-else class="wide"><small class="build">CoSolve · {{s.version}}</small><h1>项目设置</h1>
<h3>团队与智能助手</h3><p v-if="!all('members').some(m=>m.kind==='agent')">未配置 Agent，可先由人负责问题。</p>
<article class="line" v-for="m in all('members').filter(m=>m.enabled)"><b>{{m.name}}</b> <em>{{m.kind==='human'?'成员':m.is_default?'默认 Agent':'Agent'}}</em><small>{{parse(m.settings).description}} {{all('permissions').filter(r=>r.person_id===m.id).map(r=>label(r.action)).join('、')}}</small><span class="spacer"/>
<button v-if="m.kind==='agent'&&can('manage_agents')&&!m.is_default" @click="show('default',{person:m.id})">设为默认</button>
<button v-if="m.id!==s.project.creator_id&&can(m.kind==='human'?'manage_members':'manage_agents')" @click="show('disable',{person:m.id})">停用</button></article>
<div class="buttons"><button v-if="can('manage_members')" @click="show('member')">添加成员</button><button v-if="can('manage_agents')" @click="show('agent')">登记 Agent</button><button v-if="s.project.creator_id===me" @click="show('permission')">管理权限</button><button @click="show('preaccept')">接受偏好</button></div>
<h3>反馈与公共环境</h3><p>默认反馈期限 {{s.project.feedback_seconds}} 秒 · 项目 #{{pid}}</p><p v-for="e in all('environments')">#{{e.id}} {{e.location}}</p>
<div class="buttons" v-if="can('manage_settings')"><button v-for="k in ['settings','register','external']" @click="show(k)">{{label(k)}}</button></div>
</main>
</div>
<DevelopDialog v-if="op==='develop'" :state="s" :issue="i" @close="op=''" @done="followDevelopment"/>
<div v-else-if="op" class="overlay" @keydown.esc="op=''">
<dialog open aria-modal="true" :aria-label="label(op)"><form @submit.prevent="submit"><div class="line"><h2>{{label(op)}}</h2><span class="spacer"/><button type="button" class="icon" @click="op=''" aria-label="关闭"><X/></button></div>
 <div v-if="op==='depend'||op==='unlink'" class="link-preview">
   <div><small>依赖方 · #{{form.issue}}</small><b>{{issue(form.issue)?.title}}</b></div>
   <ArrowRight/>
   <div><small>成果提供方 {{form.provider?'· #'+form.provider:''}}</small><b>{{issue(form.provider)?.title||'请选择问题'}}</b></div>
 </div>
 <p v-else-if="form.issue">#{{form.issue}} · {{i.title}}</p><p v-if="info[op]" class="warn">{{info[op]}}</p>
 <p v-if="op==='depend'" class="sub">{{candidates.length?'选择当前问题需要依赖的成果提供方。依赖不会改变双方的管理权限。':'没有其他可选问题。请先新建问题，或查看已建立的依赖。'}}</p>
 <input v-if="op==='depend'&&candidates.length>5" type="search" aria-label="筛选提供方" placeholder="按编号、标题或负责人筛选提供方" v-model.trim="providerSearch" @input="form.provider=undefined">
 <p v-if="op==='unlink'" class="warn">将解除对 #{{form.provider}} {{issue(form.provider)?.title}} 的依赖，并移除附属订阅。历史记录会保留。</p>
 <p v-if="req?.kind==='grant'&&form.request===req.id">{{env(req.environment_id)}} · {{req.operation}} · {{req.resource}}<br>{{req.reason}}<br>{{req.requested_until?'申请至 '+dt(req.requested_until):'未指定结束时间'}}</p>
 <p v-if="req?.kind==='adoption'&&form.request===req.id">成果 #{{artifact(req).id}} · {{artifact(req).note_key}} v{{artifact(req).rev}}<br>{{artifact(req).evidence_ref}}</p>
 <label v-for="k in keys" :key="k">{{op==='subscribe'&&k==='next'?'触发时间':op==='permission'&&k==='person'?'成员':op==='depend'&&k==='reason'?'依赖原因':fields[k]}}
 <select v-if="opts(k)" v-model="form[k]" @change="change(k)"><option disabled :value="undefined">请选择</option><option v-for="v in opts(k)" :value="v[0]">{{v[1]}}</option></select>
 <textarea v-else-if="['reason','scope','criteria','body','context','description'].includes(k)" v-model="form[k]" :placeholder="op==='depend'?'例如，重试请求需要依靠计费去重，避免重复扣款。':placeholders[k]" rows="3"></textarea>
 <input v-else :placeholder="placeholders[k]" :type="['next','until'].includes(k)?'datetime-local':['period','seconds'].includes(k)?'number':'text'" v-model="form[k]">
 </label>
 <pre v-if="hint">{{hint}}</pre><p class="error" v-if="err">{{err}}</p>
 <div class="buttons">
 <button class="primary" :disabled="busy||checking||blocked||(op==='apply'&&!form.expected)||(op==='depend'&&(!form.provider||!form.reason?.trim()))">
 <span v-if="checking||busy" class="spin"/>{{checking?'正在核对分支…':busy?'正在处理…':op==='preview'?'读取差异':'确认'+label(op).replace('确认','')}}
 </button>
 <button v-if="op==='apply'&&!checking&&!form.expected" type="button" @click="preview">重新核对</button>
 <button type="button" @click="op='';err=''">取消</button></div>
</form></dialog></div>
</template>
