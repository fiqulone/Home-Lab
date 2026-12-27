<script setup lang="ts">
import { computed, ref } from 'vue'
import { LayoutGrid, List, HardDrive } from '@lucide/vue'
import ssd from '../assets/ssd.png'
import hdd from '../assets/hdd.png'
import usb from '../assets/usb.png'
import nas from '../assets/nas.png'
import { account } from '../api/access'
import { devices, inventory, register, unregister, volumes, type Drive } from '../api/inventory'

const props = defineProps<{ discover?: boolean; manage?: boolean; root?: boolean }>()
const { items, status, refresh } = inventory(props.discover ? devices : volumes)
const query = ref('')
const sort = ref('uuid')
const grid = ref(true)
const focus = ref('')
const art = (kind:string) => kind==='USB'?usb:kind==='SSD'?ssd:kind==='NAS'?nas:hdd
const current = computed(()=>items.value.find(item=>item.uuid===focus.value))
const visible = computed(() => {
  if (!props.root) return items.value
  const term = query.value.trim().toLowerCase()
  return items.value.filter(d => [d.uuid, d.kind, d.filesystem, labels[d.status]]
    .some(value => value?.toLowerCase().includes(term)))
    .sort((a, b) => sort.value === 'capacity' ? b.capacity - a.capacity : a.uuid.localeCompare(b.uuid))
})
const pending = ref(false)
const message = ref('')
const emit = defineEmits<{ changed: []; open: [drive: Drive] }>()
defineExpose({ refresh })
const size = (n: number) => (n / 2 ** 30).toLocaleString('id-ID', { maximumFractionDigits: 2 }) + ' GiB'
const labels: Record<string, string> = {
  missing: 'Offline', unmounted: 'Belum terpasang', conflict: 'Konflik identitas',
  blocked: 'Diblokir', readonly: 'Hanya baca', mounted: 'Terpasang', needs_check: 'Perlu pemeriksaan'
}

async function change(drive: Drive) {
  const action = props.discover ? 'Daftarkan' : 'Lepas pendaftaran'
  if (!window.confirm(`${action} volume ${drive.uuid}? Data di disk tidak diubah.`)) return
  pending.value = true
  message.value = ''
  try {
    await (props.discover ? register : unregister)(drive.uuid)
    message.value = 'Perubahan tersimpan.'
    await refresh()
    emit('changed')
  } catch {
    message.value = 'Perubahan gagal. Periksa izin volume, autentikasi ulang di Security, lalu muat ulang.'
  } finally {
    pending.value = false
  }
}
</script>

<template>
  <section class="drives" :class="{explorer:root && !manage}">
    <h2>{{ discover ? 'Perangkat terdeteksi' : root?'Volume terdaftar':'Storage' }}</h2>
    <div v-if="root" class="tools">
      <input v-model="query" type="search" aria-label="Cari volume" placeholder="Cari UUID, jenis, format atau status" />
      <select v-model="sort" aria-label="Urutkan volume">
        <option value="uuid">UUID A–Z</option>
        <option value="capacity">Kapasitas terbesar</option>
      </select>
      <button aria-label="Kisi" :aria-pressed="grid" @click="grid = true"><LayoutGrid /></button>
      <button aria-label="Daftar" :aria-pressed="!grid" @click="grid = false"><List /></button>
    </div>
    <div v-if="root && !manage" class="places">
      <strong>Locations</strong><button @click="focus='';query=''"><HardDrive/> Root /</button>
      <strong>Volumes</strong>
      <button v-for="d in items" :key="d.uuid" :aria-pressed="focus===d.uuid" @click="focus=d.uuid"><img :src="art(d.kind)" alt="">{{ d.kind }} · {{ d.filesystem }}</button>
    </div>
    <div class="inventory">
    <p v-if="status" role="status">{{ status }} <button @click="refresh">Muat ulang</button></p>
    <p v-else-if="!items.length">{{ discover ? 'Tidak ada perangkat terdeteksi.' : 'Belum ada volume yang dapat diakses.' }}</p>
    <p v-else-if="!visible.length" role="status">Tidak ada volume yang cocok. <button @click="query = ''">Hapus pencarian</button></p>
    <div :class="{ cards: root && grid }">
    <div v-for="(drive,i) in visible" :key="drive.uuid + ':' + i" class="drive">
      <img :src="art(drive.kind)" alt="">
      <div>
        <strong>{{ drive.kind === 'unknown' ? 'Disk' : drive.kind }} · {{ drive.filesystem || 'Format tidak diketahui' }}</strong>
        <small>{{ drive.uuid || 'UUID tidak tersedia' }}</small>
        <small>{{ labels[drive.status] ?? (drive.mounted ? 'Terpasang' : 'Belum terpasang') }} · Kesehatan: {{ drive.health === 'unknown' ? 'tidak diketahui' : drive.health }}</small>
        <small v-if="drive.reason">Alasan: {{ drive.reason }}</small>
        <template v-if="drive.total && drive.used != null">
          <progress :value="drive.used" :max="drive.total" aria-label="Kapasitas terpakai"/>
          <small>{{ size(drive.used) }} / {{ size(drive.total) }}</small>
        </template>
        <small v-else>{{ drive.capacity ? size(drive.capacity) : 'Kapasitas tidak diketahui' }} · Pemakaian tidak tersedia</small>
      </div>
      <button v-if="root && !manage && drive.browse && ['mounted', 'readonly'].includes(drive.status)" @click="emit('open', drive)">Buka</button>
      <button v-if="manage && account?.role === 'administrator' && drive.eligible" :disabled="pending" @click="change(drive)">
        {{ discover ? 'Daftarkan' : 'Lepas pendaftaran' }}
      </button>
    </div>
    </div>
    <p role="status">{{ message }}</p>
    </div>
    <div v-if="root && !manage" class="properties">
      <strong>Details</strong>
      <img :src="art(current?.kind || '')" alt="">
      <strong>{{ current?.kind || 'Root /' }}</strong>
      <p>{{ current?.uuid || 'Pilih volume untuk melihat detail.' }}</p>
      <p v-if="current">{{ current.filesystem }} · {{ size(current.capacity) }}</p>
      <button v-if="current?.browse && ['mounted','readonly'].includes(current.status)" @click="emit('open',current)">Buka volume</button>
    </div>
  </section>
</template>

<style scoped>
.drives { text-align: left; margin: 24px 0; min-width: 0 }
h2 { font-size: 17px }
.drive { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; padding: 14px 0; border-top: 1px solid var(--line) }
.drive div { flex: 1 1 165px; min-width: 0; overflow-wrap: anywhere }
svg { width: 30px; height: 30px; color: #66843c }
progress { width:100%; appearance:none; border:0; border-radius:10px; overflow:hidden; background:#e4ebdb; height:6px }
progress::-webkit-progress-bar { background:#e4ebdb }
progress::-webkit-progress-value { background:#82a93b; border-radius:10px }
progress::-moz-progress-bar { background:#82a93b; border-radius:10px }
small { display: block; color: #54634d; margin-top: 4px }
button { padding: 9px; background: var(--lime); border-radius: 9px }
.tools { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 16px }
.tools svg { width: 20px; height: 20px; display: block }
.tools button[aria-pressed=true] { outline: 2px solid #66843c }
input, select { font: inherit; color: inherit; background: white; border: 1px solid var(--line); padding: 10px; border-radius: 10px; min-width: 0 }
input { flex: 1 1 260px }
.cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 270px), 1fr)); gap: 12px }
.cards .drive { background: var(--glass); padding: 16px; border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow) }
.drive img { width:62px }
.explorer { display:grid; grid-template-columns:210px minmax(0,1fr) 250px; margin:0; border-top:1px solid var(--line) }
.explorer h2 { grid-column:2; grid-row:1; padding:12px 20px; margin:0; background:white }
.explorer .tools { grid-column:2; grid-row:2; padding:0 20px; background:white; margin:0 }
.explorer .inventory { grid-column:2; grid-row:3; padding:18px; background:white; min-height:48vh }
.places,.properties { grid-row:1/4; padding:16px; overflow-wrap:anywhere }
.places { display:flex; flex-direction:column; gap:6px; border-right:1px solid var(--line) }
.places strong { text-transform:uppercase; font-size:10px; letter-spacing:1.2px; color:#708265; margin:10px 0 }
.places button { display:flex; gap:8px; align-items:center; font-size:12px; background:transparent; font-weight:650 }
.places button:first-of-type { background:#ffebd6; color:#b65310 }
.places button[aria-pressed=true] { background:var(--lime) }
.places img,.places svg { width:24px; height:24px }
.properties { grid-column:3; border-left:1px solid var(--line) }
.properties img { display:block; width:100%; object-fit:contain; padding:36px; height:140px; margin:20px 0; background:#eef4e4; border-radius:12px }
.explorer .cards .drive { border:0; box-shadow:none; padding:6px; flex-direction:column; text-align:center; gap:6px }
.explorer .cards .drive div { flex:auto; width:100% }
@media(max-width:950px){
  .explorer { display:flex; flex-direction:column }
  .places { flex-direction:row; flex-wrap:wrap; padding:8px 0; border:0 }
  .places strong { display:none }
  .explorer .tools { order:-1; padding:8px; flex-wrap:wrap }
  .explorer .inventory { min-height:100px; padding:12px }
  .properties:not(:has(button)) { display:none }
  .explorer .cards { grid-template-columns:repeat(2,minmax(0,1fr)) }
  .explorer .tools input { flex:1 1 110px }
  .explorer .tools select { max-width:88px }
  .explorer .tools button { padding:6px }
  .properties { border:0 }
}
</style>
