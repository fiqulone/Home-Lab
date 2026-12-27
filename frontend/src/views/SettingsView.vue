<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { controls, type Settings } from '../api/profile'
import './profile.css'
import SystemUpdate from '../components/SystemUpdate.vue'
import { account } from '../api/access'

const data = ref<Settings>()
const address = location.host
const busy = ref(false)
const message = ref('')
const zones = ['UTC','Asia/Jakarta','Asia/Makassar','Asia/Jayapura']
async function update(save=false) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    data.value = await controls(save ? data.value?.preferences : undefined)
    if (save) message.value = 'Preferensi tersimpan.'
  } catch {
    message.value = 'Periksa izin administrator dan verifikasi ulang, lalu muat ulang halaman.'
  } finally { busy.value = false }
}
onMounted(()=>update())
</script>

<template>
  <section class="profile-page">
    <p role="status">{{ message }}</p>
    <div v-if="data" class="profile-grid">
      <article>
        <h2>General</h2>
        <dl>
          <dt>Hostname sistem</dt><dd>{{ data.hostname }}</dd>
          <dt>Server address</dt><dd>{{ address }}</dd>
          <dt>Appearance</dt><dd>Citrus Luxe · Light</dd>
          <dt>Versi Home Labs</dt><dd>{{ data.version }}</dd>
          <dt>Debug</dt><dd>{{ data.debug?'Aktif':'Nonaktif' }}</dd>
          <dt>Dev Lab</dt><dd>{{ data.devLab?'Aktif':'Nonaktif' }}</dd>
        </dl>
        <h2>Optional tools</h2>
        <div class="options"><RouterLink to="/links">Lihat jaringan</RouterLink><button :disabled="busy" @click="update()">Muat ulang</button></div>
      </article>
      <form @submit.prevent="update(true)">
        <h2>Preferensi panel</h2>
        <label>Nama tampilan host<input v-model="data.preferences.alias" required maxlength="63" pattern="[a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?"></label>
        <small>Nama ini tampil di Network. Alamat login dan hostname sistem tetap sama.</small>
        <label>Format waktu jaringan<select v-model="data.preferences.locale"><option value="id-ID">Indonesia</option><option value="en-US">English (US)</option></select></label>
        <label>Zona waktu jaringan<select v-model="data.preferences.timezone"><option v-for="zone in zones" :key="zone">{{ zone }}</option></select></label>
        <button :disabled="busy">Simpan preferensi</button>
      </form>
    </div>
    <button v-if="!data" :disabled="busy" @click="update()">Muat ulang</button>
    <p>Perubahan memerlukan verifikasi ulang di <RouterLink to="/shield">Security</RouterLink> dalam lima menit terakhir.</p>
    <SystemUpdate v-if="account?.role==='administrator'" inline />
  </section>
</template>

<style scoped>
.profile-grid :is(article,form) { background:transparent; border:0; padding:16px 0 }
.profile-grid :is(dl,label) { margin:0 }
.profile-grid dl { display:grid; grid-template-columns:1fr minmax(0,1fr); align-items:center }
.profile-grid :is(dt,dd) { margin:0; padding:14px 0; border-bottom:1px solid var(--line); align-self:stretch }
.profile-grid dd { text-align:right }
.profile-grid label { display:flex; flex-wrap:wrap; justify-content:space-between; align-items:center; padding:12px 0; border-bottom:1px solid var(--line) }
.profile-grid small,.profile-grid article a { display:block; margin-top:12px }
.profile-grid { display:block }
.profile-grid :is(dt,dd) { border:0; padding:6px 0 }
.profile-grid dl,.options { padding-bottom:18px; border-bottom:1px solid var(--line); margin-bottom:18px }
.options { display:flex; align-items:center; justify-content:space-between }
.profile-grid .options :is(a,button) { margin:0 }
.profile-page :deep(.updates) { background:transparent; border:0; border-radius:0; padding:18px 0; border-top:1px solid var(--line) }
</style>
