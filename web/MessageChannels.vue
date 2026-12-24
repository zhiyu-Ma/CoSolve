<script setup lang="ts">
import {computed,ref,onMounted,onBeforeUnmount} from 'vue'
import {ArrowUpRight,Check,ChevronUp,Copy,MessageCircle,Send} from 'lucide-vue-next'
import {api,type Item} from './model'

const props=defineProps<{project:number}>()
const state=ref<Item>({}),open=ref(false),busy=ref(''),editing=ref(false)
const app=ref(''),secret=ref(''),code=ref(''),checked=ref(false)
const note=ref(''),error=ref(''),clock=ref(Date.now())
const remaining=computed(()=>Math.max(0,state.value.expires-Math.floor(clock.value/1000)))
const stage=computed(()=>!state.value.revision?'未配置':!state.value.enabled?'已暂停':
 state.value.keyError?'需要更新密钥':!state.value.online?'等待连接':state.value.bound?'已绑定':'待绑定')
const guide=computed(()=>state.value.legacy?'此服务由管理员在启动时配置飞书。':
 !state.value.revision?(state.value.admin?'让成员在飞书查任务、收待办和进展。':'请联系项目管理员先连接机器人。'):
 !state.value.enabled?'全项目收发已暂停，保留个人绑定。':
 state.value.keyError?'请管理员检查服务密钥或重新填写应用密钥。':
 !state.value.online?'正在尝试连接。长时间未连接时，请检查网络和应用凭据。':
 state.value.bound?'已连接 · '+([state.value.todo&&'待我处理',state.value.progress&&'任务进展'].filter(Boolean).join('、')||'暂不接收通知'):
 '机器人已连接，私聊发送一次性指令即可绑定。')
let timer:number,seq=0
function reset(){
 secret.value='';code.value='';checked.value=false;editing.value=false;note.value='';error.value=''
}
function toggle(){
 open.value=!open.value
 reset()
 if(open.value){app.value=state.value.app||'';run('status')}
}
async function run(action:string,extra:Item={}){
 if(busy.value)return
 const latest=++seq
 if(action!=='status'){busy.value=action;note.value='';error.value=''}
 try{
  const res=await api('channel',{project:props.project,action,revision:state.value.revision,...extra})
  if(seq!==latest)return
  if(action==='check'){
   checked.value=true;note.value='应用凭据有效。启用后会建立长连接。'
   return
  }
  if(res.revision!==state.value.revision||res.admin!==state.value.admin){
   reset();app.value=res.app||''
  }
  if(res.bound||res.expires!==state.value.expires)code.value=''
  if(res.code)code.value='绑定 '+res.code
  if(res.bound&&!state.value.bound&&code.value==='')note.value='已绑定。可以试发消息，或选择要接收的通知。'
  if(action==='test')note.value='飞书已接受测试消息，请查看机器人私聊。'
  if(action==='preferences')note.value='通知选择已保存。'
  if(action==='unbind')note.value='已解除绑定，停止发送通知。'
  if(action==='remove')note.value='渠道已移除。'
  delete res.code
  state.value=res
  if(action==='status'&&error.value.startsWith('读取失败'))error.value=''
 }catch(e:any){
  if(latest===seq)error.value=(action==='status'?'读取失败 · ':'')+e.message
 }finally{if(seq===latest)busy.value=''}
}
function configure(action:string){run(action,{app:app.value.trim(),secret:secret.value.trim()})}
function choose(which:string,event:Event){
 const el=event.target as HTMLInputElement
 const next=el.checked
 el.checked=!next
 run('preferences',{todo:state.value.todo,progress:state.value.progress,[which]:next})
}
async function copy(){
 try{await navigator.clipboard.writeText(code.value);note.value='已复制，请在飞书中私聊机器人。'}
 catch{error.value='请选中整条指令，手动复制。'}
}
function remove(){
 if(window.confirm('将清除本项目的机器人凭据、所有成员的绑定和通知选择。确认移除？'))run('remove')
}
onMounted(()=>{
 run('status')
 let ticks=0
 timer=window.setInterval(()=>{
  clock.value=Date.now()
  if(code.value&&!remaining.value){code.value='';note.value='绑定码已过期，请重新生成。'}
  if(++ticks%3===0&&open.value&&!document.hidden)run('status')
 },1000)
})
onBeforeUnmount(()=>{clearInterval(timer);seq++;reset()})
</script>

<template>
<h3>消息渠道</h3>
<article class="channels">
 <div class="line">
  <span class="symbol"><MessageCircle/></span>
  <div class="spacer"><div class="line"><b>飞书机器人</b>
   <span v-if="state.revision!==undefined" class="stage" :class="{good:state.online}">{{stage}}</span></div>
   <small>{{state.legacy||state.revision!==undefined?guide:'正在读取渠道设置…'}}</small></div>
  <button v-if="state.admin||state.online||state.bound" :disabled="!!busy" @click="toggle">
   <ChevronUp v-if="open"/>{{open?'收起':!state.revision?'配置飞书':state.online&&!state.bound?'绑定账号':'管理'}}
  </button>
  <button v-else-if="error" @click="run('status')">重试</button>
 </div>
 <fieldset v-if="open" :disabled="!!busy">
  <template v-if="state.admin">
   <div v-if="!state.revision||editing" class="setup">
    <b>连接项目机器人</b>
    <p>到 <a href="https://open.feishu.cn/app" target="_blank" rel="noopener noreferrer">飞书开放平台<ArrowUpRight/></a> 创建企业自建应用，添加机器人。每个项目使用独立应用。</p>
    <div class="inputs" @input="checked=false;note=''">
     <label>应用 ID<input v-model="app" :readonly="!!state.revision" placeholder="cli_… " autocomplete="off" spellcheck="false"></label>
     <label>应用密钥<input v-model="secret" type="password" :placeholder="state.revision?'留空沿用已保存的密钥':'App Secret'" autocomplete="new-password"></label>
    </div>
    <div class="buttons">
     <button :disabled="!app||(!secret&&!state.revision)" @click="configure('check')"><Check v-if="checked"/>{{busy==='check'?'验证中…':'测试连接'}}</button>
     <button class="primary" :disabled="!checked" @click="configure('enable')">{{busy==='enable'?'连接中…':'保存并启用'}}</button>
     <button v-if="editing" @click="reset">取消</button>
    </div>
   </div>
   <div v-else class="buttons">
    <small class="spacer">应用 ID　{{state.app}}</small>
    <button @click="editing=true;note=''">检查凭据</button>
    <button v-if="state.enabled" @click="run('pause')">暂停收发</button>
    <template v-else>
     <button @click="configure('enable')">恢复连接</button>
     <button class="remove" @click="remove">移除渠道</button>
    </template>
   </div>
   <details :open="!state.bound&&state.enabled">
    <summary>飞书端还需要做什么？</summary>
    <ol>
     <li>在「权限管理」开通接收用户单聊消息、以应用身份发送消息的权限。</li>
     <li>保持这里已启用，在「事件与回调」选择长连接，订阅「接收消息」<code>im.message.receive_v1</code>。</li>
     <li>发布应用版本，让需要绑定的成员在可用范围内。连接成功后，用下方指令验证收发。</li>
    </ol>
   </details>
  </template>
  <div v-if="state.online&&!state.bound" class="binding">
   <b>绑定我的飞书</b>
   <p>用自己的飞书账号私聊项目机器人，发送整条指令。请勿转发或发到群里。</p>
   <div v-if="code" class="line">
    <code>{{code}}</code><button @click="copy"><Copy/>复制指令</button>
    <small>{{Math.ceil(remaining/60)}} 分钟内有效</small>
   </div>
   <button v-else class="primary" @click="run('code')">生成一次性绑定码</button>
  </div>
  <div v-if="state.bound" class="binding">
   <div class="line"><b class="spacer">我的通知</b>
    <button v-if="state.online" @click="run('test')"><Send/>给我发测试消息</button>
    <button class="link" @click="run('unbind')">解除绑定</button></div>
   <label><input type="checkbox" :checked="state.todo" @change="choose('todo',$event)">待我处理 <small>发给我的新请求和任务标题</small></label>
   <label><input type="checkbox" :checked="state.progress" @change="choose('progress',$event)">任务进展 <small>我负责或决策的任务及直接下级的最新汇报摘要</small></label>
   <p>私聊发送「我的待办」或「任务 123」查询，决定仍在网页办理。</p>
   <p v-if="state.failed" class="failure">通知未送达，系统将重试。请检查机器人发送权限与可用范围。</p>
  </div>
 </fieldset>
 <p v-if="error" role="alert" class="failure">{{error}}</p>
 <p v-else-if="open&&note" role="status">{{note}}</p>
</article>
</template>

<style scoped>
.channels{padding:20px 22px}
.symbol{display:grid;place-items:center;border-radius:13px;width:44px;height:44px;background:#eaf2ff;color:#315ece;margin-right:4px}
.symbol svg{width:24px;height:24px}
.stage{border-radius:6px;background:#f1f3f8;color:#56647f;font-size:12px;padding:1px 8px}
.good{color:#087365;background:#e5f6ef}
fieldset{min-width:0;border:0;border-top:1px solid var(--line);margin:17px 0 0;padding:17px 0 0}
.inputs{display:grid;grid-template-columns:1fr 1fr;gap:16px;margin:6px 0}
.channels label{margin:8px 0 0}
.channels p,.channels li{font-size:14px}
.channels ol{padding-left:20px;margin:8px 0}
.channels li+li{margin-top:5px}
a{color:var(--blue);text-decoration:none}
.binding{border-radius:11px;background:#f6f8fc;padding:16px 18px}
.binding:not(:first-child){margin-top:16px}
.binding input{width:16px;height:16px;margin:4px 7px 4px 0;vertical-align:middle;accent-color:var(--blue)}
.binding small{margin-left:6px}
.binding p:last-child{margin:14px 0 0;color:var(--muted);font-size:13px}
.channels [role]{margin:14px 0 0;color:#087365}
.channels .failure,.channels p.failure:last-child,.remove{color:#ab3434}
.channels button:disabled{cursor:default}
</style>
