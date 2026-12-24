<script setup lang="ts">
import {computed,ref,onMounted} from 'vue'
import {api,type Item} from './model'
import {statusOf} from './reading'
import {decision} from './brief'
import {X,FileText} from 'lucide-vue-next'
const props=defineProps<{state:Item,note:Item}>()
defineEmits<{close:[]}>()
const dialog=ref<HTMLDialogElement>()
const details=computed(()=>decision(props.state,props.note))
const records=computed(()=>[details.value.overview,...details.value.details].filter((n):n is Item=>!!n))
const files=computed(()=>{
 const diff=props.state.snapshots.find((s:Item)=>s.artifact===props.note.id)?.diff||''
 const names=new Set<string>()
 for(const match of diff.matchAll(/^\+\+\+ b\/(.{1,512}\.md)$/gmi))names.add(match[1])
 return [...names].sort((a,b)=>Number(b==='README.md')-Number(a==='README.md'))
})
const friendly=(name:string)=>({'README.md':'首页指南','AGENTS.md':'开发助手指南','docs/operations.md':'运维手册','docs/self-development.md':'自研指南'} as Item)[name]||name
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
 }catch{if(sequence===id)error.value='这份原文暂时无法读取。可以重试，或先看下方的交付说明。'}
 finally{if(sequence===id)loading.value=false}
}
onMounted(()=>{
 dialog.value?.showModal()
 if(files.value.length)read(files.value[0])
})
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
 <header><b>结果预览</b><span>{{statusOf(state,note)}}</span><button aria-label="关闭预览" @click="$emit('close')"><X/></button></header>
 <div class="reader-body">
  <small>仅供查看，打开或关闭不会采用、授权或写入。</small>
  <p class="lead">{{details.text}}</p>
  <p class="conditions" v-if="details.warning">{{details.warning}}</p>
  <div class="docs" v-if="files.length">
   <button v-for="file in files" :key="file" :aria-pressed="chosen===file" @click="read(file)"><FileText/>{{friendly(file)}}</button>
  </div>
  <p v-if="loading">正在读取文档…</p>
  <p v-else-if="error">{{error}} <button @click="read(chosen)">重试</button></p>
  <section v-else-if="chosen" class="document" :aria-label="chosen"><component v-for="(b,k) in blocks" :is="b.tag" :key="k">{{b.text}}</component><p v-if="!blocks.length">文档内容为空。</p></section>
  <section v-if="!files.length||error||details.more"><h3>交付说明</h3><p>{{note.body}}</p><p>{{note.context}}</p></section>
  <details v-if="details.details.length||details.overview"><summary>查看完整交接和验证记录</summary>
    <section v-for="n in records"><p>{{n.body}}</p><p>{{n.context}}</p></section>
  </details>
 </div>
</dialog>
</template>
<style scoped>
.reader{position:fixed;inset:0;margin:auto;width:min(94vw,800px);max-height:88dvh;background:white;color:#20354e;overflow:auto;border:0;border-radius:18px;padding:0;box-shadow:0 20px 60px #10224322}
.reader::backdrop{background:#10214077}
.reader header{position:sticky;top:0;padding:14px 24px;display:flex;align-items:center;flex-wrap:wrap;gap:12px;background:white;border-bottom:1px solid #e2e9f3;height:auto}
.reader header span{font-size:13px;color:#52647a}.reader header button{margin-left:auto;border:0;padding:5px}
.reader-body{padding:18px 26px 32px;overflow-wrap:anywhere;line-height:1.8}.lead{font-size:17px}.reader p{white-space:pre-wrap;margin:9px 0}.conditions{color:#874b11}
.docs{display:flex;flex-wrap:wrap;gap:8px;margin:18px 0}.docs button{font-size:14px}.docs button[aria-pressed=true]{background:#e9efff;color:#2b4eb8;border-color:#c3d1ff}
.document{border-top:1px solid #dfe7f3;padding-top:6px}.document h2,.document h3,.document h4{margin:20px 0 6px}.document pre{overflow:auto;max-height:320px}.reader summary{cursor:pointer}
</style>
