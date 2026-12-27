<script setup lang="ts">
import { ref } from 'vue'
import { available, installed, launch, pending, current, expanded, refreshInstalled, type Installed } from '../api/deploy'
import type { Draft } from '../api/catalog'
import AppLogo from './AppLogo.vue'
const edit = ref<Draft>()
const version = ref('')
const rollback = ref(false)
const error = ref('')
function settings(item:Installed,previous=false) {
  edit.value=JSON.parse(JSON.stringify(previous ? item.previous : item.draft))
  version.value=item.revision
  rollback.value=previous
  error.value=''
}
async function run(item:Installed,action:'start'|'restart'|'stop'|'redeploy'|'rollback') {
  error.value=''
  try {
    await launch(action,action==='redeploy'||action==='rollback' ? edit.value! : item.draft,item.revision)
    edit.value=undefined
  } catch {
    error.value='Operasi ditolak. Periksa izin kelola dan autentikasi ulang di Security.'
  }
}
</script>

<template>
  <section>
    <h2>Installed</h2>
    <button @click="refreshInstalled">Perbarui status</button>
    <button v-if="current" @click="expanded=true">Konsol deploy · {{ current.state }}</button>
    <p v-if="!available">Inventaris deploy belum tersedia.</p>
    <p v-else-if="!installed.length">Belum ada aplikasi dengan izin baca.</p>
    <p v-if="error" role="alert">{{ error }}</p>
    <article v-for="item in installed" :key="item.revision">
      <AppLogo :id="item.draft.template || item.draft.name"/>
      <strong>{{ item.draft.name }} · {{ item.status }}</strong>
      <p>{{ item.draft.image }} · 127.0.0.1:{{ item.draft.ports[0]?.host }}</p>
      <a v-if="available && item.status==='online' && item.url" :href="item.url" target="_blank" rel="noopener noreferrer">Visit</a>
      <button :disabled="pending" @click="run(item,item.status==='stopped'?'start':'stop')">{{ item.status==='stopped'?'Start':'Stop' }}</button>
      <button :disabled="pending" @click="run(item,'restart')">Restart</button>
      <button @click="settings(item)">Settings</button>
      <button v-if="item.previous" @click="settings(item,true)">Rollback</button>
      <form v-if="edit && version===item.revision" @submit.prevent="run(item,rollback?'rollback':'redeploy')">
        <p>Perubahan konfigurasi · /Panel/HOME/aplikasi/{{ item.draft.name }}/data</p>
        <label v-if="edit.ports[0]">Port {{ item.draft.ports[0]?.host }} → <input v-model.number="edit.ports[0].host" type="number" min="1024" max="65535" :readonly="rollback" required></label>
        <label>CPU {{ item.draft.cpu }} → <input v-model.number="edit.cpu" type="number" min="100" max="8000" :readonly="rollback" required> millicore</label>
        <label>RAM {{ item.draft.memory }} → <input v-model.number="edit.memory" type="number" min="64" max="16384" :readonly="rollback" required> MiB</label>
        <button :disabled="pending">Konfirmasi {{ rollback?'rollback':'redeploy' }}</button>
        <button type="button" @click="edit=undefined">Batal</button>
      </form>
    </article>
  </section>
</template>

<style scoped>
section,article { margin:14px 0; padding:16px; border-radius:18px; background:var(--glass); overflow-wrap:anywhere }
h2 { margin:0 0 10px; font-size:18px }
button,a,input { padding:9px 12px; border-radius:12px; background:var(--lime); margin:4px; color:inherit }
label { display:block }
input { background:white; width:100px }
</style>
