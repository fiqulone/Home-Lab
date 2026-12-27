<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { controls, interfaces, networkStatus, type Links, type Preferences, type Status } from '../api/profile'
import './profile.css'

const links = ref<Links>()
const status = ref<Status>()
const preferences = ref<Preferences>()
const selection = ref('auto')
const timestamp = ref('')
const busy = ref(false)
const message = ref('')
const visible = computed(()=>links.value?.items.filter(item=>links.value?.name==='auto'||item.name===links.value?.name))
async function load(save=false) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    if (save && links.value) {
      links.value = await interfaces({name:selection.value,revision:links.value.revision})
      message.value = 'Pilihan pemantauan tersimpan.'
    } else {
      const [list,info,settings] = await Promise.all([interfaces(),networkStatus(),controls()])
      links.value = list
      selection.value = list.name
      status.value = info
      preferences.value = settings.preferences
      timestamp.value = new Date().toLocaleString(settings.preferences.locale,{timeZone:settings.preferences.timezone})
    }
  } catch {
    message.value = 'Periksa izin dan verifikasi ulang di Security. Muat ulang untuk memeriksa konfigurasi terakhir.'
  } finally { busy.value = false }
}
onMounted(()=>load())
</script>

<template>
  <section class="profile-page">
    <p role="status">{{ message }}</p>
    <template v-if="status && links && preferences">
      <div class="profile-grid">
        <article>
          <h2>LAN connection</h2>
          <template v-for="item in visible" :key="item.name">
            <p>Interface <strong>{{ item.name }}</strong></p>
            <p>IP address <strong>{{ item.addresses.join(', ') || '—' }}</strong></p>
            <p>Status <strong>{{ item.up?'Aktif':'Nonaktif' }}</strong></p>
          </template>
          <p v-if="!visible?.length">Tidak ada antarmuka yang terlihat.</p>
        </article>
        <article>
          <h2>Akses panel</h2>
          <p>Origin <strong>{{ status.origin }}</strong></p>
          <p>Akses <strong>{{ status.access }}</strong></p>
          <p>Port Docker <strong>{{ status.available ? status.ports.join(', ') || 'Tidak ada port terpublikasi.' : 'Inventaris port tidak tersedia.' }}</strong></p>
        </article>
        <form @submit.prevent="load(true)">
          <h2>Pemantauan</h2>
          <label>Antarmuka<select v-model="selection">
            <option value="auto">Semua antarmuka</option>
            <option v-for="item in links.items" :key="item.name" :disabled="!item.up || !item.addresses.length" :value="item.name">{{ item.name }}</option>
          </select></label>
          <p>Hanya alamat privat dan loopback ditampilkan. Pilihan ini tidak mengubah akses panel.</p>
          <button :disabled="busy || selection===links.name">Simpan pilihan</button>
        </form>
      </div>
      <p>{{ preferences.alias }} · Inventaris port {{ timestamp }} ({{ preferences.timezone }})</p>
      <p v-if="!links.active" role="alert">Antarmuka tersimpan tidak tersedia. Pilih semua antarmuka untuk kembali.</p>
    </template>
    <p>Verifikasi ulang di <RouterLink to="/shield">Security</RouterLink> sebelum menyimpan.</p>
    <button :disabled="busy" @click="load()">Muat ulang</button>
  </section>
</template>

<style scoped>
.profile-grid { grid-template-columns:repeat(2,minmax(0,1fr)); gap:24px }
.profile-grid :is(article,form) { border:0; border-bottom:1px solid var(--line); padding:16px 0; background:none; border-radius:0 }
article p { display:flex; justify-content:space-between; gap:12px; color:#64735a }
article strong { text-align:right; color:var(--ink) }
form { grid-column:1/-1 }
@media(max-width:680px) { .profile-grid { grid-template-columns:minmax(0,1fr); gap:8px } }
</style>
