<script setup lang="ts">
import {ref} from 'vue'
const version=ref('')
fetch('/health').then(r=>r.json()).then(s=>version.value=s.version)
</script>
<template><main>项目协同 · {{version}}</main></template>
