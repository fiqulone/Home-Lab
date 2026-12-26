<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowUpCircle } from '@lucide/vue'
import { checkUpdates, type UpdateStatus } from '../api/profile'

const props = defineProps<{inline?:boolean}>()
const route = useRoute()
const router = useRouter()
const result = ref<UpdateStatus>()
const busy = ref(false)
const popup = ref<HTMLDialogElement>()
const messages = {
  unconfigured:'Kunci publik penerbit belum dipasang.',
  invalid:'Pengumuman tidak tersedia, kedaluwarsa atau gagal diverifikasi.',
  unknown:'Versi build ini belum bisa dibandingkan dengan rilis stabil.',
  current:'Versi terpasang sesuai pengumuman terverifikasi.',
  ahead:'Versi terpasang lebih baru dari pengumuman.',
  available:'Pembaruan Home Labs tersedia.'
}
const date = (seconds:number)=>new Date(seconds*1000).toLocaleString('id-ID')
let active = true
let timer = 0
let expiry = 0
let later = 0
let nextCheck = 0

function automatic(){
  if (props.inline || route.path!=='/' || document.hidden || Date.now()<Math.max(later,nextCheck)) return
  nextCheck=Date.now()+86400000
  check()
}

async function check(){
  if (busy.value) return
  busy.value = true
  result.value = undefined
  popup.value?.close()
  window.clearTimeout(expiry)
  try {
    const data = await checkUpdates()
    if (!active || (!props.inline && route.path!=='/') || !data || !Object.hasOwn(messages,data.status)) return
    result.value = data
    if (!data.release) return
    const remaining = (data.release.expiresAt-data.checkedAt)*1000
    if (remaining<=0) { result.value=undefined; return }
    expiry = window.setTimeout(()=>{ result.value=undefined; popup.value?.close() },Math.min(remaining,86400000))
    if (!props.inline && data.status==='available' && route.path==='/' && !document.hidden && Date.now()>=later)
      popup.value?.showModal()
  } catch {
    result.value = undefined
  } finally { busy.value=false }
}
function dismiss(){
  later=Date.now()+86400000
  popup.value?.close()
  result.value=undefined
}
function details(){
  dismiss()
  router.push('/controls')
}
watch(()=>route.path,()=>{
  popup.value?.close()
  if (!props.inline) result.value=undefined
  automatic()
})
onMounted(()=>{
  if (props.inline) check()
  else {
    automatic()
    timer=window.setInterval(automatic,60000)
    document.addEventListener('visibilitychange',automatic)
  }
})
onUnmounted(()=>{
  active=false
  window.clearInterval(timer)
  window.clearTimeout(expiry)
  document.removeEventListener('visibilitychange',automatic)
})
</script>

<template>
  <section v-if="inline" class="updates">
    <h2><ArrowUpCircle /> System Update</h2>
    <p role="status">{{ busy?'Memeriksa pengumuman lokal…':result?messages[result.status]:'Status pembaruan belum terverifikasi.' }}</p>
    <template v-if="result">
      <p>Terpasang: {{ result.current }} · Diperiksa {{ date(result.checkedAt) }}</p>
      <template v-if="result.release">
        <strong>Pengumuman bertanda tangan · {{ result.release.version }}</strong>
        <p class="notes">{{ result.release.notes }}</p>
        <details><summary>Detail verifikasi</summary>
          <p>Berlaku hingga {{ date(result.release.expiresAt) }}</p>
          <code>SHA-256 manifest: {{ result.release.manifestSHA256 }}</code>
        </details>
      </template>
    </template>
    <p>Panel membaca pengumuman lokal yang dipasang operator. Paket harus diverifikasi dan dipasang terpisah.</p>
    <button :disabled="busy" @click="check">Periksa pembaruan</button>
  </section>
  <dialog v-else ref="popup" aria-labelledby="update-title" @cancel="dismiss">
    <h2 id="update-title">Home Labs Update Available</h2>
    <p>{{ result?.current }} → {{ result?.release?.version }}</p>
    <p class="notes">{{ result?.release?.notes }}</p>
    <button autofocus @click="dismiss">Ingatkan nanti</button>
    <button @click="details">Lihat di Settings</button>
  </dialog>
</template>

<style scoped>
.updates,dialog { text-align:left; border:1px solid var(--line); padding:20px; border-radius:20px; background:var(--glass); color:var(--ink); overflow-wrap:anywhere }
dialog { max-width:min(430px,92vw); box-shadow:var(--shadow); background:linear-gradient(140deg,#f1f8dd,#fff,#ffebd7) }
dialog::backdrop { background:#182b2066 }
h2 { display:flex; align-items:center; gap:8px; margin:0 }
.notes { white-space:pre-wrap; max-height:30vh; overflow:auto }
button { display:inline-block; padding:12px; margin:4px; border-radius:12px; background:var(--lime) }
button:last-child { background:#204b39; color:white }
summary { cursor:pointer }
</style>
