<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {ArrowDown,ArrowUpRight,BookOpen,Bot,Check,ChevronDown,ChevronRight,ChevronUp,Eye,GitBranch,Network,Plus,Search,Target,Unlink2,UserRound,Waypoints,X} from 'lucide-vue-next'
import RelationCanvas from './RelationCanvas.vue'
import Dependencies from './Dependencies.vue'
import {label} from './model'
import {indexProject,matches,network,pathTo,providerOptions,treeRows,type Relations,type IssueNode} from './relations'
import {drawNetwork,drawTree,type Drawing} from './layout'
import {example} from './example'
import './relations.css'

const props=defineProps<{
 model:Relations,project:string,id:number,me:number,net:boolean,sample:number,canCreate:boolean
}>()
const emit=defineEmits<{
 navigate:[id:number,net:boolean,sample:number],open:[id:number,tab?:number],
 action:[name:string,params?:Record<string,number>]
}>()
const demoData=indexProject(example)
const demo=computed(()=>!!props.sample)
const data=computed(()=>demo.value?demoData:props.model)
const focus=computed(()=>data.value.byId.get(props.sample||props.id)||data.value.ordered[0])
const selected=computed(()=>focus.value?.id||0)
const projectName=computed(()=>demo.value?example.project.name:props.project)
const term=ref(''),state=ref(''),mine=ref(false),direct=ref(false)
const folded=ref(new Set<number>())
const vertical=ref(window.matchMedia('(max-width:650px)').matches)
const wide=ref(false),details=ref(false),searching=ref(false),overlay=ref(false)
const edgeKey=ref('')
const canvas=ref<InstanceType<typeof RelationCanvas>>()
const searchBox=ref<HTMLElement>(),panel=ref<HTMLElement>()
const rows=computed(()=>treeRows(data.value,folded.value,term.value,state.value,mine.value&&!demo.value?props.me:0))
const net=computed(()=>network(data.value,selected.value,direct.value))
const shown=computed(()=>props.net?net.value.rows:rows.value.rows)
const hits=computed(()=>props.net?null:rows.value.hits)
const trail=computed(()=>pathTo(data.value,selected.value))
const visible=computed(()=>shown.value.some(n=>n.id===selected.value))
const editable=computed(()=>!demo.value&&focus.value?.owner===props.me&&['active','resolved'].includes(focus.value.state))
const activeEdge=computed(()=>edgeKey.value?net.value.edges.find(d=>d.consumer_id+'-'+d.provider_id===edgeKey.value):undefined)
const options=computed(()=>props.net?data.value.ordered.filter(n=>matches(n,term.value)):rows.value.rows.filter(n=>!hits.value||hits.value.has(n.id)))
const connected=computed(()=>data.value.ordered.filter(n=>n.incoming.length+n.outgoing.length))
const providers=computed(()=>editable.value?providerOptions(data.value,focus.value):[])
// Keep the current viewport across the periodic state refresh and only run
// layout again if the visible topology changes.
const shape=computed(()=>JSON.stringify([
 props.net,vertical.value,props.sample>0,shown.value.map(n=>[n.id,n.parent]),
 props.net?net.value.edges.map(d=>[d.consumer_id,d.provider_id]):[]
]))
const drawing=computed<Drawing & {key:string}>(previous=>{
 const key=shape.value
 if(previous?.key===key)return previous
 const graph=props.net?drawNetwork(net.value.rows,net.value.edges,vertical.value):drawTree(shown.value,vertical.value)
 return {key,...graph}
})
function route(id:number,netMode=props.net) {
 emit('navigate',demo.value?props.id:id,netMode,demo.value?id:0)
}
function clearFilters(){
 term.value='';state.value='';mine.value=false;searching.value=false
}
function reveal(id:number) {
 for(const parent of pathTo(data.value,id).slice(0,-1))folded.value.delete(parent.id)
}
function select(id:number,center=false) {
 edgeKey.value=''
 searching.value=false
 if(props.net)term.value=''
 else if(!shown.value.some(n=>n.id===id))clearFilters()
 reveal(id)
 route(id)
 if(id===selected.value&&center)canvas.value?.locate()
 if(id===selected.value&&!center)details.value=true
}
function pick(n:IssueNode) {
 clearFilters()
 select(n.id,true)
 searchBox.value?.querySelector('input')?.blur()
}
function toggleFold(id:number) {
 if(folded.value.has(id))folded.value.delete(id)
 else {
   if(id!==selected.value&&trail.value.some(n=>n.id===id))route(id)
   folded.value.add(id)
 }
}
function expand() {
 if(folded.value.size)folded.value.clear()
 else {
   if(focus.value)route(focus.value.root)
   folded.value=new Set(data.value.roots.filter(id=>data.value.byId.get(id)?.children.length))
 }
}
function inspect(from:number,to:number){
 edgeKey.value=from+'-'+to;details.value=true;wide.value=false
 panel.value?.scrollTo(0,0)
}
function toggleOverlay(){
 overlay.value=!overlay.value
 edgeKey.value=''
 if(overlay.value&&focus.value){
   clearFilters()
   for(const d of focus.value.incoming)reveal(d.consumer_id)
   for(const d of focus.value.outgoing)reveal(d.provider_id)
 }
}
function switchMode(netMode:boolean){
 if(props.net===netMode)return
 clearFilters()
 reveal(selected.value)
 route(selected.value,netMode)
}
function switchDemo(){
 emit('navigate',props.id,props.net,demo.value?0:3)
}
function open(id:number,tab=0) {
 if(demo.value)details.value=true
 else emit('open',id,tab)
}
function escape(){
 if(searching.value)searching.value=false
 else if(edgeKey.value)edgeKey.value=''
 else if(wide.value)wide.value=false
 else details.value=false
}
watch([demo,()=>props.net],()=>{
 clearFilters()
 edgeKey.value='';details.value=false
 if(!props.net)reveal(selected.value)
})
watch(demo,()=>{folded.value.clear();direct.value=false;overlay.value=false})
watch(()=>data.value.edges.length,n=>{if(!n)overlay.value=false})
watch(selected,id=>{
 edgeKey.value=''
 reveal(id)
 if(!props.net&&!visible.value)clearFilters()
 panel.value?.scrollTo(0,0)
})
function blurSearch() {
 nextTick(()=>{if(!searchBox.value?.contains(document.activeElement))searching.value=false})
}
</script>

<template>
<div class="relations" :class="{wideMap:wide,demo}" @keydown.esc="escape">
 <div class="map-toolbar">
  <div class="map-switch">
   <button :aria-pressed="!props.net" @click="switchMode(false)"><Network/>管理树</button>
   <button :aria-pressed="props.net" @click="switchMode(true)"><Waypoints/>依赖网</button>
  </div>
  <button v-if="demo" class="demo-back" @click="switchDemo"><Eye/>只读示例 · 返回项目</button>
  <div class="map-filters">
   <div class="map-search" ref="searchBox" @focusout="blurSearch">
    <Search/><input v-model.trim="term" placeholder="搜索问题、编号或负责人" aria-label="搜索图中问题"
      @focus="searching=true" @click="searching=true" @input="searching=true" @keydown.enter.prevent="options.length&&pick(options[0])">
    <button v-if="term" title="清空搜索" @click="term='';searching=false"><X/></button>
    <div v-if="searching" class="map-options">
     <small v-if="options.length">{{options.length}} 个问题</small><small v-else>没有找到匹配的问题</small>
     <button v-for="n in options" :key="n.id" @click="pick(n)">
      <b>#{{n.id}} · {{n.title}}</b><small>{{n.name}} · {{label(n.state)}} · {{n.incoming.length+n.outgoing.length}} 条依赖</small>
     </button>
    </div>
   </div>
   <template v-if="!props.net">
    <select aria-label="按状态筛选" v-model="state">
     <option value="">全部状态</option><option v-for="k in ['active','paused','resolved','terminated']" :value="k">{{label(k)}}</option>
    </select>
    <button v-if="!demo" class="map-check" :aria-pressed="mine" @click="mine=!mine"><Check v-if="mine"/><UserRound v-else/>我负责的</button>
   </template>
   <button v-else class="map-check" :aria-pressed="direct" @click="direct=!direct"><Check v-if="direct"/><GitBranch v-else/>只看直接依赖</button>
  </div>
  <div class="spacer"/>
  <button v-if="!demo" class="demo-toggle" @click="switchDemo"><Eye/>查看示例</button>
  <button v-if="!demo&&canCreate&&!props.net" class="primary map-create" @click="emit('action','goal')"><Plus/>新建目标</button>
  <button v-if="props.net&&editable" class="primary map-create" @click="emit('action','depend')"><Plus/>建立依赖</button>
 </div>
 <div class="map-content">
  <RelationCanvas v-if="shown.length" ref="canvas" :data="data" :drawing="drawing" :selected="selected"
    :wide="wide" :project="projectName" :net="props.net" :folded="folded" :hits="hits" :vertical="vertical"
    :chosen-edge="activeEdge?edgeKey:''" :overlay="overlay" @overlay="toggleOverlay" @select="select" @fold="toggleFold" @expand="expand"
    @edge="inspect" @open="open" @orientation="vertical=!vertical" @wide="wide=!wide"/>
  <div v-else class="map-empty">
    <Network/><h2>{{data.ordered.length?'没有匹配的问题':'还没有目标'}}</h2>
    <button v-if="data.ordered.length" @click="clearFilters">清除筛选</button>
    <button v-else-if="canCreate" class="primary" @click="emit('action','goal')">新建目标</button>
  </div>
  <section v-if="focus" class="map-inspector" :class="{details}" ref="panel">
   <button class="panel-handle" :aria-expanded="details" @click="details=!details">
     <span>{{activeEdge?'依赖原因':'#'+selected+' · '+focus.title}}</span>
     <ChevronUp v-if="!details"/><ChevronDown v-else/>
   </button>
   <template v-if="activeEdge">
    <div class="panel-head">依赖详情<button class="icon" title="关闭依赖详情" @click="edgeKey=''"><X/></button></div>
    <div class="edge-detail">
     <template v-for="(id,k) in [activeEdge.consumer_id,activeEdge.provider_id]">
      <div v-if="k" class="edge-between"><ArrowDown/>{{activeEdge.reason}}</div>
      <button @click="select(id)">
       <small>{{k?'成果提供方':'依赖方'}} · #{{id}}</small>
       <b>{{data.byId.get(id)?.title}}<ChevronRight/></b>
       <small>{{data.byId.get(id)?.name}} · {{label(data.byId.get(id)!.state)}}</small>
      </button>
     </template>
    </div>
    <p class="sub">依赖只记录工作上的影响，不改变双方的管理权限。</p>
    <button v-if="!demo" @click="open(activeEdge.provider_id,1)"><BookOpen/>查看提供方认知</button>
    <button class="link" v-if="editable&&selected===activeEdge.consumer_id" @click="emit('action','unlink',{provider:activeEdge.provider_id})"><Unlink2/>解除依赖</button>
   </template>
   <template v-else-if="visible">
    <div class="panel-head"><span :style="{color:focus.color}"><Target/>{{focus.parent?'问题':'目标'}} #{{selected}}</span><em :class="focus.state">{{label(focus.state)}}</em></div>
    <div v-if="trail.length>1" class="map-trail"><button v-for="n in trail.slice(0,-1)" @click="select(n.id)">{{n.title}}<ChevronRight/></button></div>
    <h2>{{focus.title}}</h2>
    <div class="map-owner"><span :class="{agent:focus.agent}"><Bot v-if="focus.agent"/><UserRound v-else/></span>
     <div><small>负责人</small><b>{{focus.name}}</b></div><em class="live" v-if="focus.running">运行中</em>
    </div>
    <div class="panel-cta" v-if="!demo">
     <button class="primary" @click="open(selected)">进入工作页<ArrowUpRight/></button>
     <button v-if="editable&&!props.net" @click="emit('action','child')"><Plus/>子问题</button>
     <button v-else @click="open(selected,1)"><BookOpen/>认知</button>
    </div>
    <template v-if="!props.net">
     <Dependencies v-if="overlay" :model="data" :node="focus" :editable="editable" @select="select" @unlink="emit('action','unlink',{provider:$event})"/>
     <details class="panel-section" v-if="focus.criteria"><summary>解决标准</summary><p>{{focus.criteria}}</p></details>
     <div class="panel-section" v-if="focus.children.length">
      <h3>直接子问题 <small>{{focus.children.length}}</small></h3>
      <button class="neighbor" v-for="id in focus.children" @click="select(id)"><span>{{data.byId.get(id)?.title}}</span><em :class="data.byId.get(id)?.state">{{label(data.byId.get(id)!.state)}}</em><ChevronRight/></button>
     </div>
     <button class="swap-view" @click="switchMode(true)"><Waypoints/>查看依赖网 <small>{{focus.incoming.length+focus.outgoing.length}} 条</small><ChevronRight/></button>
    </template>
    <template v-else>
     <Dependencies v-if="net.edges.length" :model="data" :node="focus" :editable="editable" @select="select" @unlink="emit('action','unlink',{provider:$event})"/>
     <div v-if="!net.edges.length" class="network-tip">
      <h3>还没有依赖关系</h3>
      <p class="sub">如果这个问题的工作受到其他问题影响，可以建立依赖。关系可以跨目标。</p>
      <div v-if="providers.length" class="provider-list">
       <b>选择成果提供方</b>
       <button v-for="n in providers.slice(0,4)" :key="n.id" @click="emit('action','depend',{provider:n.id})">
        <span><Target/>#{{n.id}} · {{n.title}}</span><Plus/>
        <small>{{n.name}} · {{label(n.state)}}{{n.root!==focus.root?' · 跨目标':''}}</small>
       </button>
       <button class="link" v-if="providers.length>4" @click="emit('action','depend')">更多问题</button>
      </div>
      <template v-if="connected.length">
       <b>项目中有依赖的问题</b>
       <button class="neighbor" v-for="n in connected" @click="select(n.id)">{{n.title}}<ChevronRight/></button>
      </template>
     </div>
     <button class="swap-view" @click="switchMode(false)"><Network/>在管理树中定位<ChevronRight/></button>
    </template>
   </template>
   <template v-else>
     <h3>匹配的问题 <small>{{options.length}}</small></h3>
     <button v-for="n in options" class="neighbor" @click="select(n.id)">#{{n.id}} · {{n.title}}<ChevronRight/></button>
     <button class="link" @click="clearFilters">清除筛选</button>
   </template>
  </section>
 </div>
</div>
</template>
