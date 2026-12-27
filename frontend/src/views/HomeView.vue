<script setup lang="ts">
import { modules } from '../router'
import { computed } from 'vue'
import { available, installed } from '../api/deploy'
import LivePulse from '../components/LivePulse.vue'
import AppLogo from '../components/AppLogo.vue'
import { inventory, online } from '../api/inventory'
import { ArrowUpRight } from '@lucide/vue'

const { items, status, refresh } = inventory(online)
const onlineItems = computed(() => {
  if (!available.value) return items.value
  const managed = new Set(installed.value.map(item => item.draft.name))
  return [...items.value.filter(item => !managed.has(item.id)), ...installed.value.flatMap(item =>
    item.status === 'online' && item.url ? [{ id:item.draft.name, name:item.draft.name, url:item.url }] : [])]
})
</script>

<template>
  <div class="workspace">
    <nav class="shortcuts" aria-label="Modul Home Labs">
      <RouterLink v-for="{ path, meta } in modules" :key="path" :to="path">
        <img :src="meta.icon" alt="" width="64" height="64">
        {{ meta.title }}
      </RouterLink>
    </nav>
    <div class="resources"><LivePulse desktop /></div>
    <section class="online">
      <h2>Online applications <small v-if="!status">{{ onlineItems.length }} online</small></h2>
      <p v-if="status" role="status">{{ status }} <button @click="refresh">Muat ulang</button></p>
      <p v-else-if="!onlineItems.length">Belum ada aplikasi online yang dapat diakses.</p>
      <a v-for="kit in onlineItems" :key="kit.id" :href="kit.url" target="_blank" rel="noopener noreferrer">
        <AppLogo :id="installed.find(i=>i.draft.name===kit.id)?.draft.template || kit.id"/>
        <strong>{{ kit.name }}</strong><ArrowUpRight />
      </a>
    </section>
  </div>
</template>

<style scoped>
.resources { min-width: 0 }
.workspace { padding-top:28px; row-gap:20px; color:#253429 }
.shortcuts { font-weight:700; font-size:12px }
.shortcuts a { gap:11px }
.shortcuts img { width:60px; height:60px }
.online { grid-column: 1/-1; border-top: 1px solid #dae5cd; padding:14px 0 10px; margin-inline:-1.65vw }
.online h2 { font-size:14px; margin:0; display:flex; justify-content:space-between; align-items:center }
.online small { font-size:11px; color:#637754; font-weight:500 }
.online small::before { content:""; display:inline-block; width:7px; height:7px; background:#85aa37; border-radius:50%; margin-right:6px }
.online p { font-size:12px }
.online p { color: #54634d }
.online a, .online button { display: inline-flex; align-items: center; gap: 8px; padding: 10px 14px; border-radius: 12px; background: var(--lime); margin: 0 8px 8px 0; overflow-wrap: anywhere; max-width: 100% }
.online a { --logo:56px; margin-top:14px; background:transparent; flex-direction:column; position:relative; min-width:120px; color:var(--ink) }
.online a svg { position:absolute; right:4px; top:6px; color:#688840 }
@media(min-width:681px) and (max-width:950px) {
  .shortcuts img { width:51px; height:51px }
}
@media(max-width:680px) {
  .workspace { padding:9px 13px 10px; gap:12px; grid-template-columns:minmax(0,1fr) }
  .shortcuts { font-size:11px }
  .shortcuts a { min-height:82px; gap:8px }
  .shortcuts img { width:43px; height:43px }
  .online { margin:0 1px }
}
@media(prefers-reduced-motion:no-preference) {
  .shortcuts a,.resources,.online { animation:enter .4s cubic-bezier(.22,.8,.3,1) backwards }
  .shortcuts a:nth-child(n+4) { animation-delay:45ms }
  .shortcuts a:nth-child(n+7) { animation-delay:90ms }
  .shortcuts a:nth-child(10),.online { animation-delay:135ms }
  .shortcuts img { transition:transform .25s cubic-bezier(.2,.8,.25,1.45) }
  .shortcuts a:hover img { transform:translateY(-4px) scale(1.06) }
  .shortcuts a:active img { transform:scale(.94) }
}
@keyframes enter { from { opacity:0; transform:translateY(9px) } }
</style>
