<script setup lang="ts">
import {computed,ref,onMounted} from 'vue'
import {api,type Item} from './model'
import {statusOf} from './reading'
import {decision,resultWrapUp} from './brief'
import {X,FileText} from 'lucide-vue-next'
const props=defineProps<{state:Item,note:Item}>()
defineEmits<{close:[]}>()
const dialog=ref<HTMLDialogElement>()
const task=computed(()=>props.state.issues.find((i:Item)=>i.id===props.note.issue_id))
const details=computed(()=>decision(props.state,props.note))
const wrapUp=computed(()=>resultWrapUp(props.state,props.note))
const conclusion=computed(()=>{
 const text=details.value.text
 return wrapUp.value?.conclusion || (text===task.value?.title && props.note.body ? props.note.body : text)
})
const records=computed(()=>[props.note,details.value.overview,...details.value.details,...(wrapUp.value?.details||[])].filter((n):n is Item=>!!n))
const files=computed(()=>{
 const diff=props.state.snapshots.find((s:Item)=>s.artifact===props.note.id)?.diff||''
 const names=new Set<string>()
 for(const match of diff.matchAll(/^\+\+\+ b\/(.{1,512}\.md)$/gmi))names.add(match[1])
 return [...names]
})
const friendly=(name:string)=>({'README.md':'首页指南','PROJECT.md':'项目约定','AGENTS.md':'开发助手指南','docs/operations.md':'运维手册','docs/self-development.md':'自研指南'} as Item)[name]||name
const chosen=ref(''),body=ref(''),error=ref(''),loading=ref(false)
let sequence=0
async function read(name:string){
 const id=++sequence
 chosen.value=name;loading.value=true;error.value='';body.value=''
 try{
  const doc=await api('document',{project:props.state.project.id,issue:props.note.issue_id,artifact:props.note.id,path:name})
  if(sequence!==id)return
  if(doc.path!==name||doc.artifact!==props.note.id)throw new Error('结果不匹配')
  body.value=doc.body
 }catch{if(sequence===id)error.value='这份原文暂时无法读取。'}
 finally{if(sequence===id)loading.value=false}
}
onMounted(()=>dialog.value?.showModal())
// Plain text nodes only, including code, embedded HTML, and untrusted links.
const blocks=computed(()=>{
 const out:{tag:string,text:string}[]=[]
 let fenced=false
 for(const line of body.value.split(/\r?\n/)){
  if(line.startsWith('```')){fenced=!fenced;if(fenced)out.push({tag:'pre',text:''});continue}
  if(fenced){out[out.length-1].text+=line+'\n';continue}
  if(!line.trim())continue
  const heading=line.match(/^(#{1,3}) (.*)$/)
  out.push({tag:heading?'h'+(heading[1].length+1):'p',text:heading?heading[2]:line})
 }
 return out
})
</script>
<template>
<dialog class="reader" ref="dialog" @cancel.prevent="$emit('close')" aria-label="查看结果">
 <header><b>任务结果</b><button aria-label="关闭预览" @click="$emit('close')"><X/></button></header>
 <div class="reader-body">
  <h2>{{task?.title||'本次交付'}}</h2>
  <div class="result-status">
   <span>{{statusOf(state,note)}}</span>
   <span v-if="details.verification&&!note.handoff" :class="details.check?.stage">{{details.verification}}</span>
  </div>
  <h3>交付时的结论</h3>
  <p class="lead">{{conclusion}}</p>
  <p class="conditions" v-if="details.warning&&!wrapUp?.conclusion">{{details.warning}}</p>
  <details>
   <summary>完整说明与验证记录</summary>
   <section v-for="n in records" :key="n.id"><small>{{n.kind==='artifact'?'交付说明':n.kind==='overview'?'概览':'记录'}} #{{n.id}}</small><p>{{n.body}}</p><p v-if="n.context">{{n.context}}</p></section>
  </details>
  <div class="docs" v-if="files.length">
   <h3>相关文档</h3>
   <button v-for="file in files" :key="file" :title="file" :aria-pressed="chosen===file" @click="read(file)"><FileText/>{{friendly(file)}}</button>
  </div>
  <p v-if="loading">正在读取文档…</p>
  <p v-else-if="error">{{error}} <button @click="read(chosen)">重试</button></p>
  <section v-else-if="chosen" class="document" :aria-label="chosen"><component v-for="(b,k) in blocks" :is="b.tag" :key="k">{{b.text}}</component><p v-if="!blocks.length">文档内容为空。</p></section>
 </div>
</dialog>
</template>
<style scoped>
.reader{position:fixed;inset:0;margin:auto;width:min(94vw,800px);max-height:88dvh;background:white;color:#20354e;overflow:auto;border:0;border-radius:18px;padding:0;box-shadow:0 20px 60px #10224322}
.reader::backdrop{background:#10214077}
.reader header{position:sticky;top:0;padding:14px 24px;display:flex;align-items:center;flex-wrap:wrap;gap:12px;background:white;border-bottom:1px solid #e2e9f3;height:auto}
.reader header button{margin-left:auto;border:0;padding:5px}
.reader-body{padding:22px 26px 26px;overflow-wrap:anywhere;line-height:1.75}.reader-body>h2{margin:0 0 10px;font-size:22px;line-height:1.45}
.reader h3{font-size:14px;color:#546985;margin:20px 0 0}.reader p{white-space:pre-wrap;margin:7px 0}.lead{font-size:16px}.conditions{color:#874b11;font-size:14px}
.result-status,.docs{display:flex;flex-wrap:wrap;gap:8px}.result-status span{font-size:13px;padding:3px 10px;border-radius:8px;background:#eef3ff;color:#3754a3}
.result-status .passed{color:#076c57;background:#e4f7f0}.result-status .failed,.result-status .interrupted{background:#fff0dd;color:#874b11}
.reader details{font-size:14px;margin-top:16px}.reader summary{color:#4154ba}.reader details section{border-top:1px solid #e3eaf4;margin-top:12px}
.docs{border-top:1px solid #e3eaf4;margin-top:20px;padding-top:16px;align-items:center}.docs h3{margin:0 6px 0 0}.docs button{font-size:14px;max-width:100%}.docs button[aria-pressed=true]{background:#e9efff;color:#2b4eb8;border-color:#c3d1ff}
.document{border-top:1px solid #dfe7f3;padding-top:6px}.document h2,.document h3,.document h4{margin:20px 0 6px}.document pre{overflow:auto;max-height:320px}.reader summary{cursor:pointer}
</style>
