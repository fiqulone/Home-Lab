<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ArrowUpRight, Search, X } from '@lucide/vue'
import AppLogo from '../components/AppLogo.vue'
import { useRoute } from 'vue-router'
import { installed, available } from '../api/deploy'
import { catalog, type Kit } from '../api/catalog'
import { account } from '../api/access'
import ContainerEditor from '../components/ContainerEditor.vue'
import InstalledApps from '../components/InstalledApps.vue'

const editor = ref<Kit | null>()
const item = ref<Kit>()
const preview = ref<HTMLDialogElement>()
async function show(kit:Kit) {
  item.value = kit
  await nextTick()
  preview.value?.showModal()
}

const items = ref<Awaited<ReturnType<typeof catalog>>>([])
const loading = ref(true)
const failed = ref(false)
const initial = useRoute().query.search
const query = ref(typeof initial==='string' ? initial : '')
const visible = computed(() => items.value.filter(item => `${item.name} ${item.category}`.toLowerCase().includes(query.value.trim().toLowerCase())))
const groups = computed(() => Array.from(new Set(visible.value.map(item=>item.category)), name=>({
  name, items:visible.value.filter(item=>item.category===name)
})))
const running = computed(()=>new Set(available.value ? installed.value.filter(i=>i.status==='online').map(i=>i.draft.template) : []))
async function load() {
  loading.value = true
  failed.value = false
  try {
    items.value = await catalog()
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
onMounted(load)
</script>

<template>
  <div class="catalog">
    <ContainerEditor v-if="editor !== undefined && account?.role==='administrator'" :kit="editor" :items="items" @close="editor=undefined" />
    <template v-else>
    <div class="heading">
      <label><Search :size="16" /><input v-model="query" type="search" placeholder="Search applications" aria-label="Cari aplikasi" /></label>
      <button v-if="items.length && account?.role==='administrator'" class="manual" @click="editor=null"><img src="../assets/icons/container.svg" width="22" alt="">Install Manual Container</button>
      <small v-if="items.length" role="status">{{ visible.length }} apps</small>
    </div>
    <InstalledApps v-if="account?.role==='administrator' && installed.length" />
    <p v-if="loading" role="status">Memuat katalog…</p>
    <p v-else-if="failed" role="alert">Katalog tidak tersedia. <button @click="load">Coba lagi</button></p>
    <p v-else-if="!items.length" role="status">Katalog masih kosong.</p>
    <template v-else>
      <div class="groups">
      <section v-for="group in groups" :key="group.name">
      <h2>{{ group.name }} <small>({{ group.items.length }})</small></h2>
      <div class="cards">
        <details v-for="kit in group.items" :key="kit.id" name="catalog">
          <summary aria-haspopup="dialog" @click.prevent="show(kit)">
            <span class="icon" :class="{running:running.has(kit.id)}"><AppLogo :id="kit.id"/></span>
            <strong>{{ kit.name }}</strong>
          </summary>
        </details>
      </div>
      </section>
      </div>
      <dialog ref="preview" aria-labelledby="app-name" @close="item=undefined">
        <template v-if="item">
          <header><strong id="app-name">{{ item.name }}</strong><button aria-label="Tutup" @click="preview?.close()"><X/></button></header>
          <div class="metadata">
            <div class="identity"><AppLogo :id="item.id"/><strong>{{ item.category }} · {{ item.name }}</strong></div>
            <p>{{ item.status === 'observed' ? item.version : 'Image belum dikonfirmasi' }} · Deploy terbatas pada Adminer yang disetujui operator.</p>
            <template v-if="item.status === 'observed'">
              <a :href="item.registry" target="_blank" rel="noopener noreferrer">{{ item.image }} <ArrowUpRight :size="14" /></a>
              <p>Linux · {{ item.architectures.join(', ') }}</p>
              <code>{{ item.digest }}</code>
            </template>
            <p v-if="!item.sources.length">Sumber dan lisensi belum dikonfirmasi.</p>
            <p v-for="source in item.sources" :key="source.url">
              <a :href="source.url" target="_blank" rel="noopener noreferrer">{{ source.url.slice(19) }} <ArrowUpRight :size="14" /></a>
              <small>Lisensi proyek: {{ source.license || 'perlu ditinjau' }}</small>
            </p>
          </div>
          <footer v-if="item.status==='observed' && account?.role==='administrator'">
            <button class="manual" @click="editor=item; preview?.close()">Edit template</button>
          </footer>
        </template>
      </dialog>
      <button v-if="!visible.length" @click="query=''">Hapus filter</button>
    </template>
    </template>
  </div>
</template>

<style scoped>
.catalog { max-width: 1120px; padding: 0 18px 32px; margin: auto }
.heading,label,summary,.manual { display:flex; align-items:center; gap:8px }
.heading { padding:6px 0 13px; border-bottom:1px solid var(--line) }
.heading small { margin-left:auto }
label { color:#758668; width:148px; min-width:0; padding:8px }
label svg { flex:none }
.groups { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:0 34px; align-items:start }
.groups section { border-bottom:1px solid var(--line); padding-bottom:15px }
.groups h2 { margin:16px 0 7px }
button { padding:10px 14px; border-radius:10px }
input { font: inherit; color: inherit; background: transparent; border: none; min-width: 0 }
#content .catalog .manual { background:#fff0dc; border:1px solid #ffbb78; color:#a6490a; font-weight:700; white-space:nowrap; font-size:12px }
dialog { width:min(460px,calc(100vw - 34px)); max-width:none; padding:0; border:1px solid var(--line); border-radius:16px; color:var(--ink); overflow-wrap:anywhere }
dialog::backdrop { background:#1d302327; backdrop-filter:blur(3px) }
dialog header,dialog footer { padding:14px 18px; font-size:15px; justify-content:space-between }
dialog header button { display:grid; place-items:center; padding:3px }
dialog footer { border-top:1px solid var(--line); justify-content:flex-end }
.identity { display:flex; align-items:center; gap:16px; --logo:50px; font-size:14px }
dialog code { display:block; background:#eff5e7; padding:12px; border-radius:10px }
@media(prefers-reduced-motion:no-preference) {
  dialog[open] { animation:preview-in .22s ease-out }
}
@keyframes preview-in { from { opacity:0; transform:scale(.97) translateY(6px) } }
.cards { display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:12px; align-items:start }
details { overflow-wrap:anywhere; min-width:0; border-radius:12px }
details:hover,details[open] { background:var(--glass); border-color:var(--line) }
details[open] { grid-column:1/-1 }
summary { cursor:pointer; padding:8px 2px; min-height:115px; flex-direction:column; justify-content:center; text-align:center; font-size:12px }
.icon { position:relative; --logo:66px }
.icon::after { content:""; position:absolute; width:5px; height:5px; right:0; bottom:0; background:#b5c0aa; border-radius:50% }
.running::after { background:#8cb52b }
small { font-size:12px; font-weight:400; color:#718563 }
@media(max-width:950px) { .groups { grid-template-columns:minmax(0,1fr) } }
@media(max-width:680px) {
  .heading { padding-top:2px; gap:5px }
  .heading small { display:none }
  label { width:108px }
  #content .catalog .manual { font-size:11px; padding:8px; gap:4px }
  .cards { grid-template-columns:repeat(3,minmax(0,1fr)); gap:6px }
  .icon { --logo:54px }
  summary { min-height:88px; font-size:11px; padding:4px 0 }
  .groups h2 { margin:14px 0 4px }
  .groups section { padding-bottom:18px }
  label { padding-inline:6px; gap:5px }
  #content .catalog input { font-size:11px }
}
.metadata { border-top: 1px solid var(--line); padding: 14px }
a { text-decoration: underline }
</style>
