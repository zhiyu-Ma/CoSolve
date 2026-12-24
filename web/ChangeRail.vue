<script setup lang="ts">
import {computed} from 'vue'
import {ChevronLeft,ChevronRight,History,Search} from 'lucide-vue-next'
import type {Change} from './reading'
import type {Relations} from './relations'
import {dt} from './model'

const p=defineProps<{items:Change[],cursor:number,model:Relations,scope:number,selected:number}>()
const emit=defineEmits<{pick:[point:Change],scope:[id:number],evidence:[]}>()
const at=computed(()=>p.items.findIndex(c=>c.id===p.cursor))
const index=computed(()=>at.value<0?p.items.length-1:at.value)
const recent=computed(()=>p.items.length-1-index.value)
const windowed=computed(()=>{
 const start=Math.max(0,Math.min(index.value-2,p.items.length-5))
 return p.items.slice(start,start+5)
})
function pick(i:number){
 if(p.items[i])emit('pick',p.items[i])
}
function stamp(time:number){
 const d=new Date(time*1000)
 return (d.getMonth()+1)+'月'+d.getDate()+'日 '+d.toTimeString().slice(0,5)
}
function caption(point:Change){
 // A past blocking reason is only meaningful alongside its historical context.
 if(point.label==='报告阻塞')return modelTitle(point)
 return point.text||modelTitle(point)
}
function modelTitle(point:Change){return p.model.byId.get(point.issue)?.title}
</script>

<template>
<section class="change-rail" aria-label="项目变化时间轴">
 <div class="controls">
  <b><History/>变化</b>
  <div class="switch">
   <button :aria-pressed="!scope" @click="emit('scope',0)">全项目</button>
   <button :aria-pressed="!!scope" :disabled="!selected" @click="emit('scope',selected)">当前任务</button>
  </div>
  <small v-if="items.length">{{index+1}} / {{items.length}}</small>
  <span class="spacer"/>
  <button v-if="items.length" class="link latest" @click="pick(items.length-1)">{{recent?'回到最新':'最新变化'}}</button>
  <button class="link evidence" @click="emit('evidence')"><Search/>查找依据</button>
 </div>
 <div v-if="items.length" class="track">
  <button class="step" aria-label="上一条变化" :disabled="index<1" @click="pick(index-1)"><ChevronLeft/></button>
  <div class="points">
   <button v-for="point of windowed" :key="point.id" :class="['point',point.tone,{current:point.id===cursor,rest:index>=0&&point.id!==items[index].id}]"
     :data-event="point.id" :title="[dt(point.time),point.label,modelTitle(point),point.context].filter(Boolean).join(' · ')"
     :aria-pressed="point.id===cursor" @click="emit('pick',point)">
    <span><i/>{{stamp(point.time)}}<strong>{{point.label==='报告阻塞'?'曾报阻塞':point.label}}</strong></span>
    <b><small v-if="!scope">#{{point.issue}}</small>{{caption(point)}}</b>
   </button>
  </div>
  <button class="step" aria-label="下一条变化" :disabled="!recent" @click="pick(index+1)"><ChevronRight/></button>
 </div>
 <input v-if="items.length>1" aria-label="按时间浏览变化" type="range" min="0" :max="items.length-1" :value="index" :style="{'--progress':index*100/(items.length-1)+'%'}"
  :aria-valuetext="dt(items[index].time)+' '+items[index].label" @input="pick(Number(($event.target as HTMLInputElement).value))"/>
 <small v-if="!items.length" class="empty-line">暂无可展示的变化</small>
</section>
</template>

<style scoped>
.change-rail{border-top:1px solid var(--line);padding:9px 18px 5px;background:#fff;flex:none}
.controls,.controls>b,.switch,.track,.points,.point span{display:flex;align-items:center}
.controls{gap:14px}
.controls>b{gap:7px;font-size:14px}
.controls>b svg{color:var(--blue)}
.controls small{font-size:12px;font-variant-numeric:tabular-nums}
.switch{background:#f2f5fa;border-radius:8px;padding:2px}
.switch button{font-size:12px;background:transparent;color:#60708d;padding:3px 10px;border:0;border-radius:6px}
.switch button[aria-pressed=true]{background:white;color:#3349bf;box-shadow:0 1px 4px #2433571f}
.evidence{color:#50627f}
.track{gap:10px;margin-top:6px}
.step{padding:7px 4px;border:0;background:#f3f6fb;color:#455887}
button:disabled{cursor:default;opacity:.46}
.points{gap:6px;flex:1;min-width:0}
.point{--tone:#5267df;display:block;flex:1;min-width:0;max-width:360px;padding:5px 10px;text-align:left;border:1px solid transparent;border-radius:9px}
.point.done{--tone:#008273}
.point.attention{--tone:#b85311}
.point span{gap:7px;font-weight:400;color:#687897;font-size:12px}
.point i{width:8px;height:8px;border-radius:50%;background:var(--tone);flex:none}
.point strong{color:var(--tone);font-weight:600}
.point b{font-size:13px;font-weight:550;display:block;margin-top:2px}
.point b small{font-size:12px;margin-right:6px;color:#647492}
.point span,.point b{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.point:hover,.point.current{background:#f0f4ff;border-color:#ced8fc}
.point.current{box-shadow:inset 3px 0 var(--tone)}
input[type=range]{display:block;appearance:none;accent-color:#5368da;cursor:pointer;background:transparent;border:none;height:17px;padding:0;margin:1px 36px;width:calc(100% - 72px)}
input[type=range]::-webkit-slider-runnable-track{height:3px;border-radius:6px;background:linear-gradient(to right,#a2aeed var(--progress),#e4e9f5 var(--progress))}
input[type=range]::-webkit-slider-thumb{appearance:none;border:2px solid #fff;box-shadow:0 0 0 1px #6476dd;width:12px;height:12px;margin-top:-4.5px;border-radius:50%;background:var(--blue)}
.empty-line{display:block;padding:4px 0 8px}
@media(max-width:1120px){.point.rest{display:none}.point{max-width:none}.controls{gap:7px}}
@media(max-width:700px){.change-rail{padding:6px 10px}.controls small,.latest,.controls>b svg{display:none}.controls{gap:4px}.switch button{padding:3px 5px}.track{margin-top:1px}.point{padding:2px 6px}}
</style>
