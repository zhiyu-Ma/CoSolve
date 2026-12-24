<script setup lang="ts">
import {computed} from 'vue'
import {writerFor,find,dt,type Item} from './model'
import {targetName} from './stage'
const p=defineProps<{state:Item,note:Item,executor:Item}>()
defineEmits<{proceed:[renew?:boolean],close:[]}>()
const snapshot=computed(()=>p.state.snapshots.find((r:Item)=>r.artifact===p.note.id))
const env=computed(()=>find(p.state.environments,snapshot.value?.environment))
const grants=computed(()=>p.state.grants.filter((g:Item)=>g.valid&&(!g.artifact||g.artifact===p.note.id)&&g.issue_id===p.executor.id&&g.environment_id===env.value?.id&&g.operation==='apply'&&g.resource===env.value?.branch).sort((a:Item,b:Item)=>Number(!!b.artifact)-Number(!!a.artifact)))
const canGrant=computed(()=>p.state.me===p.state.project.creator_id||p.state.permissions.some((a:Item)=>a.person_id===p.state.me&&a.action==='grant_resources'))
</script>
<template>
<div class="overlay" @keydown.esc="$emit('close')">
 <dialog open aria-modal="true" aria-label="核对授权与应用" class="scope-card">
  <div class="line"><h2>{{grants.length?'核对写入范围':'核对授权范围'}}</h2><span class="spacer"/><button class="link" @click="$emit('close')">取消</button></div>
  <p class="sub">仅供核对，本页不会授予权限或写入任何内容。</p>
  <h3>{{find(state.issues,note.issue_id)?.title}}</h3>
  <dl v-if="env&&!env.retired_at&&env.branch">
    <dt>选定成果</dt><dd>#{{note.id}} · {{snapshot?.oid}}</dd>
    <dt>执行方</dt><dd>{{executor.title}} · {{find(state.members,writerFor(state,executor,note.id))?.name}}</dd>
    <dt>写入位置</dt><dd>{{targetName(env)}}<small>{{env.branch}}</small></dd>
    <dt>允许操作</dt><dd>{{grants.length&&!grants[0].artifact?'已有分支授权，可在原范围内重复使用。':'只允许这位执行人写入选定成果一次。目标变化须重新核对，写入后自动收权。'}}</dd>
    <template v-if="grants.length">
     <dt>已获权限</dt><dd><div v-for="g in grants" :key="g.id"> #{{g.id}} · {{g.artifact?'本次有效':'可重复使用'}} · {{g.expires_at?dt(g.expires_at)+' 到期':'无固定到期时间'}} · {{g.can_delegate?'可下放':'不可下放'}}</div></dd>
    </template>
    <template v-else><dt>建议期限</dt><dd>30 分钟，最长 24 小时。不可下放。</dd></template>
  </dl>
  <p v-else class="error">目标已不可用，请取消并联系项目管理员核对。</p>
  <p class="scope-explain">{{grants.length?'下一步核对写入版本，确认后才会实际写入。':'授权后还需单独确认写入。'}}写入不会自动上线。撤回权限不会撤销已有写入。如需恢复，请先核对写入回执和当前内容，再由负责人另行审核恢复方案。</p>
  <div class="buttons"><button class="primary" :disabled="!env?.branch||!!env.retired_at" @click="$emit('proceed')">{{grants.length?'去核对写入':canGrant?'去授权':'去申请授权'}}</button><button v-if="grants.length" @click="$emit('proceed',true)">重新核对并单次授权</button><button @click="$emit('close')">返回</button></div>
 </dialog>
</div>
</template>
<style scoped>
.scope-card{max-height:90dvh;overflow:auto;padding:24px;overflow-wrap:anywhere}
dl{display:grid;grid-template-columns:78px minmax(0,1fr);gap:14px 8px;line-height:1.6}
dt,small{color:#64748b}dd{margin:0}small{display:block}
</style>
