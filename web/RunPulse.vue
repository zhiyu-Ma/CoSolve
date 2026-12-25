<script setup lang="ts">
import {computed,ref,onUnmounted,watch} from 'vue'
import {Activity,CheckCircle2,Clock3,ChevronDown,FileText,ArrowUpRight} from 'lucide-vue-next'
import {dt,type Item} from './model'
import {currentRuns,elapsed,progress} from './progress'
const props=defineProps<{state:Item,issue:Item,compact?:boolean,home?:boolean}>()
const emit=defineEmits<{open:[id:number],result:[id:number]}>()
const runs=computed(()=>currentRuns(props.state,props.issue))
const selected=ref(0)
const run=computed(()=>runs.value.find(r=>r.id===selected.value)||runs.value[0])
const active=computed(()=>run.value&&!run.value.ended_at)
const info=computed(()=>progress(props.state,props.issue,run.value))
const older=computed(()=>{
 if(props.compact||selected.value||info.value.results.length)return
 for(const r of runs.value.slice(1)){
   const p=progress(props.state,props.issue,r)
   if(p.results.length)return {run:r,note:p.results[0]}
 }
})
const clock=ref(0)
let timer:number
function tick(){clock.value=Math.floor(Date.now()/1000)}
watch(()=>runs.value[0]?.id,()=>{selected.value=0})
watch(()=>active.value,value=>{
 window.clearInterval(timer);tick()
 if(value)timer=window.setInterval(tick,1000)
},{immediate:true})
onUnmounted(()=>window.clearInterval(timer))
const now=computed(()=>props.state.server_time&&props.state.receivedAt?props.state.server_time+Math.max(0,clock.value-props.state.receivedAt):clock.value)
const starting=computed(()=>run.value.phase==='starting')
const age=computed(()=>now.value-info.value.lastAt)
const attention=computed(()=>['failed','unknown'].includes(run.value.phase)||starting.value&&age.value>=60)
const message=computed(()=>{
 const r=run.value
 if(starting.value)return age.value>=60?'还没收到启动回执。请检查本机运行环境，无需重复委派。':'任务已登记，等待助手连接。'
 if(r.phase==='stopping')return '已请求停止，正在等待确认。'
 if(['failed','unknown'].includes(r.phase))return r.phase==='failed'?'这次运行未正常完成。请在活动记录核对原因。':'暂时无法确认助手是否还在运行，请先核查，不要重复启动。'
 return info.value.report||info.value.overview?.body||info.value.results[0]?.body||(active.value?'助手已连接，等待第一条进展说明。':'本次没有留下进展说明。')
})
// A timeline of recorded events, never an estimate of how much work remains.
const milestones=computed(()=>{
 const rows=info.value.rows
 const report=rows.find(row=>row.title==='进展')
 const delivery=rows.filter(row=>row.title==='已交付结果').at(-1)
 return rows.filter((row,k)=>k===0||row===report||row===delivery||!!run.value.ended_at&&k===rows.length-1)
})
const time=(n:number)=>new Date(n*1000).toLocaleTimeString('zh-CN',{hour12:false})
</script>
<template>
<section v-if="run" class="pulse" :class="{compact,attention,ended:!active}" aria-label="运行进展">
 <div class="pulse-head">
  <b class="phase" role="status"><Clock3 v-if="attention||starting"/><Activity v-else-if="active"/><CheckCircle2 v-else/>{{info.phase}}</b>
  <span>{{!active?'用时':starting?'已等待':'已运行'}} {{elapsed((run.ended_at??now)-run.started_at)}}</span>
  <select v-if="!compact&&runs.length>1" aria-label="查看历次运行" :value="run.id" @change="selected=Number(($event.target as HTMLSelectElement).value)===runs[0].id?0:Number(($event.target as HTMLSelectElement).value)">
   <option v-for="(r,k) in runs" :value="r.id">{{k?'以往':'本次'}} · {{dt(r.started_at)}}</option>
  </select>
 </div>
 <h3 v-if="home">{{issue.title}}</h3>
 <ol v-if="home&&milestones.length>1" class="moments" aria-label="本次关键进展">
  <li v-for="(row,k) in milestones" :key="k"><time :title="dt(row.time)">{{time(row.time)}}</time>
   <span>{{row.title==='进展'?'首次汇报':row.title==='已交付结果'?'提交结果':k&&k===milestones.length-1&&row.title==='已交付'?'运行结束':row.title}}</span>
  </li>
 </ol>
 <p class="pulse-message">{{message}}</p>
 <small v-if="active" :title="dt(info.lastAt)">{{starting?'提交于':'最近活动'}} {{time(info.lastAt)}}<template v-if="info.activity"> · {{info.activity}}</template><template v-if="!starting&&age>=60"> · 已有 {{elapsed(age)}} 没有新记录</template></small>
 <small v-else>{{dt(run.ended_at)}} 结束</small>
 <template v-if="!compact">
 <div class="pulse-foot">
  <button v-for="note in info.results" class="result-open" @click="emit('result',note.id)"><FileText/>查看结果{{info.results.length>1?' #'+note.id:''}}</button>
  <button v-if="older" class="result-open" @click="emit('result',older.note.id)"><FileText/>查看上次结果</button>
  <button v-if="home" class="link" @click="emit('open',issue.id)">任务详情<ArrowUpRight/></button>
 </div>
 <details :key="run.id" class="pulse-steps">
  <summary><ChevronDown/>{{home?'查看过程':'本次过程'}} · {{info.rows.length}} 条记录</summary>
  <ol><li v-for="(row,k) in info.rows"><time :title="dt(row.time)">{{time(row.time)}}</time><span>{{row.title}}</span><p v-if="row.text">{{row.text}}</p></li></ol>
 </details>
 </template>
</section>
</template>
<style scoped>
.pulse{--accent:#3157c8;--wash:#eef3ff;background:white;border:1px solid #dce4f0;border-radius:14px;padding:18px 20px;margin:14px 0;overflow-wrap:anywhere;color:#263b55}
.ended{--accent:#08725d;--wash:#e7f7f1}.attention{--accent:#90520c;--wash:#fff3dc}
.pulse-head,.phase,.pulse-foot,summary{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.pulse-head,small,time{font-variant-numeric:tabular-nums;color:#60718b;font-size:13px}
.phase{font-size:14px;color:var(--accent);background:var(--wash);padding:5px 9px;border-radius:7px}
.pulse-head select{width:auto;max-width:100%;margin:0 0 0 auto;font-size:13px;padding:5px 8px}
.pulse svg{width:16px;height:16px}.pulse h3{font-size:18px;color:#192e48;font-weight:650;margin:14px 0 4px}
.pulse-message{line-height:1.7;margin:10px 0 5px;font-size:15px;white-space:pre-line;max-height:10em;overflow:auto}
.pulse-foot:not(:empty){margin:12px 0 0}.result-open{color:#304fbb;background:#eff3ff;border:none}
.pulse-steps{padding:0;margin:14px 0 0;border:0;border-top:1px solid #e4ebf3;border-radius:0}
summary{font-size:14px;color:#516380;padding-top:12px;cursor:pointer}details[open] summary svg{transform:rotate(180deg)}
ol{list-style:none;margin:18px 0 0 7px;padding:0}
li{display:grid;grid-template-columns:80px minmax(0,1fr);padding:0 0 18px 18px;border-left:2px solid #dfe6f6;position:relative;font-size:14px;line-height:1.6}
li:last-child{border-color:transparent;padding-bottom:0}
li:before{content:'';position:absolute;left:-5px;top:6px;width:8px;height:8px;border-radius:50%;background:#b0c1e5}
li:last-child:before{background:var(--accent);box-shadow:0 0 0 4px var(--wash)}
li p{grid-column:2;margin:4px 0 0;color:#475971;white-space:pre-line}
.moments{display:flex;margin:17px 0;padding:13px 20px 11px;background:linear-gradient(108deg,#f2f5ff,#eff9f9);border-radius:14px;overflow:auto}
.moments li{display:flex;flex-direction:column;gap:3px;min-width:76px;padding:0;flex:1;border:0;font-size:13px;color:#475470}
.moments li:before{position:relative;left:0;top:0;background:#6d6ae9;margin:4px 0 7px;box-shadow:0 0 0 4px #756cf51a}
.moments li:not(:last-child):after{position:absolute;content:"";height:2px;background:#bdc6f4;top:7px;left:13px;right:5px}
.moments time{color:#273557;font-weight:600;letter-spacing:.3px}
.moments li:last-child{flex:0 0 80px}
.moments li:last-child:before{background:var(--accent);box-shadow:0 0 0 4px var(--wash)}
.compact{padding:10px 12px;margin:8px 0;background:#f8faff}.compact .pulse-message{font-size:14px;max-height:5em}
@media(max-width:660px){.pulse{padding:12px}li p{grid-column:1/3}.pulse-head select{margin:0}}
</style>
