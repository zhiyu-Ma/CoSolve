<script setup lang="ts">
import {computed,ref} from 'vue'
import type {Item} from './model'
import {myWork,phase} from './progress'
import RunPulse from './RunPulse.vue'
const props=defineProps<{state:Item}>()
const emit=defineEmits<{open:[id:number],result:[id:number]}>()
const work=computed(()=>myWork(props.state))
const pick=ref(0)
const chosen=computed(()=>work.value.find(w=>w.issue.id===pick.value)||work.value[0])
const active=computed(()=>work.value.filter(w=>!w.run.ended_at))
</script>
<template>
<section class="my-work" v-if="chosen" aria-label="我的委派">
 <div class="work-head"><b>我的委派</b><small>{{active.length?active.length+' 项未结束':'最近完成的工作'}}</small>
  <select v-if="work.length>1" aria-label="切换委派" :value="chosen.issue.id" @change="pick=Number(($event.target as HTMLSelectElement).value)">
   <option v-for="w in work" :value="w.issue.id">{{phase(w.run)}} · {{w.issue.title}}</option>
  </select>
 </div>
 <RunPulse home :state="state" :issue="chosen.issue" :key="chosen.issue.id" @open="emit('open',$event)" @result="emit('result',$event)"/>
</section>
</template>
<style scoped>
.my-work{margin-top:24px;border-top:1px solid #e3e9f2;padding-top:18px}.work-head{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.work-head b{color:#22334a;font-size:17px}.work-head small{font-size:13px;color:#64738a}
.work-head select{min-width:0;margin:0 0 0 auto;width:auto;max-width:min(100%,360px);padding:7px 10px;font-size:14px}
</style>
