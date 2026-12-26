<script setup lang="ts">
import { computed } from 'vue'
import { usePulse, type Sample } from '../api/pulse'

const { samples, status } = usePulse()
const metrics = ['cpu', 'ram', 'storage'] as const
type Metric = typeof metrics[number]

function value(sample: Sample, key: Metric) {
  const item = sample[key]
  return typeof item === 'number' ? item : item?.total ? item.used * 100 / item.total : null
}

function size(bytes: number) {
  return (bytes / 2 ** 30).toLocaleString('id-ID', { maximumFractionDigits: 1 })
}

const rows = computed(() => metrics.map(key => {
  const last = samples.value.at(-1)
  const current = last && value(last, key)
  const usage = last?.[key]
  const caption = usage && typeof usage === 'object' ? `${size(usage.used)} / ${size(usage.total)} GiB` : ''
  let path = ''
  let move = true
  if (last) for (const sample of samples.value) {
    const v = value(sample, key)
    if (v === null) {
      move = true
      continue
    }
    const x = 158 - (Date.parse(last.at) - Date.parse(sample.at)) * 156 / 60000
    path += `${move ? 'M' : 'L'}${x} ${58 - v * .56}`
    move = false
  }
  return { key, caption, path, current }
}))
</script>

<template>
  <aside class="pulse" aria-label="Live Pulse">
    <div v-for="row in rows" :key="row.key" :class="row.key">
      <b>{{ row.key === 'storage' ? 'Storage' : row.key.toUpperCase() }}</b>
      <strong>{{ row.current == null ? '—' : Math.round(row.current) + '%' }}</strong>
      <svg viewBox="0 0 160 60" preserveAspectRatio="none" aria-hidden="true">
        <path d="M2 13H158 M2 31H158 M2 49H158" stroke="#e4ebdc" />
        <path :d="row.path" stroke="currentColor" fill="none" stroke-width="2.5" stroke-linejoin="round"/>
        <circle v-if="row.current != null" cx="158" :cy="58 - row.current * .56" r="2" fill="currentColor"/>
      </svg>
      <small v-if="row.caption">{{ row.caption }}</small>
    </div>
    <small v-if="status" role="status">{{ status }}</small>
  </aside>
</template>

<style scoped>
.pulse { grid-template-columns: 1fr; text-align: left; min-width: 0 }
.pulse div { display: grid; grid-template-columns: 38% 62%; padding: 14px 0 }
.pulse div + div { border-top: 1px solid var(--line) }
.pulse div:first-child { padding-top: 0 }
.pulse div:last-child { padding-bottom: 0 }
b, small { font-size: 11px; color: #586851; margin: 2px 0 }
strong { font-size: 32px; letter-spacing: -1px }
svg { width: 100%; height: 43px; grid-column: 2; grid-row: 1/3; align-self: center; color: #e77b22 }
.ram svg { color: #88b52d }
.storage svg { color: #51845a }
@media (max-width:680px) {
  .pulse { grid-template-columns: repeat(3,minmax(0,1fr)); padding: 12px; gap: 7px }
  .pulse div { display: block; padding: 0 }
  .pulse div + div { border-top: 0; border-left: 1px solid var(--line); padding-left: 8px }
  strong { font-size: 25px }
  svg { height: 31px }
  small { font-size: 10px; display: block }
}
</style>
