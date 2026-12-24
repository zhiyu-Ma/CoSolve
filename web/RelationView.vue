<script setup lang="ts">
import {computed,nextTick,ref,watch} from 'vue'
import {ArrowDown,ArrowUpRight,BookOpen,Bot,Check,ChevronDown,ChevronRight,ChevronUp,Eye,Network,Plus,Search,Target,Unlink2,UserRound,Waypoints,X} from 'lucide-vue-next'
import RelationCanvas from './RelationCanvas.vue'
import ChangeRail from './ChangeRail.vue'
import {timeline,type Change} from './reading'
import Dependencies from './Dependencies.vue'
import RunPulse from './RunPulse.vue'
import type {Item} from './model'
import {label,dt} from './model'
import {indexProject,pathTo,progressAction,type Dependency,providerOptions,treeRows,type Relations,type IssueNode} from './relations'
import {drawTree,type Drawing} from './layout'
import {example} from './example'
import './relations.css'

const props=defineProps<{
 model:Relations,project:string,id:number,me:number,net:boolean,sample:number,canCreate:boolean,stateData:Item,anchor:number
}>()
const emit=defineEmits<{
 evidence:[],
 source:[point:Change],
 navigate:[id:number,net:boolean,sample:number],open:[id:number,tab?:number],
 action:[name:string,params?:Record<string,number>]
}>()
const demoData=indexProject(example)
const demo=computed(()=>!!props.sample)
const data=computed(()=>demo.value?demoData:props.model)
const focus=computed(()=>data.value.byId.get(props.sample||props.id)||data.value.ordered[0])
const selected=computed(()=>focus.value?.id||0)
const waits=computed(()=>demo.value?[]:(props.stateData.waits||[]).filter((w:Item)=>w.receiver_id===selected.value))
const waitKind:Item={resolved:'解决',git:'交付',check:'复验'}
const cursor=ref(props.anchor),scope=ref(0)
watch(()=>props.anchor,id=>{cursor.value=id})
const history=computed(()=>demo.value?[]:timeline(props.stateData))
const points=computed(()=>scope.value?history.value.filter(p=>p.issue===scope.value):history.value)
const point=computed(()=>cursor.value?points.value.find(p=>p.id===cursor.value&&p.issue===selected.value):undefined)
function changeScope(id:number){
 scope.value=id
 cursor.value=0
}
function jump(p:Change){
 if(!data.value.byId.has(p.issue))return
 clearFilters()
 reveal(p.issue)
 edgeKey.value=''
 wide.value=false
 details.value=true
 cursor.value=p.id
 panel.value?.scrollTo(0,0)
 if(selected.value!==p.issue)route(p.issue)
 else nextTick(()=>canvas.value?.locate(false,false))
}
const projectName=computed(()=>demo.value?example.project.name:props.project)
const term=ref(''),state=ref(''),mine=ref(false)
const folded=ref(new Set<number>())
const vertical=ref(window.matchMedia('(max-width:650px)').matches)
const wide=ref(false),details=ref(false),searching=ref(false)
const edgeKey=ref('')
const canvas=ref<InstanceType<typeof RelationCanvas>>()
const searchBox=ref<HTMLElement>(),panel=ref<HTMLElement>()
const rows=computed(()=>treeRows(data.value,folded.value,term.value,state.value,mine.value&&!demo.value?props.me:0))
const shown=computed(()=>rows.value.rows)
const hits=computed(()=>rows.value.hits)
const links=computed(()=>props.net?data.value.edges:focus.value?[...focus.value.outgoing,...focus.value.incoming]:[])
const visibleIds=computed(()=>new Set(shown.value.map(n=>n.id)))
const trail=computed(()=>pathTo(data.value,selected.value))
const visible=computed(()=>shown.value.some(n=>n.id===selected.value))
const editable=computed(()=>!demo.value&&focus.value?.owner===props.me&&['active','resolved'].includes(focus.value.state))
const activeEdge=computed(()=>edgeKey.value?links.value.find(d=>d.consumer_id+'-'+d.provider_id===edgeKey.value):undefined)
function actionFor(edge:Dependency){
 return demo.value?'':progressAction(data.value,props.me,edge.consumer_id,edge.provider_id)
}
function report(edge:Dependency){
 const action=actionFor(edge)
 if(action)emit('action',action,{issue:edge.consumer_id,provider:edge.provider_id})
}
const assessment=computed(()=>activeEdge.value&&data.value.status(activeEdge.value.consumer_id,activeEdge.value.provider_id))
const options=computed(()=>rows.value.rows.filter(n=>!hits.value||hits.value.has(n.id)))
const connected=computed(()=>data.value.ordered.filter(n=>n.incoming.length+n.outgoing.length))
const providers=computed(()=>editable.value?providerOptions(data.value,focus.value):[])
// Keep the current viewport across the periodic state refresh and only run
// layout again if the visible topology changes.
const shape=computed(()=>JSON.stringify([
 vertical.value,props.sample>0,shown.value.map(n=>[n.id,n.parent])
]))
const drawing=computed<Drawing & {key:string}>(previous=>{
 const key=shape.value
 if(previous?.key===key)return previous
 const graph=drawTree(shown.value,vertical.value)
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
 cursor.value=0
 edgeKey.value=''
 searching.value=false
 if(!shown.value.some(n=>n.id===id))clearFilters()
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
 cursor.value=0
 edgeKey.value=from+'-'+to;details.value=true;wide.value=false
 panel.value?.scrollTo(0,0)
}
function revealLinks(){
 for(const d of links.value){
   reveal(d.consumer_id)
   reveal(d.provider_id)
 }
}
function toggleAll(){
 clearFilters()
 route(selected.value,!props.net)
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
 else if(cursor.value)cursor.value=0
 else if(wide.value)wide.value=false
 else details.value=false
}
watch(demo,()=>{clearFilters();folded.value.clear();details.value=false;changeScope(0)})
watch(selected,id=>{
 if(scope.value)scope.value=id
 if(!point.value)cursor.value=0
})
watch([selected,()=>props.net,demo],([id])=>{
 edgeKey.value=''
 reveal(id)
 if(!visible.value)clearFilters()
 revealLinks()
 panel.value?.scrollTo(0,0)
})
watch(()=>links.value.map(d=>d.consumer_id+'-'+d.provider_id).join(','),()=>{
 if(!activeEdge.value)edgeKey.value=''
 revealLinks()
})
function blurSearch() {
 nextTick(()=>{if(!searchBox.value?.contains(document.activeElement))searching.value=false})
}
</script>

<template>
<div class="relations" :class="{wideMap:wide,demo}" @keydown.esc="escape">
 <div class="map-toolbar">
  <button class="map-check" :aria-pressed="props.net" @click="toggleAll"><Waypoints/>全部依赖</button>
  <button v-if="demo" class="demo-back" @click="switchDemo"><Eye/>只读示例 · 返回项目</button>
  <div class="map-filters">
   <div class="map-search" ref="searchBox" @focusout="blurSearch">
    <Search/><input v-model.trim="term" placeholder="搜索问题、编号或负责人" aria-label="搜索图中问题"
      @focus="searching=true" @click="searching=true" @input="searching=true" @keydown.enter.prevent="options.length&&pick(options[0])">
    <button v-if="term" title="清空搜索" @click="term='';searching=false"><X/></button>
    <div v-if="searching" class="map-options">
     <small v-if="options.length">{{options.length}} 个问题</small><small v-else>没有找到匹配的问题</small>
     <button v-for="n in options" :key="n.id" @click="pick(n)">
      <b>#{{n.id}} · {{n.title}}</b><small>{{n.name}} · {{n.review?'待复核':label(n.state)}} · {{n.incoming.length+n.outgoing.length}} 条依赖</small>
     </button>
    </div>
   </div>
    <select aria-label="按状态筛选" v-model="state">
     <option value="">全部状态</option><option v-for="k in ['active','paused','resolved','terminated']" :value="k">{{label(k)}}</option>
    </select>
    <button v-if="!demo" class="map-check" :aria-pressed="mine" @click="mine=!mine"><Check v-if="mine"/><UserRound v-else/>我负责的</button>
  </div>
  <div class="spacer"/>
  <button v-if="!demo" class="demo-toggle" @click="switchDemo"><Eye/>查看示例</button>
  <button v-if="!demo&&canCreate" class="primary map-create" @click="emit('action','goal')"><Plus/>新建目标</button>
  <button v-if="editable" class="map-create" @click="emit('action','depend')"><Plus/>建立依赖</button>
 </div>
 <div class="map-content">
  <RelationCanvas v-if="shown.length" ref="canvas" :data="data" :drawing="drawing" :selected="selected"
    :wide="wide" :project="projectName" :links="links" :folded="folded" :hits="hits" :vertical="vertical"
    :chosen-edge="activeEdge?edgeKey:''" @select="select" @fold="toggleFold" @expand="expand"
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
    <p v-if="assessment" :class="assessment.kind">{{assessment.label}} · {{assessment.reason}} {{assessment.next}}</p>
    <p class="sub">依赖只记录工作上的影响，不改变双方的管理权限。</p>
    <button v-if="actionFor(activeEdge)" class="progress-action" @click="report(activeEdge)">{{actionFor(activeEdge)}}</button>
    <button v-if="!demo" @click="open(activeEdge.provider_id,1)"><BookOpen/>查看对方依据</button>
    <button class="link" v-if="editable&&selected===activeEdge.consumer_id" @click="emit('action','unlink',{provider:activeEdge.provider_id})"><Unlink2/>解除依赖</button>
   </template>
   <template v-else-if="visible">
    <section v-if="point" class="past-change" :class="point.tone" aria-live="polite">
     <div class="line"><b>{{point.label}}</b><span class="spacer"/><button class="link" @click="cursor=0">回到当前<X/></button></div>
     <small>{{dt(point.time)}} · 当时记录</small>
     <p v-if="point.before" class="previous"><b>此前</b>{{point.before}}</p>
     <p v-if="point.text"><b v-if="point.before">当时</b>{{point.text}}</p>
     <p v-if="point.context" class="conditions">{{point.context}}</p>
     <small v-if="point.provider">当时等待「{{data.byId.get(point.provider)?.title}}」</small>
     <button class="link source" @click="emit('source',point)">查看原始依据<ArrowUpRight/></button>
     <small>图中的分工和阻塞反映当前状态。</small>
    </section>
    <div class="panel-head"><span :style="{color:focus.color}"><Target/>{{focus.parent?'问题':'目标'}} #{{selected}}</span><em :class="focus.state">{{focus.review?'待复核':focus.stage?'已交接':label(focus.state)}}</em></div>
    <div v-if="trail.length>1" class="map-trail"><button v-for="n in trail.slice(0,-1)" @click="select(n.id)">{{n.title}}<ChevronRight/></button></div>
    <h2>{{focus.title}}</h2>
    <p v-if="focus.stage" class="delivery-note">{{focus.stage}}</p>
    <section v-for="wait in waits" :key="wait.subscription" class="delivery-note">
     <b>{{wait.status==='blocked'?'等待异常':wait.ready?'可继续':'等待'+waitKind[wait.kind]}}</b>
     <div v-for="item in wait.items" :key="item.provider">#{{item.provider}} · {{item.ready?'已满足':item.status==='blocked'?'需跟进':'等待中'}} {{item.reason||''}}</div>
    </section>
    <RunPulse compact v-if="!demo&&focus.running" :key="selected" :state="stateData" :issue="stateData.issues.find((n:Item)=>n.id===selected)"/>
    <div class="map-owner"><span :class="{agent:focus.agent}"><Bot v-if="focus.agent"/><UserRound v-else/></span>
     <div><small>负责人</small><b>{{focus.name}}</b></div><em class="live" v-if="focus.running">{{focus.runLabel}}</em>
    </div>
    <div class="panel-cta" v-if="!demo">
     <button class="primary" @click="open(selected)">进入工作页<ArrowUpRight/></button>
     <button v-if="editable" @click="emit('action','child')"><Plus/>子问题</button>
     <button v-else @click="open(selected,1)"><BookOpen/>查看依据</button>
    </div>
    <Dependencies v-if="focus.incoming.length+focus.outgoing.length" :model="data" :node="focus" :editable="editable" :visible="visibleIds" @select="select" @unlink="emit('action','unlink',{provider:$event})">
     <template #progress="{edge}">
      <button v-if="actionFor(edge)" class="progress-action" @click="report(edge)">{{actionFor(edge)}}</button>
     </template>
    </Dependencies>
    <p v-else class="sub">暂无直接依赖</p>
     <details class="panel-section" :key="selected" :open="!focus.parent" v-if="focus.criteria"><summary>解决标准</summary><p>{{focus.criteria}}</p></details>
     <div class="panel-section" v-if="focus.children.length">
      <h3>直接子问题 <small>{{focus.children.length}}</small></h3>
      <button class="neighbor" v-for="id in focus.children" @click="select(id)"><span>{{data.byId.get(id)?.title}}</span><em :class="data.byId.get(id)?.stage?'delivery':data.byId.get(id)?.state">{{data.byId.get(id)?.stage||label(data.byId.get(id)!.state)}}</em><ChevronRight/></button>
     </div>
     <div v-if="!focus.incoming.length&&!focus.outgoing.length" class="network-tip">
      <div v-if="providers.length" class="provider-list">
       <b>选择成果提供方</b>
       <button v-for="n in providers.slice(0,4)" :key="n.id" @click="emit('action','depend',{provider:n.id})">
        <span><Target/>#{{n.id}} · {{n.title}}</span><Plus/>
        <small>{{n.name}} · {{n.review?'待复核':label(n.state)}}{{n.root!==focus.root?' · 跨目标':''}}</small>
       </button>
       <button class="link" v-if="providers.length>4" @click="emit('action','depend')">更多问题</button>
      </div>
      <template v-if="connected.length">
       <b>项目中有依赖的问题</b>
       <button class="neighbor" v-for="n in connected" @click="select(n.id)">{{n.title}}<ChevronRight/></button>
      </template>
     </div>
   </template>
   <template v-else>
     <h3>匹配的问题 <small>{{options.length}}</small></h3>
     <button v-for="n in options" class="neighbor" @click="select(n.id)">#{{n.id}} · {{n.title}}<ChevronRight/></button>
     <button class="link" @click="clearFilters">清除筛选</button>
   </template>
  </section>
 </div>
 <ChangeRail v-if="!demo&&!wide" :items="points" :cursor="cursor" :model="data" :scope="scope" :selected="selected"
   @scope="changeScope" @pick="jump" @evidence="emit('evidence')"/>
</div>
</template>
