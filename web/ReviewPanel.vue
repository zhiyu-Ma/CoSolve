<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {api,dt,find,label,parse,recent,type Item} from './model'
import DiffView from './DiffView.vue'
import VerificationPanel from './VerificationPanel.vue'

const props=defineProps<{state:Item,snapshot:Item,request?:Item,compact?:boolean}>()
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
 const a=applications.value[0]
 if(a?.stage==='pending')return '正在应用，请等待回执'
 if(a?.stage==='unknown')return '写入待核查，请勿重复应用'
 if(a?.stage==='applied')return '已有写入回执，请核对当前分支和运行版'
 const matches=(g:Item)=>g.issue_id===executor.value?.id&&g.environment_id===env.value.id&&
   g.operation==='apply'&&g.resource===env.value.branch
 const owner=who(executor.value?.owner_id)
 if(props.state.grants.some((g:Item)=>matches(g)&&g.valid))return '待应用 · '+owner+' 确认写入'
 const grant=props.state.requests.find((q:Item)=>q.kind==='grant'&&matches(q)&&['open','processing'].includes(q.stage))
 return '待授权 · '+(grant?who(grant.recipient_id)+' 审批':owner+' 取得目标分支授权')
})
const opened=ref(!props.compact)
const check=ref<Item>()
const denied=ref(false)
let generation=0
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
 if(opened.value)inspect()
},{immediate:true})
</script>

<template>
<button v-if="!opened" @click="opened=true">核对成果与版本</button>
<section v-else-if="!denied" class="review" aria-label="成果与版本核对">
 <b>成果 #{{note.id}} · {{note.note_key}} v{{note.rev}} · {{env.location}}</b>
 <code>{{snapshot.oid}}</code>
 <DiffView :diff="snapshot.diff"/>
 <VerificationPanel :snapshot="snapshot" :issue="issue" :state="state" :request="request" @refresh="emit('refresh')"/>
 <div><b>{{decision?.decision==='adopt'?'已采用 · ':''}}{{next}}</b>
 <small v-if="decision?.decision">{{who(find(state.events,decision.close_event_id)?.actor_id)}} · {{decision.outcome}}</small></div>
 <div v-for="a in applications" :key="a.id">
  <b>应用 #{{a.id}} · {{a.stage==='pending'?'正在应用':label(a.stage)}}</b>
  <small>授权 #{{a.grant_id}} · {{a.finished_at?dt(a.finished_at):'尚无完成时间'}} {{a.detail}}</small>
 </div>
 <small v-if="!applications.length">暂无应用回执</small>
 <div class="reference">
  <b>公共分支 · {{env.branch}}</b>
  <small>只读 Git 核对 · {{env.location}} {{check?.checked?dt(check.checked):''}}</small>
  <span v-if="!check" role="status">正在核对…</span>
  <span v-else-if="check.error" class="error">{{check.error}} · 当前提交未知</span>
  <template v-else>
   <code>{{check.head}}</code>
   <strong>{{check.head===snapshot.oid?'当前指向此成果':'当前与此成果不同'}}</strong>
  </template>
  <button class="link" :disabled="!check" @click="inspect">重新核对分支</button>
 </div>
 <div><b>服务运行版 · {{check?.version||state.version}}</b>
 <small>CoSolve 服务自报 · 与此成果的部署关系尚未核实</small></div>
</section>
</template>

<style scoped>
.review{display:grid;grid-template-columns:minmax(0,1fr);gap:10px;margin:12px 0;overflow-wrap:anywhere;color:var(--ink,#22354a);font-weight:400;white-space:normal}
.review code,.review small{display:block;white-space:normal;overflow-wrap:anywhere}
.reference{padding:12px;border-radius:10px;background:#f2f6fa}
.reference code{margin:6px 0}
.reference button{display:block;margin-top:6px}
</style>
