<script setup lang="ts">
import {computed,onUnmounted,ref,watch} from 'vue'
import {BadgeCheck,CircleAlert,FlaskConical,RotateCcw} from 'lucide-vue-next'
import {api,makeId,parse,dt,recent,type Item} from './model'

const props=defineProps<{state:Item,issue:Item,snapshot:Item,request?:Item}>()
const emit=defineEmits<{refresh:[]}>()
const latest=computed(()=>{
 for(const e of recent(props.state.events||[])){
   if(e.issue_id!==props.issue.id)continue
   if(e.kind!=='verify_queued'&&e.kind!=='verify_result'&&e.kind!=='verify_finished')continue
   const r=parse(e.result)
   if(r.artifact===props.snapshot.artifact&&r.oid===props.snapshot.oid)
     return {...r,time:e.created_at}
 }
})
const enabled=computed(()=>props.request&&props.state.environments.some((e:Item)=>e.id===props.snapshot.environment&&e.can_check))
const launching=ref(false),failure=ref(''),now=ref(Date.now())
const stage=computed(()=>latest.value?.stage||'idle')
const seconds=computed(()=>Math.max(0,Math.floor(now.value/1000)-latest.value?.time))
const running=computed(()=>stage.value==='running')
let timer:number
watch(running,v=>{
 clearInterval(timer)
 if(v)timer=window.setInterval(()=>now.value=Date.now(),1000)
},{immediate:true})
onUnmounted(()=>clearInterval(timer))
async function launch(){
 if(!enabled.value||running.value||launching.value)return
 launching.value=true;failure.value=''
 const {issue,state,snapshot,request}=props
 try{
   await api('do',{action:'verify_result',project:state.project.id,issue:issue.id,version:issue.version,
          command:makeId(),request:request!.id,artifact:snapshot.artifact,oid:snapshot.oid,reason:'独立复验封存的 Git 成果'})
 }catch(e:any){failure.value=e.message}
 finally{emit('refresh');launching.value=false}
}
</script>

<template>
<small v-if="!latest">此提交暂无独立复验记录</small>
<section v-if="enabled||latest" class="verify" :class="stage" aria-label="独立复验">
 <div class="check-row">
  <span v-if="running" class="spin"/>
  <BadgeCheck v-else-if="stage==='passed'"/>
  <FlaskConical v-else-if="stage==='idle'"/>
  <CircleAlert v-else/>
  <div role="status">
    <b>{{stage==='queued'?'等待自动复验':running?'独立复验中 · '+seconds+' 秒':stage==='passed'?'独立复验通过':stage==='failed'?'复验未通过':stage==='interrupted'?'复验中断':'独立复验'}}</b>
    <small v-if="stage==='queued'">系统会按顺序复验，可以离开此页。</small>
    <small v-else-if="stage==='idle'">在断网容器内构建并运行完整测试，不写入分支。</small>
    <small v-else-if="running">可以离开此页，完成后自动更新。</small>
    <small v-else-if="stage==='passed'">{{dt(latest.time)}} · 构建、关系图、SQLite、Go 与浏览器测试</small>
    <small v-else>{{latest.detail}}</small>
  </div>
  <button type="button" v-if="enabled&&!running&&stage!=='queued'" :disabled="launching" @click="launch">
    <RotateCcw v-if="latest"/>{{launching?'正在提交…':latest?'重新复验':'开始复验'}}
  </button>
 </div>
 <p v-if="failure" role="alert" class="error">{{failure}}</p>
 <details v-if="latest&&!running">
  <summary>查看复验记录</summary>
  <small>成果 #{{snapshot.artifact}} · {{snapshot.oid}}<br>镜像 {{latest.image}}</small>
  <pre v-if="latest.log">{{latest.log}}</pre>
 </details>
</section>
</template>

<style scoped>
.verify{margin:16px 0 2px;padding:13px 15px;border-radius:10px;background:#f4f6fb;color:#41536f}
.verify.running{background:#edf2ff;color:#344ed1}
.verify.passed{background:#eaf9f3;color:#087657}
.verify.failed,.verify.interrupted{color:#973f22;background:#fff3eb}
.check-row{display:flex;align-items:center;gap:10px}
.check-row>svg{width:23px;height:23px}
.check-row>div{flex:1}
.check-row button{background:#ffffffc9;font-size:13px;padding:7px 12px;white-space:nowrap}
.verify small{display:block;font-size:12px;line-height:1.7;margin-top:2px;color:inherit}
.verify details{border-color:currentColor;color:inherit;border-top:0;padding:0;margin:6px 0 0 32px}
.verify summary{padding:0;font-size:13px}
.verify pre{background:#142440;color:#f6f8ff;max-height:260px;font-size:12px}
@media(max-width:520px){
 .verify{padding:12px}
 .check-row{flex-wrap:wrap;align-items:flex-start;gap:8px}
 .check-row>div{flex-basis:calc(100% - 34px)}
 .check-row>button{margin-left:31px}
 .verify details{margin-left:0}
}
</style>
