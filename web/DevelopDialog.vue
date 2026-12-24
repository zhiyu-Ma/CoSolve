<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {targetName} from './stage'
import {Bot,Check,ChevronRight,X} from 'lucide-vue-next'
import {api,makeId,parse,type Item} from './model'

const props=defineProps<{state:Item,issue:Item,integration?:Item}>()
const emit=defineEmits<{close:[],done:[id:number,run:number]}>()
// Freeze the scope when the user opens the form. Never change agent, target
// or issue version while the workspace is being prepared.
const parent=props.issue,project=props.state.project.id,me=props.state.me
// A reviewed plan already has child issues. Keep dependencies when handing
// off one such child, while allowing a finer task to be created instead.
const source=props.integration
const original=source&&props.state.notes.find((n:Item)=>n.id===source.artifact)
const planned=!source&&parent.parent_id&&parent.state==='active'&&parent.owner_id===me&&
 props.state.issues.some((i:Item)=>i.id===parent.parent_id&&i.owner_id===me&&['active','resolved'].includes(i.state))&&
 props.state.events.some((e:Item)=>e.kind==='plan'&&e.issue_id===parent.parent_id&&Object.values(parse(e.result).issues||{}).includes(parent.id))&&
 !props.state.runs.some((r:Item)=>r.issue_id===parent.id&&!r.ended_at)
const priorWorkspace=props.state.workspaces.find((w:Item)=>w.issue===parent.id)
const existing=ref(!!planned)
const agents:Item[]=props.state.members.filter((m:Item)=>m.kind==='agent'&&m.enabled)
const targets:Item[]=props.state.environments.filter((e:Item)=>!e.retired_at)
const agent=ref(agents.find(a=>a.is_default)?.id??(agents.length===1?agents[0].id:0))
const target=ref(source?.environment??(planned&&priorWorkspace?priorWorkspace.environment:targets.length===1?targets[0].id:0))
const selected=computed(()=>targets.find(e=>e.id===target.value))
const revision=ref(''),unavailable=ref(false)
let generation=0
async function checkTarget(){
 const check=++generation
 revision.value=''
 unavailable.value=false
 if(!target.value)return
 try{
   const result=await api('preview',{project,issue:parent.id,environment:target.value})
   if(generation===check&&selected.value?.branch===result.branch)revision.value=result.head
 }catch{if(generation===check)unavailable.value=true}
}
watch(target,checkTarget,{immediate:true})
const title=ref(source?'整合 · '+parent.title:parent.title)
const criteria=ref(source?'保留现有功能，整合原成果并完成回归验证。交付可独立复验的合并版本和剩余限制。\n'+parent.criteria:parent.criteria||'')
const scope=ref(source?'只处理这份成果与最新团队版本的整合。遇到业务取舍先反馈，不自行改变范围。\n'+(parent.scope||''):parent.scope||'')
const busy=ref(false),error=ref('')
const child=ref(0),stage=ref(0),seconds=ref(0)
const valid=computed(()=>target.value&&agent.value&&(existing.value||title.value.trim()&&criteria.value.trim()))
const steps=computed(()=>[existing.value?'转交此项':'创建子问题','准备可写副本','启动开发'])
const key=makeId()
let draft:Item|undefined,epoch:number|undefined
function close(){
 if(busy.value)return
 if(child.value)emit('done',child.value,0)
 else emit('close')
}
async function submit(){
 if(!valid.value||busy.value)return
 busy.value=true;error.value='';seconds.value=0
 const timer=window.setInterval(()=>seconds.value++,1000)
 try{
   if(!child.value){
     if(existing.value&&priorWorkspace&&(priorWorkspace.environment!==target.value||priorWorkspace.mode!=='write'))
       throw Error('已有副本与开发起点不符，请先核对工作区。')
     const input=existing.value?{action:'assign',project,issue:parent.id,version:parent.version,person:agent.value,reason:'转交已确认的分工，保留原有依赖'}:{action:'child',project,issue:parent.id,version:parent.version,person:agent.value,title:title.value,criteria:criteria.value,scope:scope.value,reason:'委派开发'}
     if(!draft)draft={...input,...(source?{integration:source.artifact,reason:'整合已采用的成果 #'+source.artifact}:{}),command:key+'-child'}
     const result=await api('do',draft)
     epoch=result.epoch
     child.value=existing.value?parent.id:result.issue
     stage.value=1
   }
   const current=await api('state',{project})
   const row=current.issues?.find((r:Item)=>r.id===child.value)
   const parentId=existing.value?parent.parent_id:parent.id
   const upper=current.issues?.find((r:Item)=>r.id===parentId)
   const expected=existing.value?parent:{title:title.value,criteria:criteria.value,scope:scope.value}
   if(current.me!==me||upper?.owner_id!==me||row?.parent_id!==parentId||row.owner_epoch!==epoch||row.owner_id!==agent.value||row.state!=='active'||row.title!==expected.title||row.criteria!==expected.criteria||(row.scope||'')!==(expected.scope||''))
     throw Error('任务或负责人已发生变化，请进入子问题核对。')
   const base={project,issue:child.value}
   const workspace=current.workspaces?.find((w:Item)=>w.issue===child.value)
   const previous=current.runs?.find((r:Item)=>r.issue_id===child.value&&r.owner_epoch===epoch&&r.agent_id===agent.value)
   if(previous&&workspace?.environment===target.value&&workspace.mode==='write'){
     emit('done',child.value,previous.id)
     return
   }
   let version=row.version
   if(workspace){
     if(workspace.environment!==target.value||workspace.mode!=='write')throw Error('工作区已变化，请进入子问题核对。')
   }else{
     const result=await api('do',{...base,version,action:'workspace',command:key+'-work',environment:target.value,mode:'write',reason:'开发使用独立可写副本'})
     version=result.version
   }
   stage.value=2
   const result=await api('do',{...base,version,action:'start',command:key+'-run',reason:(source?'原成果 #'+source.artifact+' 已放在 refs/integration/source，核对其提交为 '+source.oid+'。将其合并到当前副本并保留双方提交历史，验证冲突解决和原有功能。':'')+'按当前问题的范围和解决标准开发、验证、提交并交接。采用及公共分支写入留给人。'})
   stage.value=3
   emit('done',child.value,result.run)
 }catch(e:any){
   error.value=e.message
   if(!child.value&&e.status&&e.status<500)draft=undefined
 }finally{clearInterval(timer);busy.value=false}
}
</script>

<template>
<div class="overlay" @keydown.esc="close">
 <dialog open aria-modal="true" aria-label="委派开发" class="dev-dialog">
  <form @submit.prevent="submit">
   <div class="line"><h2><Bot/> {{source?'交给助手整合':'委派开发'}}</h2><span class="spacer"/><button type="button" class="icon" :disabled="busy" @click="close" aria-label="关闭"><X/></button></div>
   <div class="goal-context">
    <b>{{parent.title}}</b>
    <p>{{source?original?.body:parent.criteria}}</p>
    <small v-if="parent.scope">范围 · {{parent.scope}}</small>
   </div>
   <div class="dev-steps">
    <template v-for="(name,k) in steps">
     <ChevronRight v-if="k"/><span :class="{now:stage===k,finished:stage>k}"><Check v-if="stage>k"/>{{name}}</span>
    </template>
   </div>
   <fieldset :disabled="busy||!!child||!!draft">
    <label v-if="planned">委派方式<select v-model="existing"><option :value="true">转交此项，保留已有依赖</option><option :value="false">另外新建一项下级工作</option></select></label>
    <div class="dev-pickers">
     <label>开发助手<select v-model="agent"><option disabled :value="0">选择助手</option><option v-for="m in agents" :value="m.id">{{m.name}}</option></select></label>
     <label>开发起点<select v-model="target" :disabled="!!source"><option disabled :value="0">选择从哪里开始</option><option v-for="e in targets" :value="e.id">{{targetName(e)}}</option></select></label>
    </div>
    <div v-if="selected" class="dev-source">
     <span>{{existing&&priorWorkspace?'沿用已创建的独立副本':selected.branch==='refs/heads/main'?'从项目主干创建独立副本':'从指定分支创建独立副本'}}，不直接修改团队共用内容。</span>
     <small v-if="existing&&priorWorkspace">副本起点 {{priorWorkspace.base?.slice(0,12)}}</small>
     <small v-else-if="revision">当前版本 {{revision.slice(0,12)}} · 以创建副本时为准</small>
     <small v-else-if="unavailable">暂时无法核对版本，请检查目标后<button class="link" type="button" @click="checkTarget">重新读取</button></small>
     <small v-else>正在核对起点…</small>
    </div>
    <p v-if="existing" class="scope-explain">你将把这项工作的负责权转给所选助手。现有验收标准与依赖会保留，不会再创建子问题。</p>
    <template v-else>
    <label>开发任务<input v-model.trim="title" placeholder="例如，让新成员在聊天工具中完成身份绑定" required></label>
    <label>解决标准<textarea v-model.trim="criteria" placeholder="谁做什么，会看到什么结果？失败时应怎样处理？" rows="3" required/></label>
    <label>范围与约束<textarea v-model.trim="scope" placeholder="首批支持哪些人和渠道？需要保留什么？本次不做什么？" rows="2"/></label>
    </template>
   </fieldset>
   <p class="sub">确认后会启动所选助手，使用独立副本开发。采用成果、授权和写入公共分支仍需分别确认。</p>
   <p v-if="error" class="error" role="alert">{{child?'子问题 #'+child+(existing?' 已转交。':' 已创建。'):''}}{{error}}</p>
   <div class="buttons">
    <button class="primary" :disabled="busy||!valid"><span v-if="busy" class="spin"/>{{busy?steps[stage]+' · '+seconds+' 秒':draft?'继续原任务':'确认委派并启动'}}</button>
    <button type="button" @click="close" :disabled="busy">{{child?'查看子问题':'取消'}}</button>
   </div>
  </form>
 </dialog>
</div>
</template>
<style scoped>
.dev-dialog{width:min(94%,600px)}
.dev-dialog h2 svg{width:24px;height:24px;vertical-align:-5px;color:var(--blue)}
.dev-dialog fieldset{border:0;padding:0;margin:0;min-width:0}
.dev-pickers{display:grid;grid-template-columns:1fr 1fr;gap:12px}
.dev-pickers label{min-width:0}
.dev-steps{display:flex;align-items:center;justify-content:space-evenly;padding:10px 6px;font-size:13px;background:#f4f6fb;border-radius:9px;color:var(--muted)}
.dev-steps .now{color:var(--blue);font-weight:650}
.dev-steps .finished{color:#00806b}
.dev-steps svg{width:14px;height:14px}
@media(max-width:460px){.dev-steps{font-size:12px}}
</style>
