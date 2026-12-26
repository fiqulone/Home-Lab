<script setup lang="ts">
import { computed, ref } from 'vue'
import { Database, HardDrive, Usb, LayoutGrid, List } from '@lucide/vue'
import { account } from '../api/access'
import { devices, inventory, register, unregister, volumes, type Drive } from '../api/inventory'

const props = defineProps<{ discover?: boolean; manage?: boolean; root?: boolean }>()
const { items, status, refresh } = inventory(props.discover ? devices : volumes)
const query = ref('')
const sort = ref('uuid')
const grid = ref(true)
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
  <section class="drives">
    <h2>{{ discover ? 'Perangkat terdeteksi' : 'Volume terdaftar' }}</h2>
    <div v-if="root" class="tools">
      <input v-model="query" type="search" aria-label="Cari volume" placeholder="Cari UUID, jenis, format atau status" />
      <select v-model="sort" aria-label="Urutkan volume">
        <option value="uuid">UUID A–Z</option>
        <option value="capacity">Kapasitas terbesar</option>
      </select>
      <button aria-label="Kisi" :aria-pressed="grid" @click="grid = true"><LayoutGrid /></button>
      <button aria-label="Daftar" :aria-pressed="!grid" @click="grid = false"><List /></button>
    </div>
    <p v-if="status" role="status">{{ status }} <button @click="refresh">Muat ulang</button></p>
    <p v-else-if="!items.length">{{ discover ? 'Tidak ada perangkat terdeteksi.' : 'Belum ada volume yang dapat diakses.' }}</p>
    <p v-else-if="!visible.length" role="status">Tidak ada volume yang cocok. <button @click="query = ''">Hapus pencarian</button></p>
    <div :class="{ cards: root && grid }">
    <div v-for="(drive,i) in visible" :key="drive.uuid + ':' + i" class="drive">
      <component :is="drive.kind === 'USB' ? Usb : drive.kind === 'SSD' ? Database : HardDrive" />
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
  </section>
</template>

<style scoped>
.drives { text-align: left; margin: 24px 0; min-width: 0 }
h2 { font-size: 17px }
.drive { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; padding: 14px 0; border-top: 1px solid var(--line) }
.drive div { flex: 1 1 165px; min-width: 0; overflow-wrap: anywhere }
svg { width: 30px; height: 30px; color: #66843c }
progress { width: 100%; accent-color: #8cae35; height: 9px }
small { display: block; color: #54634d; margin-top: 4px }
button { padding: 9px; background: var(--lime); border-radius: 9px }
.tools { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 16px }
.tools svg { width: 20px; height: 20px; display: block }
.tools button[aria-pressed=true] { outline: 2px solid #66843c }
input, select { font: inherit; color: inherit; background: white; border: 1px solid var(--line); padding: 10px; border-radius: 10px; min-width: 0 }
input { flex: 1 1 260px }
.cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 270px), 1fr)); gap: 12px }
.cards .drive { background: var(--glass); padding: 16px; border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow) }
</style>
