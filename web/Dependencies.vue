<script setup lang="ts">
import {ArrowDownLeft,ArrowUpRight,ChevronRight,Unlink2} from 'lucide-vue-next'
import type {Relations,IssueNode} from './relations'
import {label} from './model'
defineProps<{model:Relations,node:IssueNode,editable:boolean,visible?:Set<number>}>()
defineEmits<{select:[id:number],unlink:[id:number]}>()
</script>

<template>
<div class="dep-groups">
 <section v-for="dir in (['outgoing','incoming'] as const)" :key="dir" :class="dir">
  <h4><ArrowUpRight v-if="dir==='outgoing'"/><ArrowDownLeft v-else/>{{dir==='outgoing'?'我依赖的':'依赖我的'}}<small>{{node[dir].length}}</small></h4>
  <p v-if="!node[dir].length" class="sub">{{dir==='outgoing'?'暂未依赖其他问题':'暂时没有问题依赖我'}}</p>
  <div v-for="d in node[dir]" :key="d.consumer_id+'-'+d.provider_id" class="dep-item"
    :data-consumer="d.consumer_id" :data-provider="d.provider_id"
    :data-status="model.status(d.consumer_id,d.provider_id).kind">
   <template v-for="n in [model.byId.get(dir==='outgoing'?d.provider_id:d.consumer_id)!]" :key="n.id">
    <button @click="$emit('select',n.id)">
      <span><b>#{{n.id}}　{{n.title}}</b><ChevronRight/></span>
      <span class="dep-reason">{{d.reason}}</span>
      <span v-for="status in [model.status(d.consumer_id,d.provider_id)]" class="dep-status">
        <strong>{{status.label}}</strong> · {{status.next}}
        <span v-if="status.reason">#{{d.consumer_id}} 等待 #{{d.provider_id}} · {{status.reason}}</span>
      </span>
      <small v-if="visible&&!visible.has(n.id)">图中已隐藏 · 展开定位</small>
      <small>{{n.name}} · {{n.review?'待复核':label(n.state)}}<template v-if="n.root!==node.root"> · 跨目标</template></small>
    </button>
    <slot v-if="editable&&dir==='outgoing'" name="progress" :edge="d"/>
    <button v-if="editable&&dir==='outgoing'" class="unlink" :aria-label="'解除对 #'+n.id+' 的依赖'" @click="$emit('unlink',n.id)"><Unlink2/>解除</button>
   </template>
  </div>
 </section>
</div>
</template>

<style>
.dep-groups{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,259px),1fr));gap:16px;margin:16px 0}
.dep-groups section{min-width:0;--dir:#7750b8}
.dep-groups .incoming{--dir:#007c75}
.dep-groups h4{display:flex;align-items:center;justify-content:flex-start;padding:0;gap:6px;margin:0 0 9px;color:var(--dir);font-size:14px}
.dep-groups h4 small{color:inherit;background:color-mix(in srgb,var(--dir) 8%,white);padding:0 7px;border-radius:6px}
.dep-status{display:block;font-size:13px;line-height:1.6;font-weight:400;color:#495772;margin:5px 0}
.dep-status span{display:block}
.dep-item[data-status=blocked] .dep-status{padding:8px;color:#933909;background:#fff2e3;border-radius:6px}
.dep-item{position:relative;margin:6px 0}
.dep-item button:first-child{width:100%;display:block;text-align:left;white-space:normal;padding:11px 12px;overflow-wrap:anywhere;border-color:var(--line)}
.dep-item button:first-child:hover{border-color:var(--dir);color:var(--dir)}
.dep-item button:first-child>span:first-child{display:flex;justify-content:space-between;align-items:center;gap:5px}
.dep-reason{display:block;font-weight:400;font-size:13px;color:#465774;margin:4px 0;white-space:pre-line}
.dep-item small{display:block;font-size:12px}
.dep-item:has(.unlink) small{padding-right:54px}
.dep-item .unlink{position:absolute;bottom:5px;right:4px;padding:5px 8px;font-size:12px;color:#697694;background:white;border:0}
.dep-item .unlink:hover{color:#ab323a;background:#fff2f3}
.dep-item .unlink svg{width:13px;height:13px}
.dep-groups .sub{margin:0}
</style>
