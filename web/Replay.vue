<script setup lang="ts">
import {computed,ref} from 'vue'
import {dt,find,label,parse,type Item} from './model'
import ReviewPanel from './ReviewPanel.vue'

const props=defineProps<{state:Item,note:Item,snapshot:Item}>()
defineEmits<{refresh:[],go:[page:number,id:number,tab?:number,rid?:number]}>()
const selected=ref('')
const decision=computed(()=>props.state.requests.find((r:Item)=>r.kind==='adoption'&&
 r.issue_id===props.note.issue_id&&parse(r.details).artifact===props.note.id))
const executor=computed(()=>decision.value?.to_issue_id||props.note.issue_id)
const history=computed(()=>{
 const {state:s,note:n,snapshot}=props
 const entries:{id:string,time:number,title:string,detail:string,source:string}[]=[]
 const add=(e:Item|undefined,title:string,detail='')=>{
   if(!e)return
   entries.push({id:'event'+e.id,time:e.created_at,title,detail:detail||e.reason,
     source:'事件 #'+e.id+' · '+(e.actor_id?find(s.members,e.actor_id)?.name||'未知':'系统')})
 }
 add(find(s.events,n.event_id),'封存',n.body)
 for(const e of s.events){
   if(e.issue_id!==n.issue_id||!['verify_result','verify_finished'].includes(e.kind))continue
   const v=parse(e.result)
   if(v.artifact!==n.id||v.oid!==snapshot.oid)continue
   add(e,'复验 · '+(({running:'进行中',passed:'通过',failed:'失败',interrupted:'中断'} as Record<string,string>)[v.stage] || '未知'),
     [v.image,v.log||e.reason].filter(Boolean).join('\n'))
 }
 const r=decision.value
 if(r?.close_event_id)add(find(s.events,r.close_event_id),label(r.decision||r.stage))
 // A branch grant can predate several submissions. Only an operation binds it to a result.
 const grants=new Set<number>()
 for(const a of s.applications){
   if(a.artifact_id!==n.id)continue
   const g=find(s.grants,a.grant_id)
   if(g&&!grants.has(g.id)){
     grants.add(g.id)
     entries.push({id:'grant'+g.id,time:g.granted_at,title:'所用授权',source:'授权 #'+g.id+' · '+(find(s.members,g.approved_by)?.name||'未知'),
       detail:'问题 #'+g.issue_id+' · '+g.operation+' '+g.resource+'。分支授权由应用 #'+a.id+' 引用。'})
   }
   add(find(s.events,a.event_id),'发起写入','应用 #'+a.id+' · 授权 #'+a.grant_id+' · 预期旧提交 '+a.expected_old)
   if(a.finished_at)entries.push({id:'receipt'+a.id,time:a.finished_at,title:label(a.stage),source:'应用回执 #'+a.id,detail:a.detail})
 }
 return entries.sort((a,b)=>a.time-b.time)
})
const point=computed(()=>history.value.find(e=>e.id===selected.value)||history.value.at(-1))
</script>
<template>
<section class="playback">
 <div class="heading"><b>成果 #{{note.id}} · 问题 #{{note.issue_id}}</b>
   <button class="link" @click="$emit('go',1,note.issue_id,1)">原始证据 ↗</button>
   <button class="primary" v-if="decision?.recipient_id===state.me&&['open','processing'].includes(decision.stage)" @click="$emit('go',0,note.issue_id,0,decision.id)">进入审核</button>
   <button class="primary" v-else-if="decision?.decision==='adopt'" @click="$emit('go',1,executor,0,note.id)">查看应用与授权</button>
 </div>
 <small>历史记录 · 按时间排列，未记录的状态未知</small>
 <div class="trail">
  <button v-for="e in history" :key="e.id" :aria-pressed="point===e" @click="selected=e.id">{{e.title}}</button>
 </div>
 <div v-if="point" class="moment">
   <b>{{point.title}}</b> · {{point.source}} · {{dt(point.time)}}
   <pre>{{point.detail||'详情未知'}}</pre>
 </div>
 <small>历史分支与服务版本未知。授权仅显示该成果应用时引用的记录。</small>
 <h3>当前核对</h3>
 <ReviewPanel :snapshot="snapshot" :state="state" @refresh="$emit('refresh')"/>
</section>
</template>
<style scoped>
.trail{display:flex;flex-wrap:wrap;margin:8px 0;gap:6px 16px}
.trail button{position:relative;border:none;background:var(--soft);color:#384cba;padding:8px 12px}
.trail button+button:before{content:'›';position:absolute;left:-11px;color:#7684c0;font-size:18px}
.trail button[aria-pressed=true]{background:var(--blue);color:white}
.moment{padding:12px 16px;border-radius:10px;background:#f4f6fc;font-size:14px}
pre{margin:4px 0 0;padding:0;max-height:130px;background:none}
.playback :deep(.review){background:#f7f9ff}
</style>
