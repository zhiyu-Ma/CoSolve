<script setup lang="ts">
import {computed,onUnmounted,ref,watch} from 'vue'
import {applicationStep,api,dt,find,label,parse,recent,type Item} from './model'
import {publication} from './stage'
import DiffView from './DiffView.vue'
import VerificationPanel from './VerificationPanel.vue'

const props=defineProps<{state:Item,snapshot:Item,request?:Item,compact?:boolean,compare?:boolean}>()
const emit=defineEmits<{refresh:[]}>()
const note=computed(()=>find(props.state.notes,props.snapshot.artifact)!)
const issue=computed(()=>find(props.state.issues,note.value.issue_id)!)
const env=computed(()=>find(props.state.environments,props.snapshot.environment)!)
const decision=computed(()=>props.state.requests.find((r:Item)=>r.kind==='adoption'&&
 r.issue_id===issue.value.id&&parse(r.details).artifact===note.value.id))
const executor=computed(()=>find(props.state.issues,decision.value?.to_issue_id||issue.value.id))
const applications=computed(()=>recent(props.state.applications).filter(a=>a.artifact_id===note.value.id))
const who=(id:number)=>find(props.state.members,id)?.name||'待分配'
const next=computed(()=>{
 const r=decision.value
 if(!r)return '未找到取舍请求'
 if(!r.decision)return ['open','processing'].includes(r.stage)?'待取舍 · '+who(r.recipient_id):label(r.stage)
 if(r.decision!=='adopt')return label(r.decision)
 const target=check.value?{...props.snapshot,relation:check.value.error?'unavailable':check.value.relation}:props.snapshot
 const live=publication(props.state,target,applications.value[0])
 return live?live.title+' · '+live.text:applicationStep(props.state,executor.value,env.value,applications.value[0],note.value.id)
})
const opened=ref(!props.compact)
const check=ref<Item>()
const denied=ref(false)
let generation=0
onUnmounted(()=>generation++)
async function inspect(){
 const id=++generation
 check.value=undefined
 const {state,snapshot}=props
 try{
   const result=await api('review',{project:state.project.id,issue:issue.value.id,
     artifact:snapshot.artifact,environment:snapshot.environment,oid:snapshot.oid})
   if(id===generation)check.value=result
 }catch(e:any){
   if(id!==generation)return
   if(e.status===401||e.status===409){denied.value=true;emit('refresh')}
   else check.value={error:'核对失败，当前分支未知'}
 }
}
watch(()=>[props.state.project.id,props.snapshot.artifact,props.snapshot.oid,props.snapshot.environment,
 applications.value[0]?.id,applications.value[0]?.stage,opened.value].join('/'),()=>{
 generation++
 denied.value=false
 if(opened.value)inspect()
},{immediate:true})
</script>

<template>
<button v-if="!opened" @click="opened=true">核对成果与版本</button>
<section v-else-if="!denied" class="review" aria-label="成果与版本核对">
 <div v-if="compare" class="comparison">
   <div><b>候选提交</b><code>{{snapshot.oid.slice(0,12)}}</code><small>封存版本</small></div>
   <div><b>公共分支</b><code>{{check?.head?.slice(0,12)||'未知'}}</code><small>{{check?.head?check.head===snapshot.oid?'与候选一致':'与候选不同':'尚未核实'}}</small></div>
   <div><b>运行服务</b><code>{{state.version?.slice(0,12)||'未知'}}</code><small>部署未核实</small></div>
 </div>
 <div class="candidate">
  <b>封存提交 · 成果 #{{note.id}} · {{note.note_key}} v{{note.rev}}</b>
  <details v-if="compare"><summary>完整候选提交</summary><code>{{snapshot.oid}}</code></details>
  <code v-else>{{snapshot.oid}}</code>
  <VerificationPanel :snapshot="snapshot" :issue="issue" :state="state" :request="request" @refresh="emit('refresh')"/>
  <DiffView :diff="snapshot.diff"/>
 </div>
 <div class="live">
  <div class="reference">
   <b>公共分支 · {{env.branch}}</b>
   <span v-if="!check" role="status">正在核对…</span>
   <span v-else-if="check.error" class="error">{{check.error}} · 当前提交未知</span>
   <template v-else>
    <details v-if="compare"><summary>完整分支提交</summary><code>{{check.head}}</code></details>
    <code v-else>{{check.head}}</code>
    <strong>{{check.head===snapshot.oid?'当前指向此成果':check.relation==='included'?'当前版本已合入此成果':check.relation==='diverged'?'需要重新整合':check.relation==='unavailable'?'暂时无法核实':'当前与此成果不同'}}</strong>
   </template>
   <small>只读 Git 核对 · {{env.location}} {{check?.checked?dt(check.checked):''}}
    <button class="link" :disabled="!check" @click="inspect">重新核对分支</button>
   </small>
  </div>
  <div class="service">
   <b>服务运行版 · {{state.version||'未知'}}</b>
   <small>服务自报 · 项目状态接收于 {{dt(state.receivedAt)}}</small>
   <small>与此成果的部署关系尚未核实</small>
  </div>
 </div>
 <div class="next">
  <b>{{decision?.decision==='adopt'?'已采用 · ':''}}{{next}}</b>
  <small v-if="!applications.length">暂无应用回执</small>
  <details v-if="decision?.decision||applications.length">
   <summary>取舍记录 · {{applications.length}} 条应用记录</summary>
   <small v-if="decision?.decision">{{who(find(state.events,decision.close_event_id)?.actor_id)}} · {{decision.outcome}}</small>
   <div v-for="a in applications" :key="a.id">
    <b>应用 #{{a.id}} · {{a.stage==='pending'?'正在应用':label(a.stage)}}</b>
    <small>授权 #{{a.grant_id}} · {{a.finished_at?dt(a.finished_at):'尚无完成时间'}} {{a.detail}}</small>
   </div>
  </details>
 </div>
</section>
</template>

<style scoped>
.review{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 20px;margin:10px 0;padding:16px;background:white;border-radius:10px;overflow-wrap:anywhere;color:#22354a;font-weight:400;white-space:normal;font-size:14px}
.review code,.review small,.reference span{display:block;white-space:normal;overflow-wrap:anywhere}
.review code{font-size:13px;margin:4px 0;color:#334c79}
.review details,.review :deep(.diff){margin:6px 0 0;padding:0;border:0}
.review :deep(.verify){margin:6px 0;padding:8px}
.reference strong{color:#3651b2;font-size:13px}
.service,.next{border-top:1px solid var(--line);padding-top:9px}
.service{margin-top:8px}
.next{grid-column:1/-1;display:flex;align-items:baseline;gap:6px 14px;flex-wrap:wrap}
.next>b{color:#3047ae}
.next details{margin:0}
.next details[open]{flex-basis:100%}
@media(max-width:960px){
 .review{grid-template-columns:minmax(0,1fr);padding:10px}
 .live{border-top:1px solid var(--line);padding-top:9px}
}
.comparison{grid-column:1/-1;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));text-align:center;background:linear-gradient(#a4b2e1,#a4b2e1) center 6px/67% 2px no-repeat}
.comparison div:before{content:'';display:block;margin:0 auto 7px;border-radius:50%;background:var(--blue);height:13px;width:13px}
.comparison div:last-child:before{background:white;box-shadow:inset 0 0 0 2px #8995ba}
@media(max-width:480px){.comparison b,.comparison small,.comparison code{font-size:12px}}
</style>
