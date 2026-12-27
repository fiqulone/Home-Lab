<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RefreshCw, Search } from '@lucide/vue'
import AppLogo from '../components/AppLogo.vue'
import { account } from '../api/access'
import DatabaseTools from './DatabaseTools.vue'
import { connections, engines, objects, probe, register, type Connection } from '../api/database'

const items = ref<Connection[]>([])
const query = ref('')
const busy = ref('')
const error = ref('')
const checked = ref<Record<string,string>>({})
const catalog = ref<Awaited<ReturnType<typeof objects>>>()
const selected = ref('')
async function browse(item:Connection) {
  if (busy.value) return
  selected.value = busy.value = item.id
  catalog.value = undefined
  error.value = ''
  try { catalog.value = await objects(item.id) }
  catch { error.value = 'Katalog tidak tersedia. Periksa izin dan target koneksi.' }
  finally { busy.value = '' }
}
const visible = computed(() => items.value.filter(item =>
  `${item.id} ${item.engine}`.includes(query.value.trim().toLowerCase())))

async function load() {
  busy.value = '*'
  selected.value = ''
  error.value = ''
  items.value = []
  checked.value = {}
  try {
    items.value = await connections()
  } catch {
    error.value = 'Registri tidak tersedia. Periksa worker database dan konfigurasi lokal.'
  } finally {
    busy.value = ''
  }
}
async function check(item:Connection, save=false) {
  if (busy.value) return
  busy.value = item.id
  selected.value = ''
  error.value = ''
  delete item.online
  delete checked.value[item.id]
  try {
    const result = await (save ? register : probe)(item.id)
    Object.assign(item,result)
    checked.value[item.id] = new Date().toLocaleTimeString('id-ID')
  } catch {
    error.value = save ? 'Pendaftaran gagal. Periksa koneksi, izin kelola dan verifikasi ulang di Security.' : 'Pemeriksaan gagal. Muat ulang daftar koneksi.'
  } finally {
    busy.value = ''
  }
}
onMounted(load)
</script>

<template>
  <div class="vaults">
    <div class="heading">
      <label><Search :size="18"/><input v-model="query" type="search" aria-label="Cari koneksi" placeholder="Search databases"></label>
      <button :disabled="!!busy" @click="load"><RefreshCw :size="16"/> Muat ulang</button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="busy==='*'" role="status">Memuat koneksi…</p>
    <p v-else-if="!visible.length && !error">{{ items.length ? 'Tidak ada hasil pencarian.' : 'Belum ada koneksi dengan izin baca.' }}</p>
    <div v-for="sqlite in [false,true]" :key="String(sqlite)" class="cards">
      <h2>{{ sqlite ? 'SQLite files' : 'Database servers' }}</h2>
      <article v-for="item in visible.filter(i=>(i.engine==='sqlite')===sqlite)" :key="item.id">
        <div class="engine"><AppLogo :id="item.engine"/>{{ engines[item.engine] }}</div>
        <h2>{{ item.id }}</h2>
        <p>{{ item.registered ? 'Terdaftar' : 'Belum terdaftar' }}</p>
        <p role="status">{{ busy===item.id ? 'Memeriksa…' : item.online===undefined ? 'Belum diuji' : item.online ? 'Terhubung' : 'Tidak terhubung' }} {{ checked[item.id] }}</p>
        <button :disabled="!!busy" @click="check(item)">Uji koneksi</button>
        <button v-if="item.registered" :disabled="!!busy" @click="browse(item)">Lihat objek</button>
        <div v-if="selected===item.id && catalog">
          <h3>{{ item.engine==='redis'?'Key':item.engine==='mongodb'?'Koleksi':'Tabel dan view' }}</h3>
          <p v-if="!catalog.objects.length">Tidak ada objek yang terlihat.</p>
          <ul><li v-for="(name,i) in catalog.objects" :key="i">{{ name }}</li></ul>
          <p v-if="catalog.truncated">Hasil dibatasi.</p>
          <DatabaseTools :item="item" :objects="catalog.objects"/>
        </div>
        <button v-if="account?.role==='administrator' && !item.registered && item.online" :disabled="!!busy" @click="check(item,true)">Daftarkan</button>
      </article>
    </div>
  </div>
</template>

<style scoped>
.vaults { max-width:1080px; margin:auto; padding:0 18px 32px; overflow-wrap:anywhere }
.heading,.engine,label,button { display:flex; align-items:center; gap:10px; flex-wrap:wrap }
.heading { justify-content:space-between }
label,article,button { background:var(--glass); border:1px solid var(--line); border-radius:16px; padding:12px }
label { max-width:360px; flex-wrap:nowrap; margin:18px 0 }
input { width:100%; min-width:0; background:transparent; border:none; font:inherit }
.cards { display:grid; grid-template-columns:minmax(0,1fr) }
article { padding:16px 0; border:0; border-bottom:1px solid var(--line); border-radius:0; background:transparent; display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; align-items:center }
article > :is(h2,p) { margin:0; font-size:14px }
article > div:not(.engine) { grid-column:1/-1; padding:16px; border-radius:16px; background:var(--glass) }
@media(min-width:900px) {
  article { grid-template-columns:1fr 1.2fr .9fr 1.3fr auto auto }
}
.engine { font-weight:650; color:#476329 }
button { display:inline-flex; margin:3px; font-weight:600; background:var(--lime) }
button:disabled { opacity:.55 }
[role=alert] { color:#9b341c }
.cards > h2 { border-bottom:1px solid var(--line); padding-bottom:10px; margin-bottom:0 }
.engine { color:var(--ink); --logo:36px }
label,button { border-radius:9px; padding:8px 10px; background:transparent }
label { width:min(350px,100%) }
article { padding:10px 0 }
article > h2 { font-size:12px; font-weight:500; color:#607258 }
@media(max-width:680px) {
  .heading { justify-content:flex-end }
  label { margin:5px 0; max-width:none; width:100% }
  article { grid-template-columns:1fr auto auto; gap:4px }
  .engine { --logo:28px; gap:5px; flex-wrap:nowrap }
  article > h2 { grid-row:2; grid-column:1; overflow-wrap:anywhere }
  article > p { font-size:10px }
  #content article > button { font-size:11px; padding:6px; margin:0 }
}
</style>
