<script setup lang="ts">
import {computed,ref,toRef,watch} from 'vue'
import {ArrowDown,ArrowRight,Bot,ChevronsUpDown,Crosshair,Expand,Layers,Maximize2,Minimize2,Minus,Plus,Target,UserRound,Waypoints,Workflow} from 'lucide-vue-next'
import {label} from './model'
import {overlayLinks,type Drawing,type Wire} from './layout'
import type {Dependency,Relations} from './relations'
import {useViewport} from './useViewport'

const props=defineProps<{
  data:Relations, drawing:Drawing, selected:number, project:string, links:Dependency[],
  folded:Set<number>, hits:Set<number>|null, vertical:boolean, wide:boolean,
  chosenEdge:string
}>()
const emit=defineEmits<{
  select:[id:number],fold:[id:number],edge:[from:number,to:number],open:[id:number],
  orientation:[],expand:[],wide:[]
}>()
const frame=ref<HTMLElement>()
const hover=ref(0),overEdge=ref('')
const {x,y,width,height,transform,scale,grabbing,zoom,fit,locate,focusBox,wheel,key,start,drag,end,guard,minimap}=
  useViewport(frame,toRef(props,'drawing'),toRef(props,'selected'))
const nodes=computed(()=>props.drawing.boxes.filter(b=>b.id).map(b=>({...b,n:props.data.byId.get(b.id)!})))
const hub=computed(()=>props.drawing.boxes.find(b=>!b.id))
const focused=computed(()=>props.links.some(d=>d.consumer_id===props.selected||d.provider_id===props.selected))
const active=computed(()=>focused.value?props.selected:hover.value||props.selected)
const edgeKey=(w:Wire)=>w.from+'-'+w.to
const reasons=computed(()=>new Map(props.data.edges.map(d=>[d.consumer_id+'-'+d.provider_id,d.reason])))
const extra=computed(()=>overlayLinks(props.drawing,props.links,props.vertical,props.hits?undefined:props.data.byId))
const wires=computed(()=>{
  const chosen=overEdge.value||props.chosenEdge
  return [...props.drawing.wires,...extra.value].map((w,k)=>{
    const dependency=k>=props.drawing.wires.length
    const id=(dependency?'':'tree-')+edgeKey(w)
    const highlighted=chosen?id===chosen:(w.from===active.value||w.to===active.value)
    const blocked=dependency&&props.data.status(w.from,w.to).kind==='blocked'
    const color=blocked?'#b34412':dependency?(w.to===props.selected?'#00887f':'#8054d9'):props.data.byId.get(w.to)!.color
    const reason=reasons.value.get(id)||''
    return {...w,id,highlighted,color,reason,dependency,blocked}
  })
})
const blockedNodes=computed(()=>new Set(props.data.edges.filter(d=>props.data.status(d.consumer_id,d.provider_id).kind==='blocked').map(d=>d.consumer_id)))
const inks=computed(()=>Array.from(new Set(wires.value.map(w=>w.color))))
const related=computed(()=>{
  const ids=new Set<number>([active.value])
  for(const w of wires.value)if(w.highlighted){ids.add(w.from);ids.add(w.to)}
  return ids
})
const showMini=computed(()=>(
  props.drawing.width*scale.value>width.value||props.drawing.height*scale.value>height.value||
  x.value<0||y.value<0||x.value+props.drawing.width*scale.value>width.value||y.value+props.drawing.height*scale.value>height.value
))
const miniSize=computed(()=>{
  const {width:w,height:h}=props.drawing
  const ratio=Math.min((width.value<560?84:130)/Math.max(w,1),44/Math.max(h,1))
  return {width:w*ratio+'px',height:h*ratio+'px'}
})
watch(()=>props.drawing,()=>{hover.value=0;overEdge.value=''})
function onFocus(e:FocusEvent,id:number) {
  if((e.target as HTMLElement).matches(':focus-visible'))focusBox(props.drawing.boxes.find(b=>b.id===id)!)
}
defineExpose({locate,fit})
</script>

<template>
<div class="map-field">
 <div ref="frame" class="map-scene" :class="{grabbing,compact:scale<.93}" tabindex="0" role="region"
      :aria-label="'管理树'+'画布，方向键平移，加减键缩放，0 适应画布，Home 定位选中问题'"
      @wheel.prevent="wheel" @keydown="key" @pointerdown="start" @pointermove="drag"
      @pointerup="end" @pointercancel="end" @lostpointercapture="end" @click.capture="guard">
  <div class="map-stage" :style="{transform,'--unit':Math.min(1.5,Math.max(1,1/scale))+'px'}">
   <svg class="map-wires" :width="drawing.width" :height="drawing.height" >
    <defs>
      <marker v-for="(ink,k) in inks" :id="'map-arrow-'+k" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="12" markerHeight="12" markerUnits="userSpaceOnUse" orient="auto-start-reverse">
        <path d="M0 0L10 5L0 10L2 5Z" :fill="ink"/>
      </marker>
    </defs>
    <g v-for="w in wires" :key="w.id" :class="['wire',{linked:w.highlighted,blocked:w.blocked,dependency:w.dependency}]"
       :tabindex="w.dependency?0:undefined" :role="w.dependency?'button':undefined"
       @keydown.enter.prevent="w.dependency&&emit('edge',w.from,w.to)"
       :data-status="w.dependency?data.status(w.from,w.to).kind:undefined" :data-folded="w.folded"
       :data-consumer="w.dependency?w.from:undefined" :data-provider="w.dependency?w.to:undefined"
       :data-edge="w.dependency?w.id:undefined" :style="{color:w.color}" @click="w.dependency&&emit('edge',w.from,w.to)"
       @pointerenter="w.dependency&&(overEdge=w.id)" @pointerleave="overEdge=''">
      <title v-if="w.dependency">#{{w.from}} 依赖 #{{w.to}} · {{w.reason}}{{w.folded?'（端点在收起的分支内）':''}}</title>
      <path v-if="w.dependency" class="hit-line" :d="w.path"/>
      <path class="trace" :d="w.path" :marker-end="w.from?'url(#map-arrow-'+inks.indexOf(w.color)+')':undefined"/>
    </g>
   </svg>
   <div v-if="hub" class="map-hub" :style="{left:hub.x+'px',top:hub.y+'px',width:hub.width+'px',height:hub.height+'px'}">
    <span><Layers/>项目</span><b :title="project">{{project}}</b>
   </div>
   <div v-for="b in nodes" :key="b.id" class="map-box" :data-issue="b.id"
     :class="{picked:b.id===selected,nearby:related.has(b.id),quiet:(focused||hover||overEdge||chosenEdge)&&!related.has(b.id),contextual:hits&&!hits.has(b.id),root:!b.n.parent}"
     :style="{left:b.x+'px',top:b.y+'px',width:b.width+'px',height:b.height+'px','--branch':b.n.color}"
     @pointerenter="($event.pointerType==='mouse')&&(hover=b.id)" @pointerleave="hover=0">
    <button class="map-node" :data-node="b.id" :aria-pressed="b.id===selected" :title="b.n.title+' · '+b.n.name"
      @focus="onFocus($event,b.id)" @click="emit('select',b.id)" @dblclick="emit('open',b.id)">
      <span class="node-line"><span class="node-id"><Target v-if="!b.n.parent"/><Workflow v-else/>{{!b.n.parent?'目标 ':''}}#{{b.id}}</span>
       <em v-if="blockedNodes.has(b.id)" class="blocked">阻塞</em>
       <em v-else-if="b.n.stage&&!b.n.review" class="delivery" :title="b.n.stage">{{b.n.stage}}</em>
       <em v-else :class="b.n.state">{{b.n.review?'待复核':label(b.n.state)}}</em>
      </span>
      <b>{{b.n.title}}</b>
      <span class="node-line"><span class="node-owner" :class="{agent:b.n.agent}"><Bot v-if="b.n.agent"/><UserRound v-else/>{{b.n.name}}</span>
       <small v-if="b.n.running" class="live">{{b.n.runLabel}}</small>
       <small v-else-if="b.n.incoming.length+b.n.outgoing.length" class="degree"><Waypoints/> {{b.n.incoming.length+b.n.outgoing.length}}</small>
      </span>
    </button>
    <button v-if="!hits&&b.n.children.length" class="fold-node" :class="{down:vertical}" :aria-expanded="!folded.has(b.id)"
       :title="(folded.has(b.id)?'展开':'收起')+' #'+b.id+' 的子问题'" @click="emit('fold',b.id)">
       <template v-if="folded.has(b.id)"><Plus/>{{b.n.children.length}}</template><Minus v-else/>
    </button>
   </div>
  </div>
 </div>
 <div class="map-caption">
   <span class="map-key"></span>上下级
   <span class="map-key dashed"></span>{{width<500?'依赖 →':'需要方 → 提供方'}}
   <span v-if="links.length" class="map-total">{{extra.length}} / {{links.length}} 条</span>
 </div>
 <div class="map-toptools">
   <button @click="emit('orientation')" :title="vertical?'改为横向布局':'改为纵向布局'"><ArrowRight v-if="vertical"/><ArrowDown v-else/></button>
   <button v-if="!hits" @click="emit('expand')" :title="folded.size?'展开全部':'收起到目标'"><ChevronsUpDown/></button>
   <button @click="emit('wide')" :title="wide?'退出大图':'放大画布'"><Minimize2 v-if="wide"/><Maximize2 v-else/></button>
 </div>
 <div class="map-tools">
   <button title="缩小" @click="zoom(scale/1.2)"><Minus/></button>
   <button class="scale" title="恢复 100%" @click="zoom(1)">{{Math.round(scale*100)}}%</button>
   <button title="放大" @click="zoom(scale*1.2)"><Plus/></button>
   <i/>
   <button title="适应画布" @click="fit()"><Expand/></button>
   <button title="定位选中问题" @click="locate()"><Crosshair/></button>
 </div>
 <svg v-if="showMini" class="map-mini" :style="miniSize" :viewBox="'0 0 '+drawing.width+' '+drawing.height" @click="minimap" aria-hidden="true">
   <path v-for="w in wires" :d="w.path" fill="none" stroke="#bec9e3" stroke-width="6"/>
   <rect v-for="b in drawing.boxes" :x="b.x" :y="b.y" :width="b.width" :height="b.height" rx="18" :fill="data.byId.get(b.id)?.color||'#34416e'" :opacity="b.id===selected?1:.35"/>
   <rect :x="-x/scale" :y="-y/scale" :width="width/scale" :height="height/scale" fill="#405dee0c" stroke="#435be0" stroke-width="2" vector-effect="non-scaling-stroke"/>
 </svg>

</div>
</template>
