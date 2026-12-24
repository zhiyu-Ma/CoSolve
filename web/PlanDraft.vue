<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {api,makeId,type Item} from './model'
import {template,invalidPlan,type Part} from './plan'
const props=defineProps<{state:Item,issue:Item}>()
const emit=defineEmits<{done:[],close:[]}>()
const parent=props.issue,project=props.state.project.id
const fields=ref({objects:'',criteria:parent.criteria||'',scope:parent.scope||'',exclude:'',prepare:''})
const rows=ref<Part[]>([]),step=ref(0),busy=ref(false),error=ref('')
const submission=ref<Item>()
const invalid=computed(()=>invalidPlan(rows.value))
const dialog=ref<HTMLDialogElement>()
watch(step,()=>dialog.value?.scrollTo(0,0),{flush:'post'})
const total=computed(()=>rows.value.reduce((n,p)=>n+p.needs.length,0))
function generate(){
 rows.value=template(parent.title,fields.value)
 step.value=1
}
function remove(p:Part){
 rows.value=rows.value.filter(r=>r!==p)
 for(const r of rows.value)r.needs=r.needs.filter(n=>n.provider!==p.key)
}
function toggle(p:Part,provider:Part){
 if(p.needs.some(n=>n.provider===provider.key))p.needs=p.needs.filter(n=>n.provider!==provider.key)
 else p.needs.push({provider:provider.key,reason:''})
}
function cancel(){if(!busy.value)emit('close')}
async function save(){
 if(busy.value||invalid.value||step.value!==2||project!==props.state.project.id||parent.id!==props.issue.id)return
 busy.value=true
 error.value=''
 submission.value??={project,issue:parent.id,version:parent.version,action:'plan',command:makeId(),items:rows.value,reason:'负责人确认目标拆解及直接依赖'}
 try{await api('do',submission.value);emit('done')}
 catch(e:any){
   if(e.status&&e.status<500){submission.value=undefined;error.value=e.message+'。未新建，请返回修改或关闭并刷新。'}
   else error.value='尚未收到回执。可以重试同一份清单，或关闭后在关系图核对。'
 }finally{busy.value=false}
}
</script>
<template>
<div class="overlay" @keydown.esc="cancel">
 <dialog ref="dialog" open aria-modal="true" class="planner" :class="{preview:step===2}" aria-label="拆解目标">
  <div class="line plan-head"><h2>{{['拆解目标','调整分工','确认分工'][step]}}</h2><span class="spacer"/><button @click="cancel" :disabled="busy">取消</button></div>
  <p class="sub">{{parent.title}}</p>
  <p v-if="step===1" class="sub">展开每项的「需要哪些交付」即可编辑依赖。删除一项也会移除指向它的依赖。</p>
  <div v-if="!step" class="draft-fields">
    <p>可选模板 · 可以只写目标，其他条件稍后再补。不要填写密码或密钥。</p>
    <label>首批渠道或对象<input v-model="fields.objects" placeholder="例如，飞书、企业微信。多个对象用顿号分隔"/></label>
    <label>成功标准与验收场景<textarea v-model="fields.criteria" rows="3" placeholder="谁能完成什么？如何验证？"/></label>
    <label>范围与约束<textarea v-model="fields.scope" rows="2" placeholder="例如，消息重复到达也只处理一次"/></label>
    <label>暂时不做<input v-model="fields.exclude" placeholder="例如，暂时保留网页审批"/></label>
    <label>需要人准备<input v-model="fields.prepare" placeholder="例如，由管理员准备测试账号"/></label>
  </div>
  <template v-else>
   <p class="scope-explain">{{rows.length}} 项分工 · {{total}} 条依赖。确认后先由你负责，可再逐项委派。不会自动启动助手、授权或写入代码。</p>
   <section v-for="(p,k) in rows" :key="p.key" class="draft-part">
    <template v-if="step===1">
     <div class="line"><b>第 {{k+1}} 项</b><span class="spacer"/><button class="link" @click="remove(p)">删除此项</button></div>
     <label>标题<input v-model="p.title"/></label>
     <label>验收标准<textarea v-model="p.criteria" rows="2"/></label>
     <details><summary>修改范围和条件</summary><textarea v-model="p.scope" aria-label="修改范围和条件"/></details>
     <details><summary>需要哪些交付 · {{p.needs.length}} 项</summary>
     <label v-for="other in rows.filter(r=>r!==p)" :key="other.key" class="checkline">
      <input type="checkbox" :checked="p.needs.some(n=>n.provider===other.key)" @change="toggle(p,other)"/> {{other.title}}
     </label></details>
    </template>
    <template v-else><b>{{k+1}}. {{p.title}}</b><p>{{p.criteria}}</p><small>{{p.scope}}</small></template>
    <div v-for="n in p.needs" :key="n.provider" class="needs">
     依赖 · {{rows.find(r=>r.key===n.provider)?.title}}
     <input v-if="step===1" v-model="n.reason" placeholder="为什么需要这项交付？" aria-label="依赖原因"/>
     <span v-else> · {{n.reason}}</span>
    </div>
   </section>
   <button v-if="step===1" @click="rows.push({key:makeId(),title:'',criteria:'',scope:'',needs:[]})">添加一项</button>
  </template>
  <footer><p class="error" v-if="error||step&&invalid">{{error||invalid}}</p>
   <div class="buttons">
    <button v-if="step===0" class="primary" @click="generate">{{rows.length?'重新生成草案':'生成拆解草案'}}</button>
    <button v-if="step===0&&rows.length" @click="step=1">保留已有调整</button>
    <button v-if="step===1" @click="step=0">调整范围</button>
    <button v-if="step===1" class="primary" :disabled="!!invalid" @click="step=2">预览分工</button>
    <button v-if="step===2&&!submission" @click="step=1;error=''">返回修改</button>
    <button v-if="step===2" class="primary" :disabled="busy" @click="save">{{busy?'正在创建…':submission?'重试同一清单':'确认创建分工与依赖'}}</button>
   </div>
  </footer>
 </dialog>
</div>
</template>
<style scoped>
.planner{width:min(690px,96vw);max-height:90dvh;overflow:auto;padding:22px 24px 0;overflow-wrap:anywhere;scroll-padding-bottom:95px}
.planner :is(p,small){white-space:pre-line;line-height:1.55}
.draft-part{border:1px solid #dbe3f1;border-radius:14px;margin:14px 0;padding:16px}
.planner footer{position:sticky;bottom:0;padding:14px 0;background:white;border-top:1px solid #e5eaf4;margin-top:16px}
.planner details{margin:10px 0}.planner .checkline{display:flex;align-items:center;gap:8px}
.checkline input{width:auto}.needs{margin-top:8px;color:#4c58bc;font-size:14px}
.planner .buttons{position:static;padding:0;margin:0;border:0}
.planner.preview{width:min(785px,96vw)}
.preview .draft-part{border:0;border-radius:0;border-top:1px solid #e6eaf4;padding:10px 0;margin:0}
.preview .draft-part p{margin:4px 0;color:#455370}
.preview .needs{margin-top:3px;font-size:13px}
.plan-head{position:sticky;top:-22px;background:white;padding-top:10px;z-index:2}
.plan-head h2{margin-top:0}
.planner footer{z-index:2}
</style>
