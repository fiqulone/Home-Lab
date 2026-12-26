<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { current, expanded, log, active, refreshInstalled, clearDeployment, disconnected, reconnect } from '../api/deploy'
const toggle = ref<HTMLButtonElement>()
const history = ref<HTMLElement>()
let previous:HTMLElement|null = null
watch(expanded, open=>{
  if (open) {
    previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    toggle.value?.focus()
  } else if (previous?.isConnected && !previous.matches(':disabled')) previous.focus()
  else (toggle.value ?? document.getElementById('content'))?.focus()
},{flush:'post'})
watch(()=>log.value.at(-1),()=>{
  if (history.value && history.value!==document.activeElement) history.value.scrollTop = history.value.scrollHeight
},{flush:'post'})
onMounted(refreshInstalled)
const timer = window.setInterval(refreshInstalled,30000)
onUnmounted(() => { clearInterval(timer); clearDeployment() })
</script>

<template>
  <aside v-if="current && (expanded || current.state !== 'success')" aria-label="Konsol deploy" :class="{ expanded }" @keydown.esc="expanded=false">
    <button ref="toggle" :aria-expanded="expanded" @click="expanded=!expanded">Deploy · {{ current.state }} · {{ current.progress }}% {{ expanded ? '−' : '↗' }}</button>
    <template v-if="expanded">
      <progress aria-label="Progres deploy" :value="current.progress" max="100"></progress>
      <div ref="history" role="log" tabindex="0" aria-label="Riwayat deploy"><div v-for="(line,index) in log" :key="index">{{ line }}</div></div>
      <p v-if="disconnected" role="status">Log terputus. <button @click="reconnect">Sambungkan ulang</button></p>
      <p v-else-if="!log.length" role="status">Menunggu riwayat deploy…</p>
      <p v-if="!active(current) && current.state !== 'success'">Operasi gagal atau terputus. Periksa status aplikasi, izin, port, dan kebijakan image sebelum mencoba lagi.</p>
      <button @click="expanded=false">{{ active(current) ? 'Minimalkan' : 'Tutup' }}</button>
    </template>
  </aside>
</template>

<style scoped>
aside { position:fixed; bottom:calc(94px + env(safe-area-inset-bottom)); right:14px; z-index:100; background:#1e3027; color:white; border-radius:16px; box-shadow:0 12px 40px #18200e44; max-width:95vw }
.expanded { bottom:auto; right:auto; left:50%; transform:translateX(-50%) }
.expanded { top:12vh; padding:18px; width:min(520px,94vw); max-height:78vh; overflow:auto }
button { color:#d6ee9b; padding:12px; font-weight:650; white-space:nowrap }
progress { width:100%; accent-color:#acc768 }
[role=log] { font:13px/1.8 monospace; padding:16px 0; overflow-wrap:anywhere; max-height:38dvh; overflow:auto; text-align:left }
</style>
