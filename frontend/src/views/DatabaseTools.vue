<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { account } from '../api/access'
import { operation, downloadPage, type Connection } from '../api/database'

const props = defineProps<{item:Connection;objects:string[]}>()
type Result = Awaited<ReturnType<typeof operation>>
const catalog = ref<Result>({})
const page = ref<Result>()
const secret = ref<Result>()
const message = ref('')
const name = ref('')
const newName = ref('')
const object = ref('')
const offset = ref(0)
const busy = ref(false)
const action = ref('create')
const confirm = ref('')
const destination = ref('')
const key = ref('')
const value = ref('')
const backup = ref(false)
let timer = 0
let active = true
let visibility = 0
function clear() {
  window.clearTimeout(timer)
  secret.value = undefined
}
function hideSecret() {
  if (!document.hidden) return
  visibility++
  clear()
}
onUnmounted(() => {
  active = false
  document.removeEventListener('visibilitychange',hideSecret)
  clear()
})
function select(workspace:string) {
  clear()
  page.value = undefined
  name.value = workspace
  newName.value = ''
  object.value = workspace ? 'records' : ''
  action.value = workspace ? 'backup' : 'create'
  confirm.value = destination.value = key.value = value.value = message.value = ''
  backup.value = false
}
async function run(op:string, start=0) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  clear()
  const id = props.item.id
  const initialVisibility = visibility
  const input = { name:name.value, object:object.value, offset:start }
  try {
    if (op==='query') {
      page.value = undefined
      page.value = await operation(id,op,input)
      offset.value = start
    } else if (op==='export') {
      const blob = await downloadPage(id,input)
      if (!active) return
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = 'records.json'
      a.click()
      window.setTimeout(()=>URL.revokeObjectURL(a.href),1000)
    } else if (op==='catalog') {
      catalog.value = await operation(id,op)
    } else {
      const target = op==='create' ? newName.value : name.value
      const result = await operation(id,op,{
        name:target,confirm:confirm.value,
        ...(op==='restore' ? {destination:destination.value} : {}),
        ...(op==='insert' ? {key:key.value,value:value.value,backup:backup.value} : {})
      })
      if (!active) return
      confirm.value = ''
      if (result.password) {
        if (document.hidden || initialVisibility!==visibility) {
          message.value = 'Password disembunyikan karena halaman ditinggalkan. Periksa status sebelum melanjutkan.'
          return
        }
        secret.value = result
        timer = window.setTimeout(clear,30000)
      } else {
        select(op==='restore' ? destination.value : target)
        message.value = 'Berhasil: '+result.database
        try { catalog.value = await operation(id,'catalog') }
        catch { message.value += '. Muat ulang untuk memperbarui katalog.' }
      }
    }
  } catch {
    message.value = 'Operasi gagal. Periksa izin, target, dan verifikasi ulang di Security.'
  } finally { busy.value = false }
}
async function copy() {
  if (!secret.value?.password) return
  try { await navigator.clipboard.writeText(secret.value.password); message.value='Password disalin.' }
  catch { message.value='Clipboard tidak tersedia.' }
}
onMounted(()=>{
  document.addEventListener('visibilitychange',hideSecret)
  run('catalog')
})
</script>

<template>
  <fieldset :disabled="busy">
    <legend>{{ catalog.database || 'Database' }}</legend>
    <select aria-label="Target" :value="name" @change="select(($event.target as HTMLSelectElement).value)">
      <option value="">Sumber</option>
      <option v-for="w in catalog.workspaces" :key="w.name" :value="w.name">{{ w.name }} · {{ w.database }}</option>
    </select>
    <select v-if="!name" v-model="object" aria-label="Objek" @change="page=undefined">
      <option value="">Pilih objek</option>
      <option v-for="o in objects" :key="o">{{ o }}</option>
    </select>
    <button :disabled="!object" @click="run('query')">Baca {{ name ? 'records' : 'objek' }}</button>
    <template v-if="page">
      <pre>{{ JSON.stringify(page.rows ?? [], null, 2) }}</pre>
      <button :disabled="!offset" @click="run('query',offset-25)">Sebelumnya</button>
      <button :disabled="!page.more || offset>=10000" @click="run('query',offset+25)">Berikutnya</button>
      <button @click="run('export',offset)">Ekspor halaman JSON</button>
    </template>
    <form v-if="account?.role==='administrator'" @submit.prevent="run(action)">
      <h3>{{ name || 'Buat database terkelola' }}</h3>
      <input v-if="action==='create'" v-model="newName" required placeholder="Nama baru" pattern="[a-z][a-z0-9]{0,19}">
      <select v-else v-model="action" aria-label="Operasi" @change="clear();confirm=''">
        <option value="backup">Backup</option>
        <option value="restore" :disabled="!catalog.workspaces?.find(w=>w.name===name)?.snapshot">Restore ke salinan baru</option>
        <option value="insert">Tambah record</option>
        <template v-if="item.engine!=='sqlite'">
          <option value="credentials/reveal">Tampilkan kredensial</option>
          <option value="credentials/rotate">Ganti password</option>
        </template>
      </select>
      <input v-if="action==='restore'" v-model="destination" placeholder="Nama salinan baru" required pattern="[a-z][a-z0-9]{0,19}">
      <template v-if="action==='insert'">
        <input v-model="key" required maxlength="64" placeholder="Key">
        <input v-model="value" maxlength="512" placeholder="Nilai">
        <label><input v-model="backup" type="checkbox" required> Ganti backup terakhir sebelum menambah data</label>
      </template>
      <p v-if="action==='backup'">Backup ini menggantikan salinan terakhir.</p>
      <input v-model="confirm" placeholder="Ketik ulang nama untuk konfirmasi" required autocomplete="off">
      <button :disabled="!confirm || confirm!==(name || newName)">Jalankan</button>
    </form>
    <div v-if="secret">
      <p>{{ secret.user }} · {{ secret.password }}</p>
      <button @click="copy">Salin password</button>
      <button @click="clear">Sembunyikan</button>
    </div>
    <p role="status">{{ busy ? 'Memproses…' : message }}</p>
  </fieldset>
</template>

<style scoped>
fieldset { min-width:0; border:none; padding:12px 0; margin:0 }
input:not([type=checkbox]),select,button { display:block; width:100%; min-width:0; padding:10px; margin:8px 0; border:1px solid var(--line); background:var(--glass); border-radius:12px; font:inherit }
button { background:var(--lime); cursor:pointer }
button:disabled { opacity:.55; cursor:default }
pre { max-height:300px; white-space:pre-wrap; overflow:auto }
</style>
