<script setup lang="ts">
import {computed} from 'vue'
const props=defineProps<{diff:string}>()
const lines=computed(()=> (props.diff||'无文本差异').split('\n'))
function tone(line:string){
 if(line.startsWith('+++ ')||line.startsWith('--- '))return ''
 return line.startsWith('+')?'add':line.startsWith('-')?'del':line.startsWith('@@')?'hunk':''
}
const count=(type:string)=>lines.value.filter(l=>tone(l)===type).length
</script>
<template>
 <details class="diff"><summary>查看提交差异　<b class="add">+{{count('add')}}</b> <b class="del">−{{count('del')}}</b></summary>
 <pre><span v-for="(line,index) in lines" :key="index" :class="tone(line)">{{line||' '}}</span></pre>
 </details>
</template>
