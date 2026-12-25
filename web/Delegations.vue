<script setup lang="ts">
import {computed,ref} from 'vue'
import type {Item} from './model'
import {myWork,progress} from './progress'
import {Activity,ArrowUpRight,CheckCircle2,Waypoints,Clock3} from 'lucide-vue-next'
import RunPulse from './RunPulse.vue'
const props=defineProps<{state:Item}>()
const emit=defineEmits<{open:[id:number],result:[id:number],graph:[id:number]}>()
const work=computed(()=>myWork(props.state))
const pick=ref(0)
const chosen=computed(()=>work.value.find(w=>w.issue.id===pick.value)||work.value[0])
const stages=computed(()=>new Map(work.value.map(w=>[w.issue.id,progress(props.state,w.issue,w.run).phase])))
const active=computed(()=>work.value.filter(w=>!w.run.ended_at))
</script>
<template>
<section class="my-work" aria-label="我的委派">
 <div class="flight">
  <svg class="trails" viewBox="0 0 620 160" fill="none" aria-hidden="true" preserveAspectRatio="xMaxYMid slice">
   <defs><linearGradient id="trail"><stop stop-color="#8d83ff" stop-opacity="0"/><stop offset=".5" stop-color="#8d83ff"/><stop offset="1" stop-color="#5ef4df"/></linearGradient></defs>
   <path v-for="k in 22" :key="k" :d="'M0 '+(40+k*6)+' C230 '+(220-k*7)+' 260 '+(-80+k*4)+' 445 '+(78+k*3)+' S610 '+(90-k*8)+' 720 10'" stroke="url(#trail)" stroke-width=".8" opacity=".48"/>
   <path d="M0 140 C170 180 242 74 336 74 S461 120 535 50 L610 -20" stroke="url(#trail)" stroke-width="2"/>
   <g v-for="(point,n) in ['336 74','535 50']" :key="point" :transform="'translate('+point+')'" :fill="n?'#63fbe0':'#b9b3ff'">
    <circle r="19" opacity=".12"/><circle r="10" opacity=".26"/><circle r="4.5" fill="white"/>
   </g>
  </svg>
  <h1>我的委派</h1>
  <div class="numbers"><Activity/>{{active.length}} 项进行中<span/>{{work.length-active.length}} 项已结束</div>
 </div>
 <div v-if="chosen" class="work-grid">
  <div class="queue" aria-label="切换委派">
   <button v-for="w in work" :key="w.issue.id" :aria-pressed="chosen.issue.id===w.issue.id" @click="pick=w.issue.id">
    <span class="row-title">{{w.issue.title}}</span>
    <span class="row-phase" :class="{live:!w.run.ended_at}"><Clock3 v-if="w.run.ended_at"/><Activity v-else/>{{stages.get(w.issue.id)}}</span>
   </button>
  </div>
  <div class="focus">
   <RunPulse home :state="state" :issue="chosen.issue" :key="chosen.issue.id" @open="emit('open',$event)" @result="emit('result',$event)"/>
   <div class="links">
    <span v-if="chosen.issue.criteria"><b>验收要求</b>{{chosen.issue.criteria}}</span>
    <button class="link" @click="emit('graph',chosen.issue.id)"><Waypoints/>查看分工与依赖<ArrowUpRight/></button>
   </div>
  </div>
 </div>
 <div v-else class="desk-empty"><CheckCircle2/><h2>还没有委派</h2><p>在关系图里选择一个目标，委派后可在这里跟进。</p><button class="primary" @click="emit('graph',0)">打开关系图<ArrowUpRight/></button></div>
</section>
</template>
<style scoped>
.flight{position:relative;isolation:isolate;overflow:hidden;background:radial-gradient(ellipse at top right,#145881 0%,transparent 45%),linear-gradient(112deg,#111a38,#292963);border-radius:22px;color:white;padding:32px 38px}
.trails{position:absolute;z-index:-1;right:0;top:0;width:62%;height:100%}
.flight h1{font-size:30px;letter-spacing:1px}.numbers,.row-phase,.links{display:flex;align-items:center;gap:10px}
.numbers{color:#d9dbff;margin-top:14px;font-size:14px;font-variant-numeric:tabular-nums}.numbers svg{color:#55f5d2}.numbers span{width:1px;height:14px;background:#ffffff4a;margin:0 6px}
.work-grid{display:grid;grid-template-columns:minmax(236px,29%) minmax(0,1fr);gap:20px;align-items:start;margin:20px 0}
.queue,.focus{background:white;border:1px solid #e2e7f5;box-shadow:0 8px 30px #20296c08;border-radius:20px}
.queue{padding:9px;max-height:max(420px,calc(100dvh - 295px));overflow:auto}
.queue button{display:grid;text-align:left;justify-content:stretch;width:100%;border:1px solid transparent;padding:16px 17px;gap:10px;border-radius:13px;overflow-wrap:anywhere}
.queue button[aria-pressed=true]{background:#eff1ff;border-color:#d9dcff;color:#433ace}
.row-title{font-size:16px;font-weight:650}.row-phase{gap:6px;font-size:12px;color:#596d86;font-weight:400}.row-phase.live{color:#006e66}.row-phase svg{width:14px;height:14px}
.focus{padding:28px 32px}
.focus :deep(.pulse){margin:0;padding:0;border:0}
.focus :deep(.pulse h3){font-size:23px;margin:20px 0 8px}
.focus :deep(.pulse-message){font-size:16px;line-height:1.9;max-height:16em}
.focus :deep(.pulse-foot){margin-top:20px;gap:16px}
.focus :deep(.result-open){background:#4e45e5;color:white;padding:11px 18px;border-radius:11px}
.focus :deep(.result-open:hover){background:#352eb3}
.focus :deep(.pulse-steps){margin-top:24px}
.links{font-size:14px;justify-content:space-between;flex-wrap:wrap;padding-top:16px;margin-top:16px;border-top:1px solid #e7ecf6;color:#52627c}
.links b{color:#202c47;margin-right:10px}
@media(max-width:760px){.work-grid{grid-template-columns:1fr}.queue{max-height:224px}.flight,.focus{padding:20px}.trails{opacity:.46}}
</style>
