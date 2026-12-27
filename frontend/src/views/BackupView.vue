<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { account } from '../api/access'
import ArchiveTools from './ArchiveTools.vue'
import { archiveJobs, guards, changeGuard, repositories, verifyRepository, type Repository, type Hold, type ArchiveJob } from '../api/backup'

const items = ref<Repository[]>([])
const tab = ref('Backups')
const busy = ref(false)
const message = ref('')
const confirmation = ref('')
const holds = ref<Hold[]>([])
const jobs = ref<ArchiveJob[]>([])
const volume = ref('')
const action = ref('suspend')
const confirmVolume = ref('')
const warning = ref('')
const historyState = ref<'loading'|'ready'|'failed'>('loading')
const now = ref(Date.now())
const clock = window.setInterval(()=>{ now.value = Date.now() },15000)
onUnmounted(()=>window.clearInterval(clock))
const lastAttempt = computed(()=>jobs.value.find(job=>job.operation==='backup'))
const latest = computed(()=>jobs.value.find(job=>job.operation==='backup' && job.state==='success'))
const staged = computed(()=>{
  const snapshot = latest.value
  if (!snapshot) return
  return jobs.value.find(job=>job.operation==='stage' && job.state==='success' &&
    job.repository===snapshot.repository && job.source===snapshot.source && job.snapshot===snapshot.id)
})
const retention = computed(()=>{
  const until = latest.value?.evidence?.lockedUntil
  if (!until) return 'Belum terverifikasi'
  return `${until*1000<=now.value?'Berakhir':'Tercatat hingga'} ${date(until)}`
})
let revision = 0
async function status() {
  const current = ++revision
  historyState.value = 'loading'
  warning.value = ''
  const [alerts, history] = await Promise.allSettled([guards(), archiveJobs()])
  if (current!==revision) return
  holds.value = alerts.status==='fulfilled' ? alerts.value ?? [] : []
  if (history.status==='fulfilled' && Array.isArray(history.value)) {
    jobs.value = history.value
    now.value = Date.now()
    historyState.value = 'ready'
  } else {
    jobs.value = []
    historyState.value = 'failed'
  }
  if (alerts.status==='rejected') warning.value='Status Guard tidak tersedia.'
}
async function protect() {
  if (busy.value || !volume.value || confirmVolume.value!==volume.value) return
  busy.value = true
  try {
    holds.value = await changeGuard(volume.value,action.value,confirmVolume.value)
    warning.value = 'Status volume diperbarui.'
    volume.value = ''
    action.value = 'suspend'
  } catch { warning.value = 'Operasi ditolak. Periksa izin volume dan verifikasi ulang di Security.' }
  finally { busy.value = false; confirmVolume.value = '' }
}
const date = (seconds:number) => new Date(seconds * 1000).toLocaleString('id-ID')

async function load(repo?:Repository) {
  if (busy.value || account.value?.role !== 'administrator') return
  busy.value = true
  message.value = ''
  items.value = []
  confirmation.value = ''
  try {
    await status()
    items.value = repo ? [await verifyRepository(repo)] : await repositories()
    if (!items.value.length) message.value = 'Belum ada repositori yang dapat diakses.'
  } catch {
    message.value = repo
      ? 'Verifikasi gagal. Periksa konfigurasi dan autentikasi ulang di Security. Tunggu satu menit sebelum mencoba lagi.'
      : 'Repositori tidak tersedia. Periksa konfigurasi worker backup.'
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <section class="archive">
    <p v-if="account?.role!=='administrator'">Hanya administrator yang dapat memeriksa tujuan backup.</p>
    <template v-else>
      <nav class="tabs" aria-label="Backup">
        <button v-for="name in ['Backups','Schedules','Destinations','Activity','Guard']" :key="name" :aria-pressed="tab===name" @click="tab=name">{{ name }}</button>
        <button :disabled="busy" @click="load()">Muat ulang</button>
      </nav>
      <p role="status">{{ busy ? 'Memeriksa repositori…' : message }}</p>
      <section v-show="tab==='Backups'" class="evidence" aria-label="Bukti backup">
        <div class="summary">
          <div>Recent snapshots<strong>{{ historyState==='ready' ? jobs.filter(job=>job.operation==='backup' && job.state==='success').length : '—' }}</strong></div>
          <div>Latest backup<strong>{{ latest ? date(latest.started) : '—' }}</strong></div>
          <div>Destinations<strong>{{ items.length || '—' }}</strong></div>
        </div>
        <p v-if="historyState==='loading'" role="status">Memeriksa riwayat backup…</p>
        <p v-else-if="historyState==='failed'" role="alert">Riwayat backup tidak tersedia. Muat ulang untuk memeriksa.</p>
        <template v-else>
          <p v-if="lastAttempt && lastAttempt.state!=='success'" :role="lastAttempt.state==='running'?'status':'alert'">
            Percobaan backup terakhir: {{ lastAttempt.state }} · {{ lastAttempt.source }} → {{ lastAttempt.repository }}
          </p>
          <template v-if="latest">
            <h2>Backup berhasil terakhir · {{ latest.source }} → {{ latest.repository }}</h2>
            <dl>
              <div><dt>Mulai backup</dt><dd>{{ date(latest.started) }}</dd></div>
              <div><dt>Retensi objek S3</dt><dd>{{ retention }}</dd></div>
              <div><dt>Salinan lokal saat backup</dt><dd>{{ latest.evidence?.localCopy===true?'Tercatat':'Belum terkonfirmasi' }}</dd></div>
              <div><dt>Staging snapshot ini</dt><dd>{{ staged ? `Berhasil · mulai ${date(staged.started)}` : 'Belum tercatat' }}</dd></div>
            </dl>
            <small>ID snapshot: {{ latest.id }} · Staging perlu dilanjutkan dengan uji baca aplikasi.</small>
          </template>
          <p v-else>Belum ada backup berhasil dalam 100 operasi terakhir yang dapat dilihat.</p>
        </template>
      </section>
      <article v-for="repo in items" v-show="tab==='Destinations'" :key="repo.id">
        <h2>{{ repo.id }}</h2>
        <p>AWS S3 · {{ repo.registered ? 'Terdaftar' : 'Belum terdaftar' }}</p>
        <p>Retensi minimum: {{ repo.minimumDays }} hari</p>
        <template v-if="repo.checkedAt && repo.lockedUntil">
          <p>Diperiksa: {{ date(repo.checkedAt) }}</p>
          <p>Object Lock Compliance pada objek uji {{ repo.verifiedBytes }} byte hingga {{ date(repo.lockedUntil) }}.</p>
        </template>
        <p v-else>Belum ada bukti retensi yang terverifikasi.</p>
        <p>Verifikasi hanya mengunggah 64 KiB data acak terenkripsi. Objek uji dapat dikenai biaya dan tidak dapat dihapus selama masa retensi.</p>
        <label>Ketik {{ repo.id }} untuk menyetujui unggahan
          <input v-model="confirmation" autocomplete="off">
        </label>
        <button :disabled="busy || confirmation!==repo.id" @click="load(repo)">
          {{ repo.registered ? 'Verifikasi ulang' : 'Verifikasi dan daftarkan' }}
        </button>
      </article>
      <ArchiveTools v-show="tab==='Schedules' || tab==='Backups'" :schedule="tab==='Schedules'" :repositories="items" :jobs="jobs" :loading="busy" :history-ready="historyState==='ready'" @refresh="status"/>
      <article v-if="tab==='Guard'">
        <h2>Guard</h2>
        <p>Penangguhan membatasi operasi tulis baru di File Manager. Akses baca dan pemulihan tetap tersedia.</p>
        <p v-if="warning" role="status">{{ warning }}</p>
        <p v-for="hold in holds" :key="hold.volume" role="alert">
          {{ hold.volume }} ditangguhkan sejak {{ date(hold.at) }} · {{ hold.reason==='burst'?'Lonjakan perubahan':'Manual' }}
        </p>
        <form @submit.prevent="protect">
          <label>UUID volume<input v-model.trim="volume" required></label>
          <select v-model="action" aria-label="Tindakan Guard" @change="confirmVolume=''">
            <option value="suspend">Tangguhkan penulisan</option>
            <option value="release">Pulihkan setelah pemeriksaan</option>
            <option value="false-positive">Tandai salah deteksi dan pulihkan</option>
          </select>
          <label>Ketik ulang UUID volume<input v-model="confirmVolume" autocomplete="off" required></label>
          <button :disabled="busy || !volume || confirmVolume!==volume">Terapkan</button>
        </form>
      </article>
      <article v-if="tab==='Activity'" class="history">
        <h2>Aktivitas backup</h2>
        <p v-if="!jobs.length">Belum ada riwayat yang dapat ditampilkan.</p>
        <p v-for="job in jobs.slice(0,10)" :key="job.id" :role="['failed','interrupted'].includes(job.state)?'alert':'status'">
          <span>{{ date(job.started) }}</span>
          <strong>{{ job.repository }}</strong>
          <span>{{ job.operation }}</span>
          <strong>{{ job.state }}</strong>
          <code>{{ job.id }}</code>
        </p>
      </article>
    </template>
  </section>
</template>

<style scoped>
.archive { max-width:1180px; margin:auto; padding:0 18px 32px; overflow-wrap:anywhere }
.evidence { grid-column:1/-1; padding:14px 0; margin-bottom:18px; border-block:1px solid var(--line) }
.evidence h2,.evidence p { margin:6px 0; font-size:16px }
.evidence dl { display:grid; gap:14px; grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr)) }
.evidence dt,.evidence small { color:#52644b }
.evidence dd { margin:4px 0 0; font-weight:650 }
.archive .history { grid-column:1/-1; background:transparent; border:0; padding:0 }
.history p { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:8px; padding:14px 0; margin:0; border-bottom:1px solid var(--line) }
.history code { grid-column:1/-1 }
@media(min-width:800px) {
  .history p { grid-template-columns:1.5fr 1fr 1fr 1fr 2fr; align-items:center }
  .history code { grid-column:auto }
}
.tabs button:last-child { margin-left:auto }
.summary { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); margin-bottom:15px; color:#617555; font-size:12px }
.summary div { padding:8px 12px; border-left:1px solid var(--line) }
.summary strong { display:block; font-size:clamp(13px,1.3vw,18px); color:var(--ink); margin-top:4px }
.evidence { border-top:0; margin:0 }
.evidence p { font-size:12px }
article,button,input { background:var(--glass); border:1px solid var(--line); border-radius:16px; padding:12px }
article { padding:22px; line-height:1.5; margin-bottom:16px }
select { max-width:100%; margin-bottom:12px; padding:8px; border-radius:10px }
[role=alert] { color:#983414 }
input { display:block; width:100%; margin:8px 0 16px; font:inherit }
button { background:var(--lime); font-weight:600; cursor:pointer }
button:disabled { opacity:.55; cursor:default }
</style>
