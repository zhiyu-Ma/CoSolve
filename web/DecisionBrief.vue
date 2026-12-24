<script setup lang="ts">
import {computed} from 'vue'
import {decision} from './brief'
import type {Item} from './model'
import {handoffsFor,handoffStage} from "./stage"
const p=defineProps<{state:Item,note:Item}>()
const d=computed(()=>decision(p.state,p.note))
const sources=computed(()=>handoffsFor(p.state,p.note))
</script>
<template>
 <section class="read-decision" aria-label="决策摘要">
  <p class="brief" tabindex="0">{{d.text}}</p>
  <div class="statusline" v-if="d.verification||d.warning||d.more">
   <span v-if="d.verification" :class="d.check?.stage">{{d.verification}}</span>
   <span v-if="d.warning||d.more" class="limited">使用限制</span>
  </div>
  <p v-if="d.warning||d.more" class="limits">{{d.warning}}<strong v-if="d.more"> 另有条件，决定前请展开核对。</strong></p>
  <details v-if="sources.length">
   <summary>项目内交接 · {{sources.length}} 份，{{sources.filter(s=>!s.included).length}} 份未确认纳入</summary>
   <p>按本次候选的领取记录和提交历史核对。未确认的版本仍保留在原问题中。</p>
   <p v-for="s in sources" :key="s.id">问题 #{{s.issue_id}} · 成果 #{{s.id}} · {{handoffStage(s)}} · {{s.included?'提交可追溯':'未确认纳入'}}<br>{{s.evidence_ref}}</p>
  </details>
  <details>
   <summary>完整说明与验证依据<span v-if="d.files.length"> · {{d.files.length}} 个文件</span></summary>
   <p>成果 #{{note.id}} · {{note.note_key}} v{{note.rev}}</p>
   <section v-if="d.more"><b>需核对的条件</b><p v-for="w in d.warnings" :key="w">{{w}}</p></section>
   <section v-if="d.overview"><b>交接概览</b><p>{{d.overview.body}}</p><p v-if="d.overview.context">{{d.overview.context}}</p></section>
   <section v-if="d.overview?.body!==note.body"><b>本次交付</b><p>{{note.body}}</p></section>
   <p v-if="note.context">{{note.context}}</p>
   <small v-if="note.evidence_ref">成果依据 · {{note.evidence_ref}}</small>
   <small v-if="d.overview?.evidence_ref">概览依据 · {{d.overview.evidence_ref}}</small>
   <section v-for="record in d.details" :key="record.id"><b>同次交接记录 · #{{record.id}}</b><p>{{record.body}}</p><p>{{record.context}}</p><small>{{record.evidence_ref}}</small></section>
   <section v-if="d.context"><b>上层目标最近进展</b><p>{{d.context.reason}}</p></section>
   <section v-if="d.files.length"><b>涉及的文件</b><p>{{d.files.join('、')}} </p></section>
   <details v-if="d.check?.log"><summary>独立检查记录</summary><pre>{{d.check.log}}</pre></details>
  </details>
 </section>
</template>
<style scoped>
.read-decision{margin:12px 0;line-height:1.65;overflow-wrap:anywhere}
.read-decision .brief{display:block;overflow:visible;font-size:17px;color:#1c3047;margin:8px 0 12px}
.statusline{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.statusline span{border-radius:7px;padding:3px 9px;background:#eef2ff;color:#4454bd;font-size:13px;font-weight:600}
.statusline .passed{color:#086855;background:#e3f7ef}
.statusline .limited,.statusline .failed{color:#975000;background:#fff1d8}
.limits{margin:7px 0;font-size:14px;color:#7a480e;max-height:8.5em;overflow:auto}
.read-decision details{margin:8px 0;font-size:14px}
.read-decision details p{white-space:pre-wrap;overflow-wrap:anywhere}
.read-decision summary{color:#4154ba;cursor:pointer}
.read-decision section{padding-top:12px}
@media(max-width:650px){.read-decision .brief{max-height:6.6em;overflow:auto;font-size:14px}.limits{max-height:4.8em}.read-decision{margin:4px 0}}
</style>
