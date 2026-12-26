<script setup lang="ts">
import { computed } from 'vue'
import { Activity } from '@lucide/vue'
import { usePulse, type Sample } from '../api/pulse'

defineProps<{ desktop?: boolean }>()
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
  let area = ''
  let start = 0
  let end = 0
  let move = true
  if (last) for (const sample of samples.value) {
    const v = value(sample, key)
    if (v === null) {
      if (!move) area += `L${end} 58H${start}Z`
      move = true
      continue
    }
    const x = 158 - (Date.parse(last.at) - Date.parse(sample.at)) * 156 / 60000
    if (move) start = x
    end = x
    const point = `${move ? 'M' : 'L'}${x} ${58 - v * .56}`
    path += point
    area += point
    move = false
  }
  if (!move) area += `L${end} 58H${start}Z`
  return { key, caption, path, area, current }
}))
</script>

<template>
  <aside class="pulse" aria-label="Live Pulse">
    <h2 v-if="desktop"><Activity />Live Pulse <span v-if="!status">Live</span></h2>
    <div v-for="row in rows" :key="row.key" :class="row.key">
      <b>{{ row.key === 'storage' ? 'Storage' : row.key.toUpperCase() }}</b>
      <strong>{{ row.current == null ? '—' : Math.round(row.current) }}<em v-if="row.current != null">%</em></strong>
      <svg viewBox="0 0 160 60" preserveAspectRatio="none" aria-hidden="true">
        <path d="M2 13H158 M2 31H158 M2 49H158" stroke="#e4ebdc" />
        <path :d="row.area" fill="currentColor" opacity=".14"/>
        <path :d="row.path" stroke="currentColor" fill="none" stroke-width="1.8" vector-effect="non-scaling-stroke" stroke-linejoin="round"/>
        <circle v-if="row.current != null" cx="158" :cy="58 - row.current * .56" r="2" fill="currentColor"/>
      </svg>
      <small v-if="row.caption">{{ row.caption }}</small>
    </div>
    <small v-if="status" role="status">{{ status }}</small>
  </aside>
</template>

<style scoped>
.pulse { grid-template-columns: 1fr; text-align: left; min-width: 0; background:#ffffffcd; border-radius:17px; box-shadow:0 6px 18px #31492308 }
h2 { grid-column:1/-1; display:flex; align-items:center; gap:7px; font-size:15px; margin:0 0 8px }
h2 svg { width:16px; height:16px; color:#78a033 }
h2 span { margin-left:auto; font-size:11px; color:#607554 }
h2 span::before { content:""; display:inline-block; height:6px; width:6px; border-radius:50%; background:#81a930; margin-right:6px }
em { font-size:13px; font-weight:500; font-style:normal; color:#617052 }
.pulse div { display: grid; grid-template-columns: 32% 68%; padding: 13px 0; min-height:96px }
.pulse div + div { border-top: 1px solid var(--line) }
.pulse div:last-of-type { padding-bottom:0; min-height:82px }
b, small { font-size: 11px; color: #586851; margin: 2px 0 }
strong { font-size: 32px; letter-spacing: -1px; line-height:1.1 }
.pulse div svg { width: 100%; height: 43px; grid-column: 2; grid-row: 1/4; align-self: center; color: #e77b22 }
.pulse div small { white-space:nowrap; width:max-content; max-width:155px; overflow:hidden; text-overflow:ellipsis }
.pulse .ram svg { color: #88b52d }
.pulse .storage svg { color: #51845a }
@media (max-width:680px) {
  .pulse { grid-template-columns: repeat(3,minmax(0,1fr)); padding: 12px; gap: 7px }
  h2 { margin-bottom:5px }
  .pulse div,.pulse div:last-of-type { display: block; padding: 0; min-height:95px }
  .pulse div + div,.pulse div + div:last-of-type { border-top: 0; border-left: 1px solid var(--line); padding-left: 8px }
  strong { font-size: 25px }
  .pulse div svg { height:31px; display:block }
  .pulse div small { max-width:100% }
  small { font-size: 10px; display: block }
}
</style>
