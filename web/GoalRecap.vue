<script setup lang="ts">
import {computed,ref,onUnmounted} from 'vue'
import {applicationStep,type Item,label,dt,find,parse} from './model'
import type {Relations} from './relations'

const props=defineProps<{state:Item,model:Relations,root:number}>()
const emit=defineEmits<{go:[page:number,id:number,tab?:number,request?:number]}>()
const all=(name:string):Item[]=>props.state[name]||[]
const who=(id:number)=>find(all('members'),id)?.name||'待分配'
const issues=computed(()=>new Map<number,Item>(all('issues')
  .filter(i=>props.model.byId.get(i.id)?.root===props.root).map(i=>[i.id,i])))
const requests=computed(()=>all('requests').filter(r=>issues.value.has(r.issue_id)&&
  ['open','processing'].includes(r.stage)))
const mine=computed(()=>requests.value.filter(r=>r.recipient_id===props.state.me))
const deliveries=computed(()=>all('deliveries').filter(d=>issues.value.has(d.receiver_id)))

// Descendants perform their own writes. Navigate to the exact executor and artifact.
const nested=computed(()=>{
  const receipts=new Map(all('applications').map(a=>[a.artifact_id,a]))
  const snapshots=new Map(all('snapshots').map(s=>[s.artifact,s]))
  return all('requests').flatMap(r=>{
    const executor=issues.value.get(r.to_issue_id||r.issue_id)
    if(r.decision!=='adopt'||!executor||executor.id===props.root)return []
    const id=parse(r.details).artifact
    const env=find(all('environments'),snapshots.get(id)?.environment)
    const receipt=receipts.get(id)
    if(!env||receipt?.stage==='applied')return []
    return [{id,issue:executor.id,step:applicationStep(props.state,executor,env,receipt)}]
  })
})

// A single event can reach the goal directly, via its origin and via multiple deliveries.
const changes=computed(()=>{
  const received=new Map(deliveries.value.map(d=>[d.event_id,d.receiver_id]))
  const items=new Map<number,Item>()
  for(const e of all('events')){
    const target=[e.issue_id,e.origin_issue_id,received.get(e.id)].find(id=>issues.value.has(id))
    if(target)items.set(e.id,{...e,target,tab:target!==e.issue_id&&target!==e.origin_issue_id?3:e.kind==='save_note'?1:2})
  }
  return [...items.values()].sort((a,b)=>b.id-a.id)
})
const rows=computed(()=>{
  const reports=new Map<number,Item>(), wakes=new Map<number,Item>()
  for(const e of changes.value){
    if(e.kind==='report_progress'&&!reports.has(e.issue_id))reports.set(e.issue_id,e)
  }
  for(const d of deliveries.value){
    if(d.mode==='wake'&&d.event_id>(wakes.get(d.receiver_id)?.event_id||0))wakes.set(d.receiver_id,d)
  }
  const subscriptions=new Map<number,Item[]>(), pending=new Map<number,Item[]>()
  for(const s of all('subscriptions')){
    if(s.mode==='wake'&&!s.disabled_at){
      if(!subscriptions.has(s.receiver_id))subscriptions.set(s.receiver_id,[])
      subscriptions.get(s.receiver_id)!.push(s)
    }
  }
  for(const r of requests.value){
    if(!pending.has(r.issue_id))pending.set(r.issue_id,[])
    pending.get(r.issue_id)!.push(r)
  }
  return [...issues.value.values()].map(i=>{
    const report=reports.get(i.id), wake=wakes.get(i.id)
    const active=i.state==='active'
    const triggered=wake&&wake.event_id>(report?.id||0)
    const subs=subscriptions.get(i.id)||[]
    const progress=active&&!triggered&&report
    const rank=progress&&subs.length?0:active&&triggered?1:active?2:3
    return {i,report,wake,triggered,subs,progress,rank,pending:pending.get(i.id)||[]}
  }).sort((a,b)=>a.rank-b.rank||b.i.id-a.i.id)
})

// The parent remounts this component when the member, project or goal changes.
// Store exact IDs so a late delivery with an older event number stays unread.
const key=['cosolve.read.v1',props.state.me,props.state.project.id,props.root].join('.')
const error=ref(false)
function load(){
  try{return new Set<number>(JSON.parse(localStorage.getItem(key)||'[]'))}
  catch{error.value=true;return new Set<number>()}
}
const seen=ref(load())
function sync(e:StorageEvent){if(!e.key||e.key===key)seen.value=load()}
window.addEventListener('storage',sync)
onUnmounted(()=>window.removeEventListener('storage',sync))
const unread=computed(()=>changes.value.filter(e=>!seen.value.has(e.id)))
// Freeze the displayed batch while the user reads it, even across state refreshes.
const panel=ref<HTMLDetailsElement>()
const batch=ref<Item[]>([])
function showBatch(){batch.value=unread.value.slice(0,10)}
function confirmBatch(){
  const ids=load()
  for(const e of batch.value)ids.add(e.id)
  try{
    localStorage.setItem(key,JSON.stringify([...ids]))
    seen.value=ids
    batch.value=[]
    if(panel.value)panel.value.open=false
  }catch{error.value=true}
}
</script>
<template>
<section class="recap">
  <div class="heading"><strong>目标速览 · {{rows.length}} 个问题</strong>
    <b>待我决定的请求 {{mine.length}}</b>
  </div>
  <button v-for="r in mine" :key="r.id" class="my-request" @click="emit('go',0,r.issue_id,0,r.id)">
    {{label(r.kind)}} · #{{r.issue_id}} {{issues.get(r.issue_id)?.title}}
    {{parse(r.details).artifact?' · 成果 #'+parse(r.details).artifact:''}} →
  </button>
  <button v-for="n in nested" :key="n.id" class="follow-up" @click="emit('go',1,n.issue,0,n.id)">
    已采用 · 问题 #{{n.issue}} · 成果 #{{n.id}} · {{n.step}} →
  </button>
  <details ref="panel" class="changes" @toggle="panel?.open&&showBatch()">
    <summary>变化与反馈 · {{unread.length}} 条未确认</summary>
    <small>仅保存在本浏览器，按成员、项目和目标区分。每次最多显示 10 条，确认不办理请求。</small>
    <p v-if="error" class="warn">本地记录不可用，重新进入时可能再次显示。</p>
    <div v-for="e in batch" :key="e.id" class="change" :data-event="e.id">
      <button class="link" @click="emit('go',1,e.target,e.tab)">#{{e.target}} {{issues.get(e.target)?.title}} · {{label(e.kind)}} ↗</button>
      <small>事件 #{{e.id}} · {{dt(e.created_at)}} · {{e.actor_id?who(e.actor_id):'系统'}}</small>
      <div>{{e.reason}}</div>
    </div>
    <button v-if="batch.length" @click="confirmBatch">确认已看这 {{batch.length}} 条</button>
    <button v-if="unread[0]&&unread[0].id!==batch[0]?.id" class="link" @click="showBatch">查看最新</button>
    <small v-if="!unread.length">已看完当前变化</small>
  </details>
  <div class="legend">等待依据请看负责人进展。唤醒条件与反馈约定分列，订阅本身不代表等待。</div>
  <div class="issues">
    <div v-for="{i,report,wake,triggered,subs,progress,pending} in rows" :key="i.id" :data-issue="i.id">
      <div class="heading">
        <button class="link" @click="emit('go',1,i.id)">#{{i.id}} {{i.title}} ↗</button>
        <small>{{who(i.owner_id)}} · {{i.resolved_rev&&i.resolved_rev!==i.definition_rev?'待复核':label(i.state)}} · v{{i.definition_rev}}</small>
        <button class="link" @click="emit('go',1,i.id,1)">证据</button>
      </div>
      <b v-if="i.resolved_rev">按 v{{i.resolved_rev}} 已解决{{i.resolved_rev!==i.definition_rev?' · 当前版待复核':''}}</b>
      <div v-for="r in pending" :key="r.id">待{{who(r.recipient_id)}}办理 · {{label(r.kind)}} {{parse(r.details).artifact?' · 成果 #'+parse(r.details).artifact:''}}</div>
      <div v-if="progress&&report" class="progress">
        <button class="link" @click="emit('go',1,i.id,2)">进展 #{{report.id}} · {{who(report.actor_id)}} · {{dt(report.created_at)}}</button>
        <div>{{report.reason}}</div>
      </div>
      <button v-if="triggered&&wake" class="link" @click="emit('go',1,i.id,3)">唤醒已触发 #{{wake.event_id}} · {{wake.handled_at?'已处理':'未处理'}} · 查收记录 ↗</button>
      <details v-if="triggered&&report">
        <summary>触发前的进展 #{{report.id}} · 历史记录</summary>
        <p>{{report.reason}}</p>
      </details>
      <template v-if="i.state==='active'">
        <button v-for="s in subs" :key="s.id" class="link condition" @click="emit('go',1,i.id,3)">
          唤醒条件 #{{s.id}} · {{s.source_kind==='external'?'外部 '+s.external_ref:s.source_kind==='timer'?'定时 '+dt(s.next_at):'问题 #'+s.source_id}} · {{s.event_kind}} · {{s.once_only?'一次':'持续'}}
        </button>
        <small>下次反馈 {{dt(i.next_feedback_at)}}</small>
      </template>
    </div>
  </div>
</section>
</template>
<style scoped>
.recap{margin:16px 0;padding:14px;border:1px solid #d8e1fb;background:#f6f8ff;border-radius:12px;font-size:14px}
.heading{justify-content:space-between;gap:4px 10px}
.recap button{text-align:left;white-space:normal;overflow-wrap:anywhere}
.my-request,.follow-up{display:block;margin-top:8px;color:var(--blue);width:100%}
.changes{margin:10px 0;padding-top:8px}
.change,.issues>div{border-top:1px solid #dfe5f3;padding:9px 0}
.legend{font-size:13px;color:var(--muted);margin-bottom:8px}
.issues{max-height:48vh;overflow:auto;overscroll-behavior:auto}
.issues small,.condition{display:block}
.progress{white-space:pre-wrap;margin-bottom:5px}
.condition{color:#865100}
</style>
