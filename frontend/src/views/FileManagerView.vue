<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowLeft, ArrowRight, Folder, File, LayoutGrid, List } from '@lucide/vue'
import { entries, volumes, type Entry, type Drive } from '../api/inventory'
import Drives from '../components/Drives.vue'
import FileActions from '../components/FileActions.vue'
import { account } from '../api/access'

const registered = ref<InstanceType<typeof Drives>>()
const detected = ref<InstanceType<typeof Drives>>()
const managing = ref(false)
const drive = ref<Drive>()
const history = ref<string[][]>([[]])
const position = ref(0)
const path = computed(() => history.value[position.value] ?? [])
const rows = ref<Entry[]>([])
const selected = ref<Entry>()
const query = ref('')
const order = ref('name')
const grid = ref(true)
const detail = ref<HTMLElement>()
let opener: HTMLElement | null = null
async function inspect(item: Entry, event: MouseEvent) {
  opener = event.currentTarget as HTMLElement
  selected.value = item
  await nextTick()
  detail.value?.focus()
}
async function closeDetail() {
  selected.value = undefined
  await nextTick()
  opener?.focus()
  opener = null
}
const status = ref('')
const truncated = ref(false)
const date = (item: Entry) => new Date(item.modified).toLocaleString('id-ID')
const size = (item: Entry) => item.directory ? 'Folder' : `${item.size.toLocaleString('id-ID')} byte`
const visible = computed(() => rows.value.filter(item => item.name.toLowerCase().includes(query.value.trim().toLowerCase()))
  .sort((a,b) => {
    if (order.value === 'size') return b.size - a.size
    if (order.value === 'modified') return Date.parse(b.modified) - Date.parse(a.modified)
    return a.name.localeCompare(b.name, 'id', { numeric: true })
  }))

function visit(next: string[]) {
  history.value.splice(position.value + 1, Infinity, next)
  if (history.value.length > 64) history.value.shift()
  position.value = history.value.length - 1
}

let version = 0
async function load() {
  const current = ++version
  const [id, ...parts] = path.value
  rows.value = []
  drive.value = undefined
  opener = null
  selected.value = undefined
  truncated.value = false
  if (!id) return
  status.value = 'Memuat…'
  try {
    const [page,list] = await Promise.all([entries(id, parts.join('/')),volumes()])
    if (version !== current) return
    drive.value = list.find(d => d.uuid === id && d.browse)
    if (!drive.value) throw new Error()
    rows.value = page.items
    truncated.value = page.truncated
    status.value = ''
  } catch {
    if (version === current) status.value = 'Folder tidak tersedia. Periksa izin baca, volume dan folder HomeLabsFiles.'
  }
}
watch(path, () => {
  managing.value = false
  query.value = ''
  load()
})
</script>

<template>
  <div class="shelves">
    <nav aria-label="Lokasi folder">
      <button aria-label="Kembali" :disabled="!position" @click="position--"><ArrowLeft /></button>
      <button aria-label="Maju" :disabled="position === history.length - 1" @click="position++"><ArrowRight /></button>
      <button :disabled="!path.length" @click="visit([])">Root</button>
      <template v-for="(part,i) in path" :key="i">
        <span>/</span>
        <button :disabled="i === path.length - 1" @click="visit(path.slice(0,i+1))">{{ part }}</button>
      </template>
    </nav>
    <template v-if="!path.length">
    <div class="location">
      <span>{{ managing ? 'Administrasi volume' : 'Hanya baca' }}</span>
      <button v-if="account?.role === 'administrator'" :aria-pressed="managing" @click="managing = !managing">
        {{ managing ? 'Selesai' : 'Kelola volume' }}
      </button>
    </div>
    <p v-if="managing">Pendaftaran memerlukan izin khusus volume dan <RouterLink to="/shield">verifikasi ulang di Security</RouterLink> dalam lima menit terakhir.</p>
    <Drives ref="registered" root :manage="managing" @open="visit([$event.uuid])" @changed="detected?.refresh()" />
    <Drives v-if="managing && account?.role === 'administrator'" ref="detected" discover manage @changed="registered?.refresh()" />
    </template>
    <section v-else class="browser">
      <div class="locations">
        <strong>Lokasi</strong>
        <button @click="visit([])"><LayoutGrid />Volume</button>
        <button v-for="(part,i) in path" :key="i" :aria-current="i===path.length-1?'location':undefined" @click="i!==path.length-1 && visit(path.slice(0,i+1))">
          <Folder />{{ part }}
        </button>
      </div>
      <div class="files">
      <h2>{{ path.at(-1) }} /</h2>
      <div class="tools">
        <input v-model="query" type="search" aria-label="Cari nama" placeholder="Cari dalam folder" />
        <select v-model="order" aria-label="Urutkan">
          <option value="name">Nama A–Z</option>
          <option value="modified">Terbaru</option>
          <option value="size">Terbesar</option>
        </select>
        <button :aria-pressed="grid" aria-label="Kisi" @click="grid=true"><LayoutGrid /></button>
        <button :aria-pressed="!grid" aria-label="Daftar" @click="grid=false"><List /></button>
        <button @click="load">Muat ulang</button>
      </div>
      <p v-if="status" role="status">{{ status }}</p>
      <p v-else-if="!visible.length">{{ query ? 'Tidak ada hasil.' : 'Tidak ada entri yang terlihat.' }}</p>
      <p v-if="truncated">Hanya 128 entri pertama yang diperiksa. Pencarian dan urutan berlaku pada hasil ini.</p>
      <FileActions v-if="!status && drive?.write" :key="path.join('/')" :drive="drive" :path="path" @changed="load" />
      <div :class="{ grid }">
        <div v-for="item in visible" :key="item.name" class="entry" :class="{chosen:selected===item}">
          <button class="name" @click="item.directory ? visit([...path,item.name]) : inspect(item,$event)">
            <component :is="item.directory ? Folder : File" />{{ item.name }}
          </button>
          <small>{{ size(item) }}</small>
          <small>{{ date(item) }}</small>
          <button @click="inspect(item,$event)">Detail</button>
        </div>
      </div>
      </div>
      <div v-if="selected" ref="detail" class="detail" role="region" aria-label="Detail entri" tabindex="-1" @keydown.esc="closeDetail">
        <button @click="closeDetail">Tutup</button>
        <component :is="selected.directory ? Folder : File" />
        <strong>{{ selected.name }}</strong>
        <small>{{ size(selected) }} · Diubah {{ date(selected) }}</small>
        <FileActions v-if="drive" :key="selected.name" :drive="drive" :path="path" :item="selected" @changed="load" />
      </div>
      <div v-else class="detail empty"><strong>Details</strong><Folder/>Pilih berkas untuk melihat detail.</div>
    </section>
  </div>
</template>

<style scoped>
.shelves { max-width: 1240px; padding: 0 16px; margin: auto }
.location { display: flex; flex-wrap: wrap; align-items: center; gap: 12px }
.location strong { font-size: 19px }
.location span { color: #54634d }
.location button { margin-left: auto }
button, input, select { font: inherit; color: inherit; min-width: 0; padding: 10px; background: var(--lime); border: 0; border-radius: 12px; overflow-wrap: anywhere }
nav, .tools, .entry, .detail { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 12px 0 }
nav button:disabled { background: transparent }
nav button:disabled:has(svg) { opacity: .4 }
svg { display: block; width: 20px; height: 20px; flex-shrink: 0 }
input { flex: 1 1 180px; background: white; border: 1px solid var(--line) }
.tools [aria-pressed=true] { outline: 2px solid #66843c }
.entry, .detail { background: var(--glass); padding: 12px; border-radius: 14px; overflow-wrap: anywhere }
.name { display: flex; align-items: center; gap: 10px; flex: 1 1 180px; background: transparent; text-align: left; font-weight: 600 }
.grid { display:grid; gap:8px; grid-template-columns:repeat(auto-fill,minmax(min(100%,136px),1fr)) }
.grid .entry { margin:0; flex-direction:column; min-width:0; text-align:center; background:transparent; padding:6px }
.grid .entry:is(:hover,.chosen),.chosen { background:var(--glass); box-shadow:var(--shadow) }
.grid .name { flex:none; flex-direction:column; text-align:center; width:100% }
.grid .name svg,.detail > svg { width:46px; height:46px; stroke-width:1.3; color:#55748b; fill:#e9f3fb }
.grid .name .lucide-folder,.detail > .lucide-folder { color:#cb792e; fill:#ffd595 }
.grid small { display:none }
.locations { display:none }
.detail { flex-direction:column; text-align:center; gap:14px }
.detail > button { align-self:flex-end }
.detail :deep(*) { min-width:0; max-width:100% }
.files { min-width:0 }
@media(max-width:959px) {
  .browser { display:flex; flex-direction:column }
  .detail { order:-1 }
}
@media(min-width:960px) {
  .browser { display:grid; grid-template-columns:180px minmax(0,1fr); gap:18px; align-items:start }
  .browser:has(.detail) { grid-template-columns:180px minmax(0,1fr) 295px }
  .locations { display:grid; gap:6px; padding:18px 12px 18px 0; border-right:1px solid var(--line) }
  .locations button { display:flex; align-items:center; gap:8px; text-align:left; background:transparent }
  .locations button:is(:hover,[aria-current]) { background:var(--lime) }
  .detail { position:sticky; top:14px }
}
a { text-decoration: underline }
#content .shelves { max-width:none; padding:0 10px }
.shelves > nav { display:inline-flex; max-width:100%; margin:0 0 8px }
.location { display:inline-flex; float:right; margin-bottom:8px }
.browser,.shelves :deep(.drives) { clear:both }
.files { background:white; padding:14px; min-height:55vh }
.detail { background:transparent; border-left:1px solid var(--line); border-radius:0; margin:0 }
.grid .entry { gap:2px }
.grid .name { font-size:12px }
.grid .entry > button:last-child { background:transparent; color:#64795c; padding:4px }
@media(max-width:959px) {
  .empty { display:none }
  .locations { display:flex; align-items:center; gap:6px; flex-wrap:wrap }
  .locations button { display:flex; align-items:center; gap:5px; max-width:100% }
  .grid { grid-template-columns:repeat(3,minmax(0,1fr)) }
  .files { padding:8px }
  .location { float:none; display:flex }
}
</style>
