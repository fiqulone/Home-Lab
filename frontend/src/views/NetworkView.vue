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
    <header><h1>Network</h1><button :disabled="busy" @click="load()">Muat ulang</button></header>
    <p role="status">{{ message }}</p>
    <template v-if="status && links && preferences">
      <p>{{ preferences.alias }} · Inventaris port {{ timestamp }} ({{ preferences.timezone }})</p>
      <div class="profile-grid">
        <article>
          <h2>Akses panel</h2>
          <p>{{ status.origin }}</p><strong>{{ status.access }}</strong>
          <h3>Port terpublikasi Docker</h3>
          <p>{{ status.available ? status.ports.join(', ') || 'Tidak ada port terpublikasi.' : 'Inventaris port tidak tersedia.' }}</p>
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
        <article v-for="item in visible" :key="item.name">
          <header><h2>{{ item.name }}</h2><strong>{{ item.up?'Aktif':'Nonaktif' }}</strong></header>
          <p v-for="ip in item.addresses" :key="ip">{{ ip }}</p>
          <p v-if="!item.addresses.length">Tidak ada alamat privat.</p>
        </article>
      </div>
      <p v-if="!links.active" role="alert">Antarmuka tersimpan tidak tersedia. Pilih semua antarmuka untuk kembali.</p>
    </template>
    <p>Verifikasi ulang di <RouterLink to="/shield">Security</RouterLink> sebelum menyimpan.</p>
  </section>
</template>
