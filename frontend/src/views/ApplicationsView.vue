<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import {
  Activity, Archive, ArrowUpRight, Boxes, Cloud, CloudDownload, Database, DatabaseZap,
  Download, FileStack, FolderOpen, Globe, HardDrive, House, KeyRound, Layers, Leaf,
  Lock, Network, PanelTop, Play, Radio, RefreshCw, Router, Search, Server, Shield, ShieldCheck, Table
} from '@lucide/vue'
import { catalog, type Kit } from '../api/catalog'
import { account } from '../api/access'
import ContainerEditor from '../components/ContainerEditor.vue'
import InstalledApps from '../components/InstalledApps.vue'

const editor = ref<Kit | null>()

const icons: Record<string, typeof Cloud> = {
  'layar-rumah': Play, qucloud: Cloud, nextcloud: CloudDownload, syncthing: RefreshCw,
  'paperless-ngx': FileStack, 'filebrowser-quantum': FolderOpen, 'cloudflare-tunnel': Globe,
  'adguard-home': ShieldCheck, 'uptime-kuma': Activity, tailscale: Network, 'network-server': Server,
  'vpn-manager': Lock, 'nginx-proxy-manager': Router, 'pi-hole': Shield, 'aria2-ariang': Download,
  qbittorrent: Radio, 'jdownloader-2': Archive, mariadb: Database, mysql: HardDrive,
  postgresql: DatabaseZap, redis: Layers, mongodb: Leaf, adminer: Table, phpmyadmin: PanelTop,
  'pgadmin-4': Boxes, 'home-assistant': House, vaultwarden: KeyRound
}
const items = ref<Awaited<ReturnType<typeof catalog>>>([])
const loading = ref(true)
const failed = ref(false)
const query = ref('')
const category = ref('')
const categories = computed(() => [...new Set(items.value.map(item => item.category))])
const visible = computed(() => items.value.filter(item =>
  (!category.value || category.value === item.category) &&
  item.name.toLowerCase().includes(query.value.trim().toLowerCase())))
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
      <h1>Applications</h1>
      <button v-if="items.length && account?.role==='administrator'" class="manual" @click="editor=null">Install Manual Container</button>
      <label><Search :size="18" /><input v-model="query" type="search" placeholder="Cari aplikasi" aria-label="Cari aplikasi" /></label>
    </div>
    <InstalledApps v-if="account?.role==='administrator'" />
    <p v-if="loading" role="status">Memuat katalog…</p>
    <p v-else-if="failed" role="alert">Katalog tidak tersedia. <button @click="load">Coba lagi</button></p>
    <p v-else-if="!items.length" role="status">Katalog masih kosong.</p>
    <template v-else>
      <nav aria-label="Kategori aplikasi">
        <button :aria-pressed="!category" @click="category=''">Semua · {{ items.length }}</button>
        <button v-for="name in categories" :key="name" :aria-pressed="name===category" @click="category=name">{{ name }}</button>
      </nav>
      <p role="status">{{ visible.length }} aplikasi · Pilih aplikasi untuk melihat sumber dan versi. Deploy terbatas pada Adminer yang disetujui operator.</p>
      <div class="cards">
        <details v-for="item in visible" :key="item.id" name="catalog">
          <summary>
            <span class="icon"><component :is="icons[item.id] ?? Boxes" /></span>
            <span><strong>{{ item.name }}</strong><small>{{ item.category }} · {{ item.status === 'observed' ? item.version : 'Image belum dikonfirmasi' }}</small></span>
          </summary>
          <div class="metadata">
            <template v-if="item.status === 'observed'">
              <a :href="item.registry" target="_blank" rel="noopener noreferrer">{{ item.image }} <ArrowUpRight :size="14" /></a>
              <p>Linux · {{ item.architectures.join(', ') }}</p>
              <code>{{ item.digest }}</code>
              <button v-if="account?.role==='administrator'" class="manual" @click="editor=item">Edit template</button>
            </template>
            <p v-if="!item.sources.length">Sumber dan lisensi belum dikonfirmasi.</p>
            <p v-for="source in item.sources" :key="source.url">
              <a :href="source.url" target="_blank" rel="noopener noreferrer">{{ source.url.slice(19) }} <ArrowUpRight :size="14" /></a>
              <small>Lisensi proyek: {{ source.license || 'perlu ditinjau' }}</small>
            </p>
          </div>
        </details>
      </div>
      <button v-if="!visible.length" @click="category=''; query=''">Hapus filter</button>
    </template>
    </template>
  </div>
</template>

<style scoped>
.catalog { max-width: 1120px; padding: 0 18px 32px; margin: auto }
.heading, nav, label, summary { display: flex; align-items: center; gap: 10px }
.heading, nav { flex-wrap: wrap; margin-bottom: 16px }
.heading { justify-content: space-between }
label, button, details { background: var(--glass); border: 1px solid var(--line); border-radius: 16px }
label, button { padding: 10px 14px; max-width: 100% }
input { font: inherit; color: inherit; background: transparent; border: none; min-width: 0 }
button[aria-pressed=true] { background: var(--ink); color: white }
.manual { background: var(--lime); font-weight: 650 }
.metadata .manual { display: block; margin-top: 12px }
.cards { display:grid; grid-template-columns:repeat(auto-fill,minmax(min(100%,148px),1fr)); gap:14px; align-items:start }
details { overflow-wrap:anywhere; min-width:0; background:transparent; border-color:transparent }
details:hover,details[open] { background:var(--glass); border-color:var(--line) }
details[open] { grid-column:1/-1 }
summary { cursor:pointer; padding:12px; min-height:115px; flex-direction:column; justify-content:center; text-align:center; border-radius:16px }
.icon { display:grid; place-items:center; width:52px; height:52px; background:var(--lime); border-radius:14px }
.icon svg { width:30px; height:30px }
@media(max-width:520px) { .cards { grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px } }
small { display: block; color: #54634d; margin-top: 4px }
.metadata { border-top: 1px solid var(--line); padding: 14px }
a { text-decoration: underline }
</style>
