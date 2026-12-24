<script setup lang="ts">
import {computed,ref,onUnmounted} from 'vue'
import {type Item,label,dt,find,parse} from './model'
import {Activity,CheckCircle2,Clock3,Circle} from 'lucide-vue-next'
import {opening} from './reading'
import type {Relations} from './relations'

const props=defineProps<{state:Item,model:Relations,root:number,focus:number,follow:Item[]}>()
const emit=defineEmits<{go:[page:number,id:number,tab?:number,request?:number]}>()
const all=(name:string):Item[]=>props.state[name]||[]
const who=(id:number)=>find(all('members'),id)?.name||'待分配'
const issues=computed(()=>new Map<number,Item>(all('issues')
  .filter(i=>props.model.byId.get(i.id)?.root===props.root).map(i=>[i.id,i])))
const requests=computed(()=>all('requests').filter(r=>issues.value.has(r.issue_id)&&
  ['open','processing'].includes(r.stage)))
const mine=computed(()=>requests.value.filter(r=>r.recipient_id===props.state.me).reverse())
const deliveries=computed(()=>all('deliveries').filter(d=>issues.value.has(d.receiver_id)))

const writes=computed(()=>props.follow.filter(f=>f.mine&&issues.value.has(f.executor.id)))
const nested=computed(()=>writes.value.filter(f=>f.executor.id!==props.focus))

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

const picked=ref(0)
const nodes=computed(()=>props.model.ordered.filter(n=>n.root===props.root))
const focusId=computed(()=>{
  if(picked.value)return picked.value
  if(props.focus!==props.root)return props.focus
  return mine.value[0]?.issue_id||writes.value.find(f=>f.mine)?.executor.id||nodes.value.find(n=>n.running)?.id||rows.value[0]?.i.id
})
const detail=computed(()=>rows.value.filter(row=>row.i.id===focusId.value))
const node=computed(()=>props.model.byId.get(focusId.value))
const run=computed(()=>all('runs').filter(r=>r.issue_id===focusId.value).at(-1))

// Keep the selected node on the canvas even on very broad branches.
const local=computed(()=>{
 const center=node.value!
 const parent=props.model.byId.get(center.parent)
 const siblings=parent?.children.filter(id=>id!==center.id)||[]
 const cols=[...(parent?[[parent.id]]:[]),[center.id,...siblings.slice(0,1)],center.children.slice(-2)].filter(c=>c.length)
 const points=cols.flatMap((column,k)=>column.map((id,j)=>({
   n:props.model.byId.get(id)!,x:100*(k+.5)/cols.length,y:column.length===1?50:25+50*j,
   pending:requests.value.some(r=>r.issue_id===id)
 })))
 const paths=points.flatMap(p=>{
   const from=points.find(q=>q.n.id===p.n.parent)
   if(!from)return []
   const mid=(from.x+p.x)/2
   return ['M'+from.x+' '+from.y+' C'+mid+' '+from.y+' '+mid+' '+p.y+' '+p.x+' '+p.y]
 })
 return {points,paths,width:Math.min(52,78/cols.length),siblings}
})
function pick(id:number){picked.value=id}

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
  <div class="heading">
    <strong>{{mine.length?'需要你决定':writes.some(f=>f.mine)?'查看采用后续':'暂无待你处理的事项'}}</strong>
    <small>待我决定的请求 {{mine.length}} · {{rows.filter(r=>r.i.state==='active').length}} 个推进中</small>
  </div>
  <div class="attention" v-if="mine.length||nested.length">
   <button v-for="r in mine.slice(0,1)" class="my-request" @click="emit('go',0,r.issue_id,0,r.id)">
    {{label(r.kind)}} · {{opening(find(all('notes'),parse(r.details).artifact)?.body)||issues.get(r.issue_id)?.title}} ↗
   </button>
   <button v-if="!mine.length&&nested.length" class="follow-up" @click="emit('go',1,nested[0].executor.id,0,nested[0].id)">
    {{nested[0].executor.title}} · {{nested[0].title}} ↗
   </button>
   <details v-if="mine.length+nested.length>1">
    <summary>其余 {{mine.length+nested.length-1}} 项{{mine.length&&nested.length?' · 含采用后续':''}}</summary>
    <button v-for="r in mine.slice(1)" :key="r.id" class="my-request" @click="emit('go',0,r.issue_id,0,r.id)">
     {{parse(r.details).artifact?'成果 #'+parse(r.details).artifact+' · ':''}}{{label(r.kind)}} · #{{r.issue_id}} {{issues.get(r.issue_id)?.title}}
    </button>
    <button v-for="n in nested.slice(mine.length?0:1)" :key="n.id" class="follow-up" @click="emit('go',1,n.executor.id,0,n.id)">
     成果 #{{n.id}} · 问题 #{{n.executor.id}} · {{n.step}} ↗
    </button>
   </details>
  </div>
  <div class="terrain">
   <div class="map">
    <div class="branches" aria-label="局部管理关系">
     <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <path v-for="path in local.paths" :d="path" vector-effect="non-scaling-stroke"/>
     </svg>
     <button v-for="{n,x,y,pending} in local.points" :key="n.id" :data-node="n.id" :title="n.title"
       :aria-pressed="focusId===n.id" :style="{left:x+'%',top:y+'%',width:local.width+'%'}" @click="pick(n.id)">
      <span><Activity v-if="n.running"/><Clock3 v-else-if="pending"/><CheckCircle2 v-else-if="n.state==='resolved'"/><Circle v-else/>
       #{{n.id}} {{n.running?'运行':pending?'待决':label(n.state)}}</span>
      <b>{{n.title}}</b>
     </button>
    </div>
    <div class="jump">
     <select v-if="local.siblings.length" aria-label="切换同级" value="" @change="pick(Number(($event.target as HTMLSelectElement).value))">
      <option disabled value="">同级 {{local.siblings.length}}</option>
      <option v-for="id in local.siblings" :value="id">#{{id}} {{issues.get(id)?.title}}</option>
     </select>
     <select aria-label="定位问题" :value="focusId" @change="pick(Number(($event.target as HTMLSelectElement).value))">
      <option v-for="n in nodes" :value="n.id">#{{n.id}} {{n.title}}</option>
     </select>
    </div>
   </div>
   <div class="issues">
    <div v-for="{i,report,wake,triggered,subs,progress,pending} in detail" :key="i.id" :data-issue="i.id">
      <small>当前重点 · {{run?'运行 · '+label(run.phase):'暂无运行'}}</small>
      <div class="heading">
        <button class="link" @click="emit('go',1,i.id)">#{{i.id}} {{i.title}} ↗</button>
        <small>{{who(i.owner_id)}} · {{i.resolved_rev&&i.resolved_rev!==i.definition_rev?'待复核':label(i.state)}}</small>
        <button class="link" @click="emit('go',1,i.id,1)">证据</button>
      </div>
      <details v-if="i.resolved_rev"><summary>{{i.resolved_rev!==i.definition_rev?'旧结论待复核':'按当前标准标记已解决'}}</summary>当前 v{{i.definition_rev}} · 按 v{{i.resolved_rev}} 已解决</details>
      <div v-for="r in pending" :key="r.id">待{{who(r.recipient_id)}}办理 · {{label(r.kind)}} </div>
      <b class="next" v-if="writes.some(f=>f.executor.id===i.id)">下一步 · {{writes.find(f=>f.executor.id===i.id)?.title}}</b>
      <b class="next" v-else>{{pending.length?'下一步 · 查看待办':triggered?'下一步 · 查看唤醒记录':i.state==='active'?subs.length?'下一步 · 核对继续条件':node?.running?'下一步 · 跟踪运行':'下一步 · 查看进展与证据':'下一步 · 核对结论'}}</b>
      <div v-if="progress&&report&&subs.length" class="progress">
        <button class="link" @click="emit('go',1,i.id,2)">进展 · {{who(report.actor_id)}} · {{dt(report.created_at)}}</button>
        <div>{{opening(report.reason)}}</div><details v-if="opening(report.reason)!==report.reason"><summary>进展原文</summary>{{report.reason}}</details>
      </div>
      <details v-else-if="progress&&report"><summary>负责人进展</summary>{{report.reason}}</details>
      <details v-if="triggered&&wake"><summary>唤醒已触发 · {{wake.handled_at?'已处理':'未处理'}}</summary><button class="link" @click="emit('go',1,i.id,3)">唤醒已触发 #{{wake.event_id}} · {{wake.handled_at?'已处理':'未处理'}} · 查收记录 ↗</button></details>
      <details v-if="triggered&&report">
        <summary>触发前的进展 · 历史记录</summary>
        <p>{{report.reason}}</p>
      </details>
      <template v-if="i.state==='active'">
        <details v-if="subs.length"><summary>唤醒条件 · {{subs.length}} 项</summary>
        <button v-for="s in subs" :key="s.id" class="link condition" @click="emit('go',1,i.id,3)">
          唤醒条件 #{{s.id}} · {{s.source_kind==='external'?'外部 '+s.external_ref:s.source_kind==='timer'?'定时 '+dt(s.next_at):'问题 #'+s.source_id}} · {{s.event_kind}} · {{s.once_only?'一次':'持续'}}
        </button>
        </details>
        <small>下次反馈 {{dt(i.next_feedback_at)}}</small>
      </template>
      <small v-if="subs.length">订阅不代表等待，请核对负责人进展。</small>
      <button v-for="d in node?.outgoing" class="link" @click="emit('go',1,d.provider_id)">依赖 → #{{d.provider_id}} · {{opening(d.reason)||'查看依赖'}}</button>
      <button v-for="d in node?.incoming" class="link" @click="emit('go',1,d.consumer_id)">供给 ← #{{d.consumer_id}} · {{opening(d.reason)||'查看依赖'}}</button>
      <div><button class="link" @click="emit('go',4,i.id)">查看关系图 ↗</button>
      <button class="link" @click="emit('go',4,i.id,1)">显示全部依赖 ↗</button></div>
    </div>
   </div>
  </div>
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
</section>
</template>
<style scoped>
.recap{margin:14px 0 24px;font-size:14px}
strong{font-size:18px;color:#283d9d}
.terrain{display:grid;grid-template-columns:minmax(0,1.45fr) minmax(0,1fr);gap:20px;background:#f5f7ff;border-radius:14px;padding:14px;align-items:center}
.branches{height:188px;position:relative;background:radial-gradient(#dce3fa 1px,transparent 1px) 0 0/15px 15px}
.branches>svg{width:100%;height:100%;stroke:#8a9bda;fill:none;stroke-width:1.7}
.branches button{position:absolute;transform:translate(-50%,-50%);display:block;padding:9px 6px;color:#384872;border:0;box-shadow:0 2px 8px #202e6314}
.branches button[aria-pressed=true]{background:#4056ce;color:white;box-shadow:0 0 0 4px #dce3ff}
.branches span,.branches b{display:block;text-overflow:ellipsis;overflow:hidden;white-space:nowrap}
.branches span{font-size:12px}
.branches span svg{width:13px;height:13px}
.jump{display:flex;gap:6px;margin-top:6px}
.jump select{padding:4px 6px;border:0;font-size:13px;background:#e7ecff;color:#3044a8}
.jump select+select{flex:2}
.jump select:first-child{flex:1}
.next{display:block;margin:6px 0;color:#344bbc}
@media(max-width:1000px){.terrain{display:flex;flex-direction:column;align-items:stretch;padding:9px;gap:2px}.map{display:contents}.jump{order:3}.branches{height:128px}.branches button{padding:6px 3px;font-size:12px}.issues{margin-top:8px}.issues .heading{margin:0}.issues .heading button:first-child{display:block;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:100%}}
.heading{justify-content:space-between;gap:4px 10px}
.recap button{text-align:left;white-space:normal;overflow-wrap:anywhere}
.attention{margin-bottom:6px}
.attention details{border:0;padding:0;margin:0}
.attention details[open]{max-height:128px;overflow:auto}
.attention>button{display:block;text-align:left;padding:5px 8px;margin:0;background:var(--soft);border:none;text-overflow:ellipsis;overflow:hidden;white-space:nowrap}
@media(max-width:420px){.attention>button{font-size:13px}.attention summary{font-size:12px}}
.my-request,.follow-up{display:block;margin-top:8px;color:var(--blue);width:100%}
.changes{margin:10px 0;padding-top:8px}
.change{border-top:1px solid #dfe5f3;padding:9px 0}


.issues small,.condition{display:block}
.progress{white-space:pre-wrap;margin-bottom:5px}
.condition{color:#865100}
</style>
