<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { reauth } from '../api/access'
import { schedules, savePlan, runBackup, inspectSnapshot, reviewSnapshot, stageSnapshot, type Repository, type ArchiveJob, type Plan, type Schedule } from '../api/backup'

const props = defineProps<{repositories:Repository[];jobs:ArchiveJob[];loading:boolean;historyReady:boolean;schedule:boolean}>()
const emit = defineEmits<{refresh:[]}>()
const plans = ref<Schedule[]>([])
const unavailable = ref(false)
const loadingPlans = ref(false)
const draft = ref<Plan>()
const updating = ref(false)
const working = ref(false)
const busy = computed(()=>working.value || props.loading)
const feedback = ref('')
const target = ref('')
const selected = ref<ArchiveJob>()
const local = ref(false)
const lookup = ref('')
const ticket = ref('')
const verified = ref(false)
const approval = ref('')
const snapshots = computed(()=>props.jobs.filter(j=>j.operation==='backup' && j.state==='success'))
const date = (seconds:number) => new Date(seconds*1000).toLocaleString('id-ID')
let expiry = 0
let sequence = 0

function resetReview() {
  window.clearTimeout(expiry)
  ticket.value = approval.value = ''
  verified.value = false
}
const timer = window.setInterval(()=>{
  if (!busy.value && !document.hidden && props.jobs.some(job=>job.state==='running')) emit('refresh')
},5000)
onUnmounted(()=>{ resetReview(); window.clearInterval(timer) })

async function refreshPlans() {
  const current = ++sequence
  loadingPlans.value = true
  try {
    const list = await schedules()
    if (current!==sequence) return
    plans.value = list
    unavailable.value = false
  } catch {
    if (current!==sequence) return
    plans.value = []
    unavailable.value = true
  } finally {
    if (current===sequence) loadingPlans.value = false
  }
}
watch(()=>props.loading,loading=>{
  if (!loading) refreshPlans()
  else { draft.value = undefined; target.value = ''; resetReview(); selected.value = undefined; feedback.value = '' }
},{immediate:true})

async function execute(work:()=>Promise<string>) {
  if (busy.value) return
  working.value = true
  feedback.value = ''
  try { feedback.value = await work() }
  catch { feedback.value = 'Permintaan belum terkonfirmasi. Periksa izin dan riwayat sebelum mencoba lagi.' }
  finally { emit('refresh'); working.value = false }
}
function authenticate(event:Event) {
  const form = event.currentTarget as HTMLFormElement
  const data = new FormData(form)
  form.reset()
  const review = ticket.value
  execute(async()=>{
    verified.value = false
    try { await reauth(String(data.get('password')),String(data.get('code'))) }
    catch { return 'Verifikasi gagal. Periksa password dan gunakan kode TOTP baru.' }
    verified.value = !!review && ticket.value===review
    return 'Verifikasi berhasil.'
  })
}
function edit(repo:Repository) {
  const p = plans.value.find(plan=>plan.repository===repo.id)
  updating.value = !!p
  draft.value = {
    repository:repo.id,source:p?.source ?? '',period:p?.period ?? 'daily',
    zone:p?.zone ?? 'Asia/Jakarta',hour:p?.hour ?? 2,days:p?.days ?? repo.minimumDays,
    rpoHours:p?.rpoHours ?? 24,rtoHours:p?.rtoHours ?? 4,paused:p?.paused ?? true
  }
}
function save() {
  const plan = draft.value
  if (!plan) return
  execute(async()=>{
    await savePlan(plan,updating.value)
    draft.value = undefined
    await refreshPlans()
    return 'Jadwal disimpan.'
  })
}
function start(repository:string) {
  if (target.value!==repository) return
  target.value = ''
  execute(async()=>{
    const job = await runBackup(repository)
    await refreshPlans()
    return job.state==='success' ? `Backup berhasil: ${job.id}` : `Backup ${job.state}. Periksa riwayat.`
  })
}
function inspect(id:string) {
  if (!/^[a-z2-7]{26}$/.test(id)) return
  local.value = false
  resetReview()
  selected.value = undefined
  execute(async()=>{
    const job = await inspectSnapshot(id)
    if (job.id!==id || job.operation!=='backup' || job.state!=='success') throw new Error()
    selected.value = job
    return ''
  })
}
function review(id:string) {
  resetReview()
  execute(async()=>{
    const result = await reviewSnapshot(id,local.value)
    if (result.state!=='success' || !result.ticket || result.snapshot!==id) return 'Periksa integritas snapshot dan kunci pemulihan di worker.'
    ticket.value = result.ticket
    expiry = window.setTimeout(()=>{
      resetReview()
      feedback.value = 'Persetujuan kedaluwarsa. Verifikasi snapshot kembali.'
    },300000)
    return 'Integritas terverifikasi. Tinjau versi dan checksum lalu verifikasi ulang dengan kode TOTP baru.'
  })
}
function stage(id:string) {
  if (!verified.value || !ticket.value || approval.value!==id) return
  const current = ticket.value
  resetReview()
  execute(async()=>{
    const job = await stageSnapshot(id,current,id,local.value)
    await refreshPlans()
    return job.state==='success' ? `Salinan staging siap: ${job.id}. Data aktif tetap utuh.` : `Restore ${job.state}. Periksa riwayat.`
  })
}
</script>

<template>
  <section class="tools">
    <h2 v-if="schedule">Jadwal backup</h2>
    <p v-if="loading || loadingPlans" role="status">Memuat jadwal…</p>
    <p v-else-if="unavailable" role="alert">Jadwal tidak tersedia.</p>
    <p v-else-if="!plans.length">Belum ada jadwal yang dapat dilihat.</p>
    <fieldset :disabled="busy || loadingPlans">
      <div v-for="repo in repositories" v-show="schedule" :key="repo.id">
        <button v-if="repo.registered" :disabled="unavailable || !repo.checkedAt" @click="edit(repo)">
          {{ plans.some(p=>p.repository===repo.id) ? 'Edit jadwal' : 'Buat jadwal' }} · {{ repo.id }}
        </button>
        <form v-if="draft && draft.repository===repo.id" class="plan" @submit.prevent="save">
          <label>ID sumber SQLite<input v-model.trim="draft.source" required pattern="[a-z][a-z0-9\-]{0,39}"></label>
          <label>Periode<select v-model="draft.period" @change="draft.rpoHours=draft.period==='daily'?24:168">
            <option value="daily">Setiap hari</option><option value="weekly">Setiap Senin</option>
          </select></label>
          <label>Zona waktu IANA<input v-model.trim="draft.zone" required></label>
          <label>Jam lokal<input v-model.number="draft.hour" type="number" min="0" max="23" required></label>
          <label>Retensi minimum (hari)<input v-model.number="draft.days" type="number" :min="repo.minimumDays" max="3650" required></label>
          <label>Target RPO (jam)<input v-model.number="draft.rpoHours" type="number" :min="draft.period==='daily'?24:168" max="8760" required></label>
          <label>Target RTO (jam)<input v-model.number="draft.rtoHours" type="number" min="1" max="8760" required></label>
          <label><input v-model="draft.paused" type="checkbox"> Jeda backup otomatis</label>
          <p>Jadwal aktif mengunggah data aplikasi terenkripsi ke S3 dan dapat menimbulkan biaya.</p>
          <button>Simpan jadwal</button>
          <button type="button" @click="draft=undefined">Batal</button>
        </form>
      </div>
      <div v-for="plan in plans" :key="plan.repository">
        <h3>{{ plan.source }} → {{ plan.repository }}</h3>
        <p>{{ plan.period==='daily'?'Setiap hari':'Setiap Senin' }} · {{ String(plan.hour).padStart(2,'0') }}:00 {{ plan.zone }} · {{ plan.days }} hari retensi</p>
        <p>{{ plan.paused?'Dijeda':`Berikutnya: ${date(plan.nextAt)}` }}</p>
        <div v-if="schedule">
        <p>Backup terakhir: {{ plan.lastBackup ? date(plan.lastBackup) : 'Belum ada' }}</p>
        <p>Target RPO {{ plan.rpoHours }} jam · RTO {{ plan.rtoHours }} jam</p>
        <p v-if="plan.overdue" role="alert">Target RPO belum terpenuhi.</p>
        <p>Staging berhasil terakhir: {{ plan.lastStage ? date(plan.lastStage) : 'Belum ada' }}</p>
        <p v-if="plan.drillDue" role="alert">Uji restore bulanan diperlukan. Setelah staging, periksa data melalui aplikasi uji.</p>
        </div>
        <label>Ketik {{ plan.repository }} untuk mengunggah backup sekarang<input v-model="target" autocomplete="off"></label>
        <button :disabled="target!==plan.repository" @click="start(plan.repository)">Backup sekarang</button>
      </div>
      <div v-show="!schedule">
      <h2>Snapshot</h2>
      <form @submit.prevent="inspect(lookup)">
        <label>Cari snapshot lama lewat ID<input v-model.trim="lookup" pattern="[a-z2-7]{26}" required autocomplete="off"></label>
        <button :disabled="!/^[a-z2-7]{26}$/.test(lookup)">Buka snapshot</button>
      </form>
      <p v-if="historyReady && !snapshots.length">Tidak ada snapshot berhasil dalam 100 operasi terakhir yang dapat dilihat.</p>
      <button v-for="snap in snapshots" :key="snap.id" class="snapshot" @click="inspect(snap.id)">
        {{ snap.source }} · {{ date(snap.started) }} · {{ snap.id }}
      </button>
      <div v-if="selected">
        <h3>{{ selected.source }} · {{ selected.repository }}</h3>
        <p>ID: {{ selected.id }}</p>
        <p>Versi: {{ selected.evidence.version }} · {{ selected.evidence.bytes }} byte</p>
        <p>SHA-256: {{ selected.evidence.sha256 }}</p>
          <p v-if="selected.evidence.lockedUntil">Retensi terverifikasi hingga {{ date(selected.evidence.lockedUntil) }}</p>
          <label v-if="selected.evidence.localCopy">Sumber pemulihan
            <select v-model="local" :disabled="!!ticket">
              <option :value="false">AWS S3</option>
              <option :value="true">Salinan lokal terenkripsi</option>
            </select>
          </label>
        <p>Operator harus memasang kunci pemulihan sementara di worker. Restore hanya membuat salinan terpisah.</p>
        <button v-if="!ticket" @click="review(selected.id)">Verifikasi snapshot</button>
      </div>
      <form v-if="!verified && selected" @submit.prevent="authenticate">
        <h3>{{ ticket?'Verifikasi untuk restore':'Verifikasi ulang administrator' }}</h3>
        <label>Password<input name="password" type="password" autocomplete="current-password" required></label>
        <label>Kode TOTP baru<input name="code" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required></label>
        <button>Verifikasi</button>
      </form>
      <div v-if="ticket && selected">
        <label v-if="verified">Ketik ID snapshot untuk menyetujui restore<input v-model="approval" autocomplete="off"></label>
        <button :disabled="!verified || approval!==selected.id" @click="stage(selected.id)">Restore ke staging</button>
        <button @click="resetReview();feedback=''">Batalkan</button>
      </div>
      </div>
    </fieldset>
    <p role="status">{{ working?'Memproses…':feedback }}</p>
  </section>
</template>

<style scoped>
.tools { padding:12px 0; margin-bottom:16px }
.tools .snapshot { background:transparent; border:0; border-bottom:1px solid var(--line); border-radius:0; padding:16px 0 }
.tools form:not(.plan) { display:flex; align-items:end; gap:12px; flex-wrap:wrap }
.tools form:not(.plan) label { flex:1 1 220px; min-width:0 }
.tools form:not(.plan) button { margin-bottom:8px }
fieldset { border:0; padding:0; min-width:0; margin:0 }
.plan { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr)); gap:10px; margin:18px 0 }
.plan label { min-width:0 }
.plan p { grid-column:1/-1 }
button,input:not([type=checkbox]),select { padding:10px; background:var(--glass); border:1px solid var(--line); border-radius:12px; font:inherit }
input:not([type=checkbox]),select,.snapshot { display:block; width:100%; margin:8px 0; text-align:left; overflow-wrap:anywhere }
button { background:var(--lime); font-weight:600; cursor:pointer }
button:disabled { opacity:.55; cursor:default }
[role=alert] { color:#983414 }
</style>
