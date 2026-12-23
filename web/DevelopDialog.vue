<script setup lang="ts">
import {computed,ref} from 'vue'
import {Bot,Check,ChevronRight,X} from 'lucide-vue-next'
import {api,makeId,type Item} from './model'

const props=defineProps<{state:Item,issue:Item}>()
const emit=defineEmits<{close:[],done:[id:number,run:number]}>()
// Freeze the scope when the user opens the form. Never change agent, target
// or issue version while the workspace is being prepared.
const parent=props.issue,project=props.state.project.id,me=props.state.me
const agents:Item[]=props.state.members.filter((m:Item)=>m.kind==='agent'&&m.enabled)
const targets:Item[]=props.state.environments.filter((e:Item)=>!e.retired_at)
const agent=ref(agents.find(a=>a.is_default)?.id??(agents.length===1?agents[0].id:0))
const target=ref(targets.length===1?targets[0].id:0)
const title=ref(''),criteria=ref(''),scope=ref(''),busy=ref(false),error=ref('')
const child=ref(0),stage=ref(0),seconds=ref(0)
const valid=computed(()=>target.value&&agent.value&&title.value.trim()&&criteria.value.trim())
const steps=['创建子问题','准备可写副本','启动开发']
const key=makeId()
let draft:Item|undefined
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
     const input={action:'child',project,issue:parent.id,version:parent.version,person:agent.value,title:title.value,criteria:criteria.value,scope:scope.value,reason:'委派开发'}
     if(!draft)draft={...input,command:key+'-child'}
     const result=await api('do',draft)
     child.value=result.issue
     stage.value=1
   }
   const current=await api('state',{project})
   const row=current.issues?.find((r:Item)=>r.id===child.value)
   const upper=current.issues?.find((r:Item)=>r.id===parent.id)
   if(current.me!==me||upper?.owner_id!==me||row?.parent_id!==parent.id||row.owner_id!==agent.value||row.state!=='active'||row.title!==title.value||row.criteria!==criteria.value||row.scope!==scope.value)
     throw Error('任务或负责人已发生变化，请进入子问题核对。')
   const base={project,issue:child.value}
   const workspace=current.workspaces?.find((w:Item)=>w.issue===child.value)
   const previous=current.runs?.find((r:Item)=>r.issue_id===child.value)
   if(previous){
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
   const result=await api('do',{...base,version,action:'start',command:key+'-run',reason:'按当前问题的范围和解决标准开发、验证、提交并交接。采用及公共分支写入留给人。'})
   stage.value=3
   emit('done',child.value,result.run)
 }catch(e:any){
   error.value=e.message
   if(!child.value&&!(e instanceof TypeError||e instanceof SyntaxError))draft=undefined
 }finally{clearInterval(timer);busy.value=false}
}
</script>

<template>
<div class="overlay" @keydown.esc="close">
 <dialog open aria-modal="true" aria-label="委派开发" class="dev-dialog">
  <form @submit.prevent="submit">
   <div class="line"><h2><Bot/> 委派开发</h2><span class="spacer"/><button type="button" class="icon" :disabled="busy" @click="close" aria-label="关闭"><X/></button></div>
   <p class="sub">上层问题 #{{parent.id}} · {{parent.title}}</p>
   <div class="dev-steps">
    <template v-for="(name,k) in steps">
     <ChevronRight v-if="k"/><span :class="{now:stage===k,finished:stage>k}"><Check v-if="stage>k"/>{{name}}</span>
    </template>
   </div>
   <fieldset :disabled="busy||!!child||!!draft">
    <div class="dev-pickers">
     <label>开发助手<select v-model="agent"><option disabled :value="0">选择助手</option><option v-for="m in agents" :value="m.id">{{m.name}}</option></select></label>
     <label>源码目标<select v-model="target"><option disabled :value="0">选择目标</option><option v-for="e in targets" :value="e.id">{{e.location}}</option></select></label>
    </div>
    <label>开发任务<input v-model.trim="title" placeholder="要解决什么问题？" required></label>
    <label>解决标准<textarea v-model.trim="criteria" placeholder="描述复现步骤、期望行为和需要通过的检查" rows="3" required/></label>
    <label>范围与约束<textarea v-model.trim="scope" placeholder="可修改的文件、构建命令和需要保留的行为" rows="2"/></label>
   </fieldset>
   <p class="sub">确认后会启动所选助手，使用独立副本开发。采用成果、授权和写入公共分支仍需分别确认。</p>
   <p v-if="error" class="error" role="alert">{{child?'子问题 #'+child+' 已创建。':''}}{{error}}</p>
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
