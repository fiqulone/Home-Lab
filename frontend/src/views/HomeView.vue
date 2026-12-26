<script setup lang="ts">
import { modules } from '../router'
import { computed } from 'vue'
import { available, installed } from '../api/deploy'
import LivePulse from '../components/LivePulse.vue'
import Drives from '../components/Drives.vue'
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
    <div class="resources"><LivePulse /><Drives /></div>
    <section class="online">
      <h2>Online apps</h2>
      <p v-if="status" role="status">{{ status }} <button @click="refresh">Muat ulang</button></p>
      <p v-else-if="!onlineItems.length">Belum ada aplikasi online yang dapat diakses.</p>
      <a v-for="kit in onlineItems" :key="kit.id" :href="kit.url" target="_blank" rel="noopener noreferrer">
        {{ kit.name }} <ArrowUpRight />
      </a>
    </section>
  </div>
</template>

<style scoped>
.resources { min-width: 0 }
.online { grid-column: 1/-1; border-top: 1px solid var(--line); padding-top: 12px }
.online h2 { font-size: 17px }
.online p { color: #54634d }
.online a, .online button { display: inline-flex; align-items: center; gap: 8px; padding: 10px 14px; border-radius: 12px; background: var(--lime); margin: 0 8px 8px 0; overflow-wrap: anywhere; max-width: 100% }
</style>
