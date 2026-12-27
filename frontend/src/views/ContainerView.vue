<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { RefreshCw } from '@lucide/vue'
import AppLogo from '../components/AppLogo.vue'
import { catalog, type Kit } from '../api/catalog'
import { active, containers, current, inspect, launch, logs, pending, type Container, type Lifecycle } from '../api/deploy'
const templates = ref<Kit[]>([])
onMounted(async()=>{
  try { templates.value = await catalog() } catch { templates.value = [] }
})

const items = ref<Container[]>([])
const selected = ref<Container>()
const lines = ref<string[]>([])
const tab = ref<'inspect'|'logs'>('inspect')
const busy = ref(false)
const error = ref('')
const confirm = ref(false)
const typed = ref('')
let version = 0

async function refresh(name = selected.value?.draft.name, view = tab.value) {
  const id = ++version
  busy.value = true
  error.value = ''
  confirm.value = false
  typed.value = ''
  tab.value = view
  lines.value = []
  try {
    const list = await containers()
    if (id !== version) return
    items.value = list
    const item = list.find(i => i.draft.name === name)
    selected.value = item
    if (!item) return
    if (view === 'inspect') {
      const detail = await inspect(item.draft.name)
      if (id === version) selected.value = detail
    } else {
      const result = await logs(item.draft.name)
      if (id !== version) return
      if (result.revision !== item.revision) throw new Error()
      lines.value = result.logs ?? []
    }
  } catch {
    if (id !== version) return
    selected.value = undefined
    items.value = []
    error.value = 'Data container tidak tersedia. Periksa worker dan izin baca, lalu muat ulang.'
  } finally {
    if (id === version) busy.value = false
  }
}

async function run(action:Lifecycle) {
  const item = selected.value
  if (!item || busy.value || (action === 'remove' && !confirm.value)) return
  if (action==='purge' && (!confirm.value || typed.value!==item.draft.name || item.status!=='stopped')) return
  const confirmation = action==='purge' ? typed.value : undefined
  typed.value=''
  confirm.value = false
  error.value = ''
  try {
    await launch(action,item.draft,item.revision,confirmation)
  } catch {
    error.value = 'Operasi ditolak. Periksa izin kelola dan verifikasi ulang di Security.'
  }
}
watch(() => current.value?.state, state => {
  if (state && !active(current.value)) void refresh()
})
onMounted(() => refresh())
onUnmounted(() => { version++ })
</script>

<template>
  <div class="containers">
    <div class="heading">
      <h1>Containers</h1>
      <button :disabled="busy" @click="refresh()"><RefreshCw :size="16" /> Muat ulang</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy" role="status">Membaca Docker…</p>
    <p v-else-if="!items.length && !error">Belum ada container terkelola dengan izin baca.</p>
    <div class="grid">
      <div class="list">
        <div class="columns"><strong>Name</strong><strong>Port</strong><strong>Status</strong><strong>Action</strong></div>
        <button v-for="item in items" :key="item.revision" :aria-pressed="selected?.revision===item.revision" @click="refresh(item.draft.name,'inspect')">
          <strong><AppLogo :id="item.draft.template || item.draft.image.split('/').pop() || item.draft.name"/>{{ item.draft.name }}</strong><small>{{ item.draft.ports?.[0]?.host ?? '—' }}</small><span :class="{online:item.status==='online'}">{{ item.status }}</span><b>Inspect</b>
        </button>
        <template v-if="!selected && !busy">
          <RouterLink v-for="kit in templates.filter(k=>!items.some(i=>i.draft.template===k.id))" :key="kit.id" :to="{path:'/kits',query:{search:kit.name}}">
            <strong><AppLogo :id="kit.id"/>{{ kit.name }}</strong><small>—</small><span>Catalog</span><b>View</b>
          </RouterLink>
        </template>
      </div>
      <article v-if="selected">
        <h2>{{ selected.draft.name }}</h2>
        <p>{{ selected.draft.image }}</p>
        <button :aria-pressed="tab==='inspect'" @click="refresh(selected.draft.name,'inspect')">Inspect</button>
        <button :aria-pressed="tab==='logs'" @click="refresh(selected.draft.name,'logs')">Logs</button>
        <template v-if="tab==='logs'">
          <p>Maksimal 50 entri. Hanya waktu dan kategori ditampilkan.</p>
          <pre v-if="!busy">{{ lines.join('\n') || 'Belum ada log.' }}</pre>
        </template>
        <dl v-else-if="selected.runtime">
          <dt>Status</dt><dd>{{ selected.runtime.state }} · {{ selected.status }}</dd>
          <dt>Mulai</dt><dd>{{ selected.runtime.started }}</dd>
          <dt>Restart</dt><dd>{{ selected.runtime.restarts }}</dd>
          <dt>CPU</dt><dd>{{ selected.runtime.cpu || '—' }}</dd>
          <dt>RAM</dt><dd>{{ selected.runtime.memory || '—' }}</dd>
          <dt>Jaringan</dt><dd>{{ selected.runtime.network || '—' }}</dd>
          <dt>PID</dt><dd>{{ selected.runtime.pids || '—' }}</dd>
          <dt>TCP</dt><dd>127.0.0.1:{{ selected.draft.ports[0]?.host }} → 8080</dd>
          <dt>Digest</dt><dd>{{ selected.draft.digest }}</dd>
        </dl>
        <fieldset :disabled="busy || pending || active(current) || selected.status==='unknown'">
          <button v-if="selected.status==='stopped'" @click="run('start')">Start</button>
          <template v-else>
            <button @click="run('restart')">Restart</button>
            <button @click="run('stop')">Stop</button>
          </template>
          <button v-if="selected.status==='stopped' && !confirm" class="danger" @click="confirm=true">Remove</button>
          <div v-if="confirm">
            <p>Hapus container {{ selected.draft.name }} dan konfigurasi aktif? Direktori data tetap disimpan.</p>
            <button class="danger" @click="run('remove')">Ya, hapus container</button>
            <p>Hapus permanen juga menghapus semua data lokal aplikasi dan jaringan khususnya. Backup dan database eksternal tetap ada. Tindakan ini tidak dapat dibatalkan.</p>
            <label>Ketik {{ selected.draft.name }} untuk menghapus permanen
              <input v-model="typed" autocomplete="off" :maxlength="48">
            </label>
            <button class="danger" :disabled="typed!==selected.draft.name" @click="run('purge')">Hapus permanen</button>
            <button @click="confirm=false;typed=''">Batal</button>
          </div>
        </fieldset>
      </article>
    </div>
  </div>
</template>

<style scoped>
.containers { max-width:1080px; margin:auto; padding:0 18px 32px; overflow-wrap:anywhere }
.heading,.list button,button { display:flex; align-items:center; gap:8px }
.heading { justify-content:space-between; flex-wrap:wrap }
.grid { display:grid; grid-template-columns:minmax(230px,1fr) minmax(0,2fr); gap:18px; margin-top:18px }
button,article { border-radius:16px; border:1px solid var(--line); background:var(--glass); padding:12px }
button { display:inline-flex; margin:3px; font-weight:600 }
button[aria-pressed=true] { background:var(--lime) }
button:disabled { opacity:.55 }
.grid:not(:has(article)) { grid-template-columns:minmax(0,1fr) }
.list { min-width:0 }
.list button { width:100%; margin:0; text-align:left; border:0; border-bottom:1px solid var(--line); border-radius:0; min-height:58px; background:transparent }
.list button:hover,.list button[aria-pressed=true] { background:var(--lime) }
.list small { font-weight:500; color:#52644b }
.grid:has(article) .list small { display:none }
.list svg { flex-shrink:0; color:#588053 }
.list span::before { content:''; display:inline-block; width:8px; height:8px; border-radius:50%; margin-right:6px; background:#a4aa9f }
.list span.online::before { background:#498047 }
@media(max-width:620px){ .list small { display:none } }
.list span { margin-left:auto; font-size:12px }
article { padding:20px; min-width:0 }
h2 { margin:0 }
dl { display:grid; grid-template-columns:auto minmax(0,1fr); gap:12px; font-size:14px }
dd { margin:0; font-weight:600 }
pre { white-space:pre-wrap; max-height:310px; overflow:auto; padding:14px; border-radius:12px; background:#1e3027; color:#effadb }
fieldset { border:none; padding:12px 0 0; min-width:0; border-top:1px solid var(--line) }
.danger,[role=alert] { color:#9b341c }
@media(max-width:720px){.grid{grid-template-columns:minmax(0,1fr)} article{padding:14px}}
#content .heading h1 { font-size:19px; margin:0 }
.grid:not(:has(article)) { max-width:1000px }
.list :is(.columns,button,a) { display:grid; grid-template-columns:43fr 18fr 21fr 18fr; align-items:center; gap:6px; padding:10px; border-bottom:1px solid var(--line); font-size:12px; min-height:62px }
.list .columns { min-height:40px; background:#edf2e6; border-radius:10px 10px 0 0; color:#607258 }
.list strong { display:flex; gap:10px; align-items:center; min-width:0 }
.list :is(b,strong:last-child) { justify-self:end }
.list b { background:white; padding:7px; border:1px solid var(--line); border-radius:8px }
.list span { margin:0; color:#64765c }
.list a:hover { background:var(--lime) }
.grid:has(article) .list :is(small,b,.columns) { display:none }
.grid:has(article) .list button { grid-template-columns:1fr auto }
@media(max-width:680px) {
  .list { --logo:22px }
  .list :is(.columns,a,button) { padding:6px 3px; gap:4px; grid-template-columns:40fr 15fr 24fr 21fr }
  .list :is(strong,small,b,span) { font-size:10px; gap:4px }
  .list small { display:block }
}
</style>
