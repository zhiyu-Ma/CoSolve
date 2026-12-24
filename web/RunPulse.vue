<script setup lang="ts">
import {computed,ref,onUnmounted,watch} from 'vue'
import {dt,type Item} from './model'
const props=defineProps<{state:Item,issue:Item}>()
const run=computed(()=>props.state.runs?.filter((r:Item)=>r.issue_id===props.issue.id&&r.owner_epoch===props.issue.owner_epoch&&r.agent_id===props.issue.owner_id).sort((a:Item,b:Item)=>b.id-a.id)[0])
const events=computed<Item[]>(()=>run.value?props.state.events.filter((e:Item)=>e.run_id===run.value.id&&e.issue_id===props.issue.id).sort((a:Item,b:Item)=>b.id-a.id):[])
const now=ref(0)
let timer:number
function tick(){now.value=Math.floor(Date.now()/1000)}
watch(()=>run.value?.id&&!run.value?.ended_at,active=>{
 window.clearInterval(timer);tick()
 if(active)timer=window.setInterval(tick,1000)
},{immediate:true})
onUnmounted(()=>window.clearInterval(timer))
const duration=computed(()=>{
 const start=run.value.started_at,end=run.value.ended_at??now.value
 if(!Number.isFinite(start)||!Number.isFinite(end)||end<start)return '时间待核对'
 const sec=end-start
 return (sec>=3600?Math.floor(sec/3600)+' 小时 ':'')+(sec>=60?Math.floor(sec/60)%60+' 分 ':'')+sec%60+' 秒'
})
const latest=computed(()=>events.value.find(e=>['report_progress','save_note','resolve','running','start'].includes(e.kind)))
const stage=computed(()=>{
 const r=run.value
 if(r.phase==='stopping')return '停止中'
 if(r.phase==='failed')return '运行失败'
 if(r.phase==='unknown')return '运行状态待核对'
 if(r.ended_at)return r.phase==='exited'?'运行结束':'已停止'
 if(r.phase==='starting')return '启动中'
 return ({save_note:'已保存交接',resolve:'已提交结论',report_progress:'已报告进展'} as Item)[latest.value?.kind]||'运行中'
})
</script>
<template>
<section v-if="run" class="pulse" aria-label="运行进展">
 <div><b>{{stage}}</b><span>{{run.ended_at?'用时':run.phase==='starting'?'已等待':'已运行'}} {{duration}}</span></div>
 <small>最近记录 {{dt(latest?.created_at||run.started_at)}}{{run.phase==='starting'?' · 等待启动回执':''}}</small>
 <p v-if="latest&&['report_progress','save_note','resolve'].includes(latest.kind)">{{latest.reason}}</p>
 <p v-if="run.phase==='failed'||run.phase==='unknown'">请先在活动记录核对退出原因和实际运行状态，再决定是否重新启动。</p>
</section>
</template>
<style scoped>
.pulse{padding:11px 14px;border-left:3px solid #7788fe;background:#f5f7fe;border-radius:6px 12px 12px 6px;color:#3f5079;margin:12px 0;font-size:14px;overflow-wrap:anywhere}
.pulse div{display:flex;gap:6px 16px;align-items:center;flex-wrap:wrap}.pulse span{font-variant-numeric:tabular-nums}
.pulse small{display:block;margin-top:4px}.pulse p{font-size:14px;margin:6px 0;line-height:1.6;max-height:6em;overflow:auto}
</style>
