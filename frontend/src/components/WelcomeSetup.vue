<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { Orbit, ArrowRight, ArrowLeft, UserRound, LockKeyhole, Eye, EyeOff, ShieldCheck, KeyRound } from '@lucide/vue'
import { startSetup, confirmSetup } from '../api/access'

const props = defineProps<{ open: boolean; direct?: boolean }>()
const emit = defineEmits<{ done: []; check: []; saved: [] }>()
const step = ref(0)
const busy = ref(false)
const error = ref('')
const username = ref('')
const password = ref('')
const repeat = ref('')
const local = ref('')
const code = ref('')
const seed = ref('')
const enrolling = ref(false)
const codes = ref<string[]>([])
const show = ref([false, false])
const length = computed(() => Array.from(password.value.trim()).length)
const panel = ref<HTMLElement>()
let timer: number

function reset() {
  username.value = password.value = repeat.value = local.value = seed.value = code.value = error.value = ''
  codes.value = []
  show.value = [false, false]
  step.value = 0
  enrolling.value = false
  clearTimeout(timer)
}
function navigate(n: number) {
  step.value = n
  error.value = ''
  nextTick(() => panel.value?.querySelector<HTMLElement>('input, h1[tabindex]')?.focus())
}
function leave() {
  const completed = codes.value.length > 0
  reset()
  if (completed) emit('done')
}
onMounted(() => window.addEventListener('pagehide', leave))
onUnmounted(() => {
  window.removeEventListener('pagehide', leave)
  reset()
})

async function submit(skip = false) {
  if (busy.value) return
  error.value = ''
  if (length.value < 12 || new TextEncoder().encode(password.value).length > 256) {
    error.value = 'Use at least 12 characters and no more than 256 bytes.'
    return
  }
  if (step.value === 1 && password.value !== repeat.value) {
    error.value = 'Passwords do not match.'
    return
  }
  if (step.value === 2 && !enrolling.value && !skip) {
    enrolling.value = true
    navigate(2)
    return
  }
  busy.value = true
  try {
    if (step.value === 1) {
      const result = await startSetup(username.value.trim(), props.direct ? undefined : local.value.trim())
      seed.value = result.seed
      local.value = repeat.value = ''
      show.value = [false,false]
      navigate(2)
      timer = window.setTimeout(() => { reset(); emit('check') }, 15 * 60 * 1000)
    } else {
      const result = await confirmSetup(password.value, skip ? '' : code.value, skip)
      password.value = seed.value = ''
      if (skip) {
        reset()
        emit('done')
        return
      }
      codes.value = result.codes
      emit('saved')
      clearTimeout(timer)
      navigate(3)
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Setup failed. Try again.'
    emit('check')
  } finally {
    code.value = ''
    busy.value = false
  }
}
</script>

<template>
  <main class="setup" :class="{ registration: step===1 && open }" lang="en">
    <div class="scene">
      <div class="art">
        <div class="brand"><Orbit />Home Labs</div>
        <div class="caption"><strong>Your server.<br>Your space.</strong><p>A place to manage everything at home.</p></div>
      </div>
      <section ref="panel" aria-label="Home Labs setup">
        <div class="progress" :aria-label="`Step ${Math.min(step+1,3)} of 3`">
          <span v-for="n in 3" :key="n" :class="{ current: step === n-1, done: step >= n }" />
          <b v-if="step===1 && open">Step 2 of 3</b>
        </div>
        <div :key="`${step}-${enrolling}-${open}`" class="stage">
        <template v-if="step===3">
          <h1 tabindex="-1">Save your recovery codes</h1>
          <p>Store these eight single-use codes offline. They will only be shown once.</p>
          <pre>{{ codes.join('\n') }}</pre>
          <p>Wait for the next authenticator code before signing in.</p>
          <button class="primary" @click="leave">Continue to sign in <ArrowRight /></button>
        </template>
        <template v-else-if="!open && step!==0">
          <h1>Setup paused</h1>
          <p>Restart the Home Labs service locally to generate a new setup code, then refresh this page.</p>
          <button class="primary" @click="emit('check')">Check again</button>
        </template>
        <template v-else-if="step===0">
          <h1 class="hero" tabindex="-1">Welcome to<br><em>Home Labs.</em></h1>
          <p class="intro">Set up your home server with your own administrator account.</p>
          <div class="steps">
            <div><UserRound />Create your admin account</div>
            <div><ShieldCheck />Set up two-factor authentication now or later</div>
          </div>
          <button class="primary" @click="navigate(1)">Get started <ArrowRight /></button>
        </template>
        <form v-else autocomplete="off" @submit.prevent="submit()" @input="error=''">
          <fieldset :disabled="busy">
            <template v-if="step===1">
              <div class="identity">
                <div class="avatar" aria-hidden="true"><template v-if="username">{{ username.slice(0,1).toUpperCase() }}</template><UserRound v-else /></div>
                <h1>Create your <em>admin account.</em></h1>
              </div>
              <label for="username">Username</label>
              <div class="field"><UserRound /><input id="username" v-model="username" name="username" required pattern="[A-Za-z0-9][A-Za-z0-9_.\-]{2,63}" title="3–64 characters, starting with a letter or digit" maxlength="64" autocapitalize="none" spellcheck="false" placeholder="Choose a username" /></div>
              <template v-for="(label,i) in ['Password','Confirm password']" :key="label">
                <label :for="i ? 'confirm' : 'password'">{{ label }}</label>
                <div class="field">
                  <LockKeyhole />
                  <input v-if="!i" id="password" v-model="password" autocomplete="new-password" :type="show[i]?'text':'password'" required placeholder="Create a password" />
                  <input v-else id="confirm" v-model="repeat" autocomplete="new-password" :type="show[i]?'text':'password'" required placeholder="Repeat your password" />
                  <button type="button" :aria-label="`${show[i]?'Hide':'Show'} ${label.toLowerCase()}`" :aria-pressed="show[i]" @click="show[i]=!show[i]"><EyeOff v-if="show[i]"/><Eye v-else /></button>
                </div>
                <small v-if="!i">At least 12 characters<span class="meter"><i v-for="n in [4,8,12]" :key="n" :class="{ on: length>=n }" /></span></small>
                <small v-else-if="repeat && repeat===password" class="match"><ShieldCheck />Passwords match</small>
              </template>
              <template v-if="!direct">
              <label for="local">Local setup code</label>
              <div class="field"><KeyRound /><input id="local" v-model="local" type="password" autocomplete="off" required placeholder="Enter your setup code" /></div>
              <details>
                <summary>Where do I find my code?</summary>
                <p>Open the setup-code file in your server’s private state directory. The code expires 15 minutes after startup.</p>
              </details>
              </template>
            </template>
            <template v-else>
              <div class="shield"><ShieldCheck /></div>
              <h1 tabindex="-1">Secure your account</h1>
              <p v-if="!enrolling">Use an authenticator app for extra protection. If you skip this step, local sign-in only requires your password. You can set up TOTP later in <strong>Security → Autentikator TOTP</strong>.</p>
              <template v-else>
              <p>Add Home Labs for {{ username }} to your authenticator. Enter this key manually and choose time-based codes.</p>
              <pre>{{ seed }}</pre>
              <label for="otp">Authenticator code</label>
              <div class="field"><KeyRound /><input id="otp" v-model="code" required inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" placeholder="6 digits" /></div>
              </template>
            </template>
            <p v-if="error" role="alert">{{ error }}</p>
            <button class="primary">{{ busy ? 'Checking…' : step===1 ? 'Continue' : enrolling ? 'Verify and create account' : 'Set up TOTP' }}<ArrowRight /></button>
            <button v-if="step===2 && !enrolling" type="button" class="later" @click="submit(true)">Skip for now</button>
            <button v-if="enrolling" type="button" class="back" @click="enrolling=false;code='';error=''">Back to options</button>
            <button type="button" class="back" @click="reset(); navigate(0)"><ArrowLeft />Back to welcome</button>
          </fieldset>
        </form>
        </div>
      </section>
    </div>
  </main>
</template>

<style scoped>
.setup { min-height:100svh; display:grid; place-items:center; color:#253329; background:radial-gradient(ellipse at 45% 8%,#fffaf1,transparent 45%),radial-gradient(ellipse at 0% 95%,#c0db8e,transparent 66%),radial-gradient(ellipse at 98% 85%,#ffd09e,transparent 55%),linear-gradient(145deg,#eff3e4,#fad9ad) }
.scene { width:100%; max-width:1500px; display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); align-items:center; gap:clamp(24px,6vw,100px); padding:56px clamp(24px,9vw,150px) 64px }
.brand,.steps div,.note,.field,button,small,.progress,.meter { display:flex; align-items:center; gap:10px }
.brand { font-size:24px; font-weight:720; letter-spacing:-.7px }
.brand svg { width:34px; height:34px; color:#6e9439 }
.caption { margin-top:52px }
.caption strong { font-size:clamp(41px,5vw,65px); line-height:1.02; font-weight:660; letter-spacing:-3px }
section { background:#ffffff96; backdrop-filter:blur(25px); border:1px solid #ffffffe8; border-radius:29px; padding:34px 37px 26px; box-shadow:0 25px 80px #58663e15; width:min(100%,440px); min-width:0 }
.progress { gap:7px; margin-bottom:24px }
.progress span,.meter i { height:4px; width:28px; background:#dce5d6; border-radius:9px }
.progress .current { background:#f28c38; width:36px }
.progress .done,.meter .on { background:#8eaf51 }
h1 { font-size:31px; letter-spacing:-1.25px; line-height:1.16; margin:0 }
.hero { font-size:36px; line-height:1.09; letter-spacing:-1.5px }
em { font-style:normal; color:#68933b }
p,.steps,.back,small { color:#58654f; line-height:1.6; font-size:13px; margin:7px 0 0 }
.intro,.caption p { margin-top:13px; font-size:14px; max-width:34ch }
.steps { display:grid; gap:12px; margin:27px 0 32px }
svg { width:18px; height:18px; flex:none; stroke-width:1.65 }
.steps svg,.shield { color:#527a28 }
button { justify-content:center; min-height:40px; font-weight:600 }
button:disabled { opacity:.6 }
button:focus-visible { outline:2px solid #527a28; outline-offset:3px }
.primary { background:#f28c38; color:#251b11; width:100%; min-height:49px; font-weight:690; border-radius:13px; box-shadow:0 5px 12px #f28c3824; margin-top:17px }
.primary:hover { background:#f49b52 }
.back { width:100% }
.later { width:100%; margin-top:10px; min-height:46px; border:1px solid #b9c9a9; border-radius:13px; color:#385225; background:#ffffff80 }
.later:hover { background:#edf4e2 }
fieldset { min-width:0; border:0; padding:0; margin:0 }
label { display:block; margin:15px 0 7px; font-size:12px; font-weight:650 }
.field { border:1px solid #dce4d5; border-radius:12px; background:#ffffffa0; min-height:46px; padding:0 12px; color:#74905a }
.field:focus-within { border-color:#94b36c; box-shadow:0 0 0 3px #b5d94c36 }
input { font:inherit; min-width:0; width:100%; background:none; border:0; outline:none; color:#253329; padding:12px 0 }
small { font-size:11px; justify-content:space-between }
.meter { gap:4px }
.meter i { width:19px; height:3px }
.note,pre,.shield { background:#edf4e2; border-radius:11px; padding:11px; margin-top:15px; color:#526a37 }
.note { font-size:11px; line-height:1.5 }
.shield { width:60px; height:60px; display:grid; place-items:center; margin:0 0 21px }
.shield svg { width:31px; height:31px }
pre { white-space:pre-wrap; overflow-wrap:anywhere; user-select:all; line-height:1.7 }
[role=alert] { color:#9b3b20 }
.registration .scene { padding-block:clamp(20px,4vh,48px) }
.registration section { width:min(100%,462px); padding:28px 34px 18px; background:linear-gradient(135deg,#ffffffdc,#fffdf6b8); box-shadow:0 24px 70px #50582f1a,inset 0 1px white }
.registration .progress { margin-bottom:18px; gap:5px }
.progress b { margin-left:auto; color:#617058; font-size:12px; font-weight:600 }
.identity { display:flex; align-items:center; gap:18px; margin-bottom:20px }
.identity h1 { font-size:clamp(26px,3vw,32px); line-height:1.06 }
.identity em { display:block; color:#597e34 }
.avatar { position:relative; display:grid; place-items:center; flex:none; width:54px; height:54px; border-radius:50%; background:linear-gradient(145deg,#edf7d6,#cadfa5); color:#456429; font-size:24px; font-weight:650 }
.avatar svg { width:26px; height:26px }
.avatar::before,.avatar::after { content:""; position:absolute; border-radius:50% }
.avatar::before { inset:12px -6px; border:1px solid #72964b88; transform:rotate(-37deg) }
.avatar::after { width:10px; height:10px; background:#f49240; top:4px; right:1px; border:2px solid #fffdf5 }
.registration label { font-size:13px; margin:14px 0 6px }
.registration .field { background:#ffffffcf; border-color:#d8dfce; padding:0 14px; gap:12px; border-radius:14px }
.registration .field:focus-within { background:white; border-color:#779e49 }
.registration input { font-size:16px; line-height:22px }
.registration .field input:focus-visible { outline:none; box-shadow:none }
.registration details { overflow-wrap:anywhere }
.registration input::placeholder { color:#737c70; font-size:14px }
.field button { min-width:44px; min-height:44px; margin-right:-10px }
.registration small,summary { font-size:12px }
.match,summary { color:#456927; gap:5px }
summary { cursor:pointer; margin-top:9px; font-weight:600; padding-block:3px }
.registration .primary { margin-top:18px; background:linear-gradient(105deg,#ffae59,#f79340); box-shadow:0 6px 16px #d5772426 }
.registration .primary:hover { filter:brightness(1.04) }
.registration .back { margin-top:4px }
@media(prefers-reduced-motion:no-preference) {
  section { animation:arrive .42s cubic-bezier(.2,.75,.25,1) }
  .stage { animation:reveal .3s cubic-bezier(.2,.75,.25,1) }
  .brand svg { animation:orbit-in .75s ease-out }
  .progress span,.meter i { transition:background-color .24s,width .26s }
  .field { transition:border-color .18s,box-shadow .18s }
  .primary,.primary svg { transition:transform .18s ease }
  .primary:active { transform:scale(.98) }
  .primary:is(:hover,:focus-visible) svg { transform:translateX(4px) }
  .match { animation:reveal .2s ease-out }
}
@keyframes arrive { from { opacity:0; transform:translateY(14px) scale(.985) } }
@keyframes reveal { from { opacity:0; transform:translateY(9px) } }
@keyframes orbit-in { from { transform:rotate(-65deg) } }
@media(max-width:900px) {
  .registration .scene { grid-template-columns:1fr minmax(370px,1.4fr); padding-inline:4vw; gap:22px }
}
@media(max-width:700px) {
  .registration .scene { gap:16px; padding:20px 14px 28px }
  .registration section { padding:22px clamp(16px,5vw,26px) 12px }
  .identity { gap:13px }
  .identity h1 { font-size:clamp(22px,6.7vw,28px) }
  .avatar { width:46px; height:46px }
  .scene { display:flex; flex-direction:column; gap:23px; padding:29px 19px 50px }
  .caption { display:none }
  .brand { font-size:22px }
  section { padding:28px 24px 23px; border-radius:24px; max-width:410px }
  .hero { font-size:34px }
}
@media(max-width:340px) {
  .scene { padding-inline:11px }
  section { padding-inline:20px }
  .hero { font-size:30px }
}
</style>
