<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import { Orbit, Eye, EyeOff, LockKeyhole, UserRound, ShieldCheck } from '@lucide/vue'
import Clock from '../components/Clock.vue'
import { login, verify, secure, setupStatus } from '../api/access'
import WelcomeSetup from '../components/WelcomeSetup.vue'

const router = useRouter()
const challenge = ref(false)
const visible = ref(false)
const busy = ref(false)
const message = ref('')
const screen = ref<'checking'|'login'|'setup'|'failed'>(secure ? 'checking' : 'login')
const open = ref(false)
const direct = ref(false)
const saved = ref(false)
let checking = false
async function checkSetup() {
  if (checking || !secure || screen.value === 'login' || saved.value) return
  checking = true
  try {
    const state = await setupStatus()
    if (saved.value) return
    screen.value = state.required ? 'setup' : 'login'
    open.value = state.open
    direct.value = state.direct === true
  } catch {
    if (screen.value !== 'setup') screen.value = 'failed'
  } finally {
    checking = false
  }
}
onMounted(() => {
  checkSetup()
  window.addEventListener('focus', checkSetup)
  window.addEventListener('pageshow', checkSetup)
})
onUnmounted(() => {
  window.removeEventListener('focus', checkSetup)
  window.removeEventListener('pageshow', checkSetup)
})

async function submit(event: Event) {
  if (busy.value || !secure) return
  const form = event.currentTarget as HTMLFormElement
  const data = new FormData(form)
  form.reset()
  visible.value = false
  busy.value = true
  message.value = ''
  try {
    if (challenge.value) {
      await verify(String(data.get('code')))
      await router.replace('/')
    } else {
      const result = await login(String(data.get('username')), String(data.get('password')))
      if (result.mfaRequired === false) await router.replace('/')
      else challenge.value = true
    }
  } catch (error) {
    message.value = error instanceof Error ? error.message : 'Login gagal.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <WelcomeSetup v-if="screen==='setup'" :open="open" :direct="direct" @saved="saved=true" @done="screen='login'" @check="checkSetup" />
  <main v-else-if="screen!=='login'" class="login">
    <p v-if="screen==='checking'" role="status">Memeriksa status server…</p>
    <button v-else @click="checkSetup">Status server tidak tersedia. Coba lagi</button>
  </main>
  <main v-else class="login">
    <Clock />
    <section>
      <div class="brand"><Orbit />Home Labs</div>
      <h1>{{ challenge ? 'Verifikasi dua langkah' : 'Sign in' }}</h1>
      <form @submit.prevent="submit">
        <fieldset :disabled="busy || !secure">
          <label v-if="challenge">Kode autentikator
            <span><ShieldCheck /><input name="code" autocomplete="one-time-code" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" required></span>
          </label>
          <template v-else>
            <label>Username<span><UserRound /><input name="username" autocomplete="username" maxlength="64" required></span></label>
            <label for="password">Password</label>
            <span><LockKeyhole /><input id="password" name="password" :type="visible ? 'text' : 'password'" autocomplete="current-password" required>
              <button class="eye" type="button" :aria-label="visible ? 'Sembunyikan password' : 'Tampilkan password'" @click="visible = !visible">
                <EyeOff v-if="visible" /><Eye v-else />
              </button>
            </span>
          </template>
          <button>{{ busy ? 'Memeriksa…' : challenge ? 'Verifikasi' : 'Sign in' }}</button>
          <button v-if="challenge" type="button" class="back" @click="challenge = false; message = ''">Ulangi login</button>
        </fieldset>
      </form>
      <p v-if="!secure">Login memerlukan HTTPS privat di homelabs.home.arpa:8443.</p>
      <p v-if="message" role="alert">{{ message }}</p>
    </section>
  </main>
</template>

<style scoped>
.login { grid-template-columns: minmax(0,390px); gap: 25px; background:radial-gradient(ellipse at top left,#e0edb8,transparent 62%),radial-gradient(ellipse at bottom right,#ffd9b1,transparent 62%),#f7f8e9 }
.login :deep(time strong) { font-size: 52px; letter-spacing: -3px; font-weight: 550 }
.login section { width: 100%; padding: clamp(18px,5vw,28px); background: #ffffffe0; border: 1px solid white; border-radius: 24px; box-shadow: 0 18px 65px #46633b18; backdrop-filter: blur(14px) }
.brand { display: flex; justify-content: center; gap: 9px; align-items: center; font-size: 15px; font-weight: 700 }
.brand svg { width: 34px; height: 34px; padding: 6px; background: #ffdfbe; border-radius: 11px }
.login h1 { text-align: center; font-size: 25px; margin: 20px 0 23px }
fieldset { padding: 0; margin: 0; border: none; min-width: 0 }
.login span { background: #f8fbf3 }
.login span:focus-within { outline: 2px solid #60793c; outline-offset: 2px }
.login input:focus-visible { outline: none; box-shadow: none }
.login input { font: inherit; font-size: 16px }
.login .eye, .login .back { background: transparent }
.login .eye { width: 32px; display: grid; place-items: center }
button:disabled { opacity: .65 }
p { text-align: center; overflow-wrap: anywhere; font-size: 13px }
</style>
