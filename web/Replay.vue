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
const effects:Record<string,string>={
 '已封存':'保存了候选提交，尚不能据此判断分支或部署状态。',
 '已采用':'记录了选版决定，此步骤没有写入公共分支。',
 '已放弃':'该候选未被采用，此步骤没有写入公共分支。',
 '已授权':'授予了应用所引用的分支权限，授权本身不写入代码。',
 '已撤权':'收回了该授权，不会撤销此前完成的写入。',
 '已发起写入':'已发起分支更新，实际结果以回执为准。',
 '已应用':'回执确认当时已写入公共分支，服务部署情况未知。',
 '失败':'本次应用失败，原因见回执。'
}
const history=computed(()=>{
 const {state:s,note:n,snapshot}=props
 const entries:{id:string,time:number,title:string,detail:string,source:string}[]=[]
 const add=(e:Item|undefined,title:string,detail='')=>{
   if(!e)return
   entries.push({id:'event'+e.id,time:e.created_at,title,detail:detail||e.reason,
     source:'事件 #'+e.id+' · '+(e.actor_id?find(s.members,e.actor_id)?.name||'未知':'系统')})
 }
 add(find(s.events,n.event_id),'已封存',n.body)
 for(const e of s.events){
   if(e.issue_id!==n.issue_id||!['verify_result','verify_finished'].includes(e.kind))continue
   const v=parse(e.result)
   if(v.artifact!==n.id||v.oid!==snapshot.oid)continue
   add(e,'复验 · '+(({running:'进行中',passed:'通过',failed:'失败',interrupted:'中断'} as Record<string,string>)[v.stage] || '未知'),
     [v.image,v.log||e.reason].filter(Boolean).join('\n'))
 }
 const r=decision.value
 if(r?.close_event_id)add(find(s.events,r.close_event_id),r.decision==='adopt'?'已采用':r.decision==='decline_result'?'已放弃':label(r.decision||r.stage))
 // A branch grant can predate several submissions. Only an operation binds it to a result.
 const grants=new Set<number>()
 for(const a of s.applications){
   if(a.artifact_id!==n.id)continue
   const g=find(s.grants,a.grant_id)
   if(g&&!grants.has(g.id)){
     grants.add(g.id)
     entries.push({id:'grant'+g.id,time:g.granted_at,title:'已授权',source:'授权 #'+g.id+' · '+(find(s.members,g.approved_by)?.name||'未知'),
       detail:'问题 #'+g.issue_id+' · '+g.operation+' '+g.resource+'。分支授权由应用 #'+a.id+' 引用。'})
     if(g.revoked_at)entries.push({id:'revoke'+g.id,time:g.revoked_at,title:'已撤权',
       source:'授权 #'+g.id,detail:'问题 #'+g.issue_id+' · '+g.resource+' · 撤回时间 '+dt(g.revoked_at)})
   }
   add(find(s.events,a.event_id),'已发起写入','应用 #'+a.id+' · 授权 #'+a.grant_id+' · 预期旧提交 '+a.expected_old)
   if(a.finished_at)entries.push({id:'receipt'+a.id,time:a.finished_at,title:label(a.stage),source:'应用回执 #'+a.id,detail:a.detail})
 }
 // Grant timestamps have second precision. Keep revocation after its use on ties.
 return entries.sort((a,b)=>a.time-b.time||Number(a.title==='已撤权')-Number(b.title==='已撤权'))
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
 <small>只读时间轴 · 选择节点查看当时的影响</small>
 <div class="trail">
  <button v-for="e in history" :key="e.id" :aria-pressed="point===e" @click="selected=e.id">{{e.title}}</button>
 </div>
 <div v-if="point" :key="point.id" class="moment">
   <b>{{point.title}}</b> · {{point.source}} · {{dt(point.time)}}
   <div>{{effects[point.title]||point.title+'，仅记录该提交的检查结果。'}}</div>
   <details><summary>原始依据</summary><pre>{{point.detail||'详情未知'}}</pre></details>
 </div>
 <small>仅列出实际应用引用的授权。未记录的历史分支及服务版本未知。</small>
 <h3>版本对照 · 当前核对</h3>
 <ReviewPanel compare :snapshot="snapshot" :state="state" @refresh="$emit('refresh')"/>
</section>
</template>
<style scoped>
.trail{display:flex;flex-wrap:wrap;margin:12px 0}
.trail button{position:relative;border:none;background:none;color:#576684;padding:24px 6px 6px;flex:1 0 86px;font-size:13px}
.trail button:before{content:'';position:absolute;top:10px;left:0;width:100%;height:2px;background:#bcc8ef}
.trail button:first-child:before{left:50%;width:50%}
.trail button:last-child:before{width:50%}
.trail button:only-child:before{display:none}
.trail button:after{content:'';position:absolute;top:5px;left:calc(50% - 6px);width:8px;height:8px;border-radius:50%;border:2px solid #8495d6;background:white}
.trail button[aria-pressed=true]{color:#3046bb;font-weight:bold}
.trail button[aria-pressed=true]:after{background:var(--blue);border-color:var(--blue);box-shadow:0 0 0 4px #dbe1ff}
.moment details{border:0;margin:0;padding:0}
.moment{padding:12px 16px;border-radius:10px;background:#f4f6fc;font-size:14px}
pre{margin:4px 0 0;padding:0;max-height:130px;background:none}
.playback :deep(.review){background:#f7f9ff}
</style>
