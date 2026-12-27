<script setup lang="ts">
import { computed, ref, onMounted, onUnmounted, watch } from 'vue'
import { UserRound, Clock, LockKeyhole, KeyRound, ShieldCheck } from '@lucide/vue'
import { account, journal, passes, revoke, reauth, enrollTotp, activateTotp, RateLimitError, type Journal, type Pass } from '../api/access'

const activity = ref<Journal>()
const tab = ref('Account')
const sessions = ref<Pass[]>([])
const busy = ref(false)
const message = ref('')
const seed = ref('')
const recovery = ref<string[]>([])
const verifiedAt = ref('')
const failed = ref(false)
const online = ref(navigator.onLine)
const concealed = ref(false)
let expiration = 0
let freshness = 0
const status = computed(() => {
  if (!online.value) return ['Not connected', 'Browser sedang offline. Periksa koneksi ke panel.']
  if (busy.value) return ['Not verified', 'Memeriksa akun dan sesi…']
  if (failed.value) return ['Failed', 'Status akun dan sesi gagal diperbarui.']
  if (!verifiedAt.value || !activity.value || !sessions.value.some(item=>item.current===true))
    return ['Not verified', 'Muat ulang untuk memeriksa akun dan sesi saat ini.']
  if (activity.value.totp!==true) return ['Warning', 'Aktifkan TOTP untuk akun ini.']
  if (!Number.isInteger(activity.value.recoveryCount) || activity.value.recoveryCount<1)
    return ['Warning', 'Kode cadangan tidak tersedia. Periksa opsi pemulihan melalui terminal lokal.']
  return ['Configured', 'TOTP aktif, kode cadangan tersedia dan sesi ini terdaftar.']
})

function connectivity() {
  online.value = navigator.onLine
  verifiedAt.value = ''
}
function conceal() {
  if (document.hidden) concealed.value = true
}
watch([seed,recovery],()=>{
  window.clearTimeout(expiration)
  if (!seed.value && !recovery.value.length) return
  concealed.value = document.hidden
  expiration = window.setTimeout(()=>{
    const pending = !!seed.value
    seed.value = ''
    recovery.value = []
    message.value = pending ? 'Waktu pendaftaran habis. Mulai ulang.' : 'Tampilan kode pemulihan ditutup setelah lima menit.'
  },300000)
})

async function enroll(event: Event) {
  if (busy.value) return
  const form = event.currentTarget as HTMLFormElement
  const data = new FormData(form)
  form.reset()
  busy.value = true
  message.value = ''
  try {
    if (!seed.value) {
      seed.value = (await enrollTotp(String(data.get('password')))).seed
    } else {
      recovery.value = (await activateTotp(String(data.get('code')))).codes
      seed.value = ''
      busy.value = false
      await update()
    }
  } catch (error) {
    message.value = error instanceof RateLimitError ? error.message : 'Verifikasi gagal. Periksa password atau kode. Mulai ulang jika kunci kedaluwarsa.'
  } finally {
    busy.value = false
  }
}
const date = (value: string) => Number.isFinite(Date.parse(value)) ? new Date(value).toLocaleString('id-ID', { timeZone: 'Asia/Jakarta' }) + ' WIB' : '—'

async function update(action?: () => Promise<unknown>) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    if (action) await action()
    const [events, list] = await Promise.all([journal(), passes()])
    activity.value = events
    sessions.value = list
    failed.value = false
    verifiedAt.value = new Date().toISOString()
    window.clearTimeout(freshness)
    freshness = window.setTimeout(()=>{ verifiedAt.value = '' },60000)
    if (action) message.value = 'Perubahan dikonfirmasi server.'
  } catch (error) {
    failed.value = true
    verifiedAt.value = ''
    activity.value = undefined
    sessions.value = []
    message.value = error instanceof RateLimitError ? error.message : 'Status belum terverifikasi. Muat ulang untuk memeriksa.'
  } finally {
    busy.value = false
  }
}

function confirmIdentity(event: Event) {
  const form = event.currentTarget as HTMLFormElement
  const data = new FormData(form)
  form.reset()
  update(() => reauth(String(data.get('password')), String(data.get('code'))))
}

onMounted(() => {
  window.addEventListener('online',connectivity)
  window.addEventListener('offline',connectivity)
  document.addEventListener('visibilitychange',conceal)
  update()
})
onUnmounted(() => {
  window.clearTimeout(expiration)
  window.clearTimeout(freshness)
  window.removeEventListener('online',connectivity)
  window.removeEventListener('offline',connectivity)
  document.removeEventListener('visibilitychange',conceal)
})
</script>

<template>
  <div class="security">
    <div class="row tabs">
      <button v-for="name in ['Account','Sessions','Activity']" :key="name" :aria-pressed="tab===name" @click="tab=name">{{ name }}</button>
      <button :disabled="busy" @click="update()">Muat ulang</button>
    </div>
    <section class="account-status" role="status">
      <strong>Keamanan akun · {{ status[0] }}</strong>
      <p>{{ status[1] }}</p>
      <small v-if="verifiedAt && !busy">Diperiksa {{ date(verifiedAt) }} · Hanya akun ini. Keamanan server belum diverifikasi.</small>
    </section>
    <p v-if="message" role="status">{{ message }}</p>
    <section v-if="recovery.length">
      <h2>TOTP aktif · Simpan kode pemulihan</h2>
      <p>Kode tersedia selama lima menit di halaman ini. Simpan secara offline. Sesi lain telah dicabut.</p>
      <button v-if="concealed" @click="concealed=false">Tampilkan kode pemulihan</button>
      <pre v-else>{{ recovery.join('\n') }}</pre>
      <button @click="recovery=[]">Sudah disimpan</button>
    </section>
    <div v-if="activity && account" class="grid">
      <section v-if="tab==='Account'">
        <h2>Account</h2>
        <div class="row"><UserRound/><strong>{{ account.username }}</strong>{{ account.role }}</div>
        <div class="row"><Clock/><strong>Session timeout</strong>{{ date(account.idleAt) }}</div>
        <div class="row"><LockKeyhole/><strong>Session expires</strong>{{ date(account.expiresAt) }}</div>
      </section>
      <section v-show="tab==='Account'">
        <h2>Two-step verification</h2>
        <div class="row"><KeyRound/><strong>Autentikator TOTP</strong>{{ activity.totp ? 'Terdaftar' : 'Belum terdaftar' }}</div>
        <div class="row"><ShieldCheck/><strong>Recovery codes</strong>{{ activity.recoveryCount }} kode cadangan</div>
        <form v-if="!activity.totp" @submit.prevent="enroll">
          <template v-if="!seed">
            <p>Login lokal hanya dilindungi password. Aktifkan TOTP untuk perlindungan tambahan dan verifikasi ulang tindakan sensitif.</p>
            <input type="password" name="password" aria-label="Password" placeholder="Password saat ini" autocomplete="current-password" required>
          </template>
          <template v-else>
            <p>Tambahkan kunci ini ke aplikasi autentikator dengan mode berbasis waktu. Verifikasi dalam 5 menit.</p>
            <button v-if="concealed" type="button" @click="concealed=false">Tampilkan kunci TOTP</button>
            <pre v-else>{{ seed }}</pre>
            <input name="code" aria-label="Kode TOTP" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" placeholder="6 digit" required>
          </template>
          <button :disabled="busy">{{ seed ? 'Verifikasi dan aktifkan TOTP' : 'Siapkan TOTP' }}</button>
          <button v-if="seed" type="button" :disabled="busy" @click="seed=''">Mulai ulang</button>
        </form>
        <p v-if="activity.totp">Ganti autentikator melalui terminal lokal dengan satu kode cadangan.</p>
        <form v-if="activity.totp" @submit.prevent="confirmIdentity">
          <input type="password" name="password" aria-label="Password" placeholder="Password" autocomplete="current-password" required>
          <input name="code" aria-label="Kode TOTP" placeholder="Kode TOTP baru" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required>
          <button :disabled="busy">Verifikasi ulang</button>
        </form>
      </section>
      <section v-if="tab==='Sessions'" class="events">
        <h2>Sesi aktif · {{ sessions.length }}</h2>
        <div v-for="item in sessions" :key="item.id" class="row">
          <div><strong>{{ item.current ? 'Perangkat ini' : 'Sesi lain' }}</strong><p>{{ date(item.createdAt) }}</p><small>Batas idle: {{ date(item.idleAt) }}</small></div>
          <button v-if="!item.current" :disabled="busy" @click="update(() => revoke(item.id))">Cabut</button>
        </div>
        <button v-if="sessions.length > 1" :disabled="busy" @click="update(() => revoke())">Cabut semua sesi lain</button>
      </section>
      <section v-if="tab==='Activity'" class="events">
        <h2>Aktivitas terbaru</h2>
        <p v-if="!activity.events.length">Belum ada aktivitas.</p>
        <div v-for="(item,i) in activity.events" :key="i" class="row">
          <strong>{{ item.action }}</strong><small>{{ date(item.at) }}</small>{{ item.outcome === 'success' ? 'Berhasil' : 'Ditolak' }}
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.security { max-width: 960px; margin: auto; padding: 0 20px 32px; overflow-wrap: anywhere }
.grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(100%,320px),1fr)); gap: 18px }
section { padding: 22px; border-radius: 20px; background: var(--glass); box-shadow: var(--shadow); border: 1px solid var(--line) }
.events { grid-column: 1/-1 }
.account-status { margin:0 0 18px; padding:16px 20px }
.account-status p { margin:6px 0 }
.row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; justify-content: space-between; padding: 12px 0 }
.row + .row { border-top: 1px solid var(--line) }
h2 { font-size: 18px }
p, small { color: #52644b }
form { display: grid; gap: 10px }
button, input { padding: 12px; border-radius: 10px; min-width: 0; font: inherit }
button { background: var(--lime); font-weight: 700 }
button:hover { background: #ffdfbe }
input { border: 1px solid var(--line) }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: all; min-width: 0 }
.security section { background:transparent; padding:0; border:0; box-shadow:none; border-radius:0; min-width:0 }
.tabs { padding:0; justify-content:flex-start }
.tabs button:last-child { margin-left:auto }
.account-status { font-size:12px; color:#596d4c }
.account-status p,.account-status small { display:inline; margin-left:8px }
.row svg { color:#66883d; width:23px; flex:none }
.row strong { margin-right:auto }
.grid .row { border-bottom:1px solid var(--line); border-top:0; min-height:62px }
.grid h2 { margin:0; padding:10px 0; border-bottom:1px solid var(--line) }
.grid form { display:flex; flex-wrap:wrap; align-items:center; padding-top:12px }
.grid input { flex:1 1 150px; max-width:100%; padding:9px }
.grid button { border:1px solid #ffc383; padding:9px; background:#fff0dc; color:#994509 }
.grid form p { width:100%; margin:0 }
</style>
