<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Copy, Eraser, FolderOpen, PlugZap, RefreshCw, SquareTerminal, Unplug } from '@lucide/vue'
import { targets, reserve, release, diagnostics, type Target } from '../api/terminal'
import { logs } from '../api/deploy'

const items = ref<Target[]>([])
const name = ref('')
const selected = computed(()=>items.value.find(t=>t.name===name.value && t.running))
const loading = ref(false)
const connected = ref(false)
const connecting = ref(false)
const error = ref('')
const notice = ref('')
const output = ref<string[]>([])
let previous:string[] = []
let sequence = 0
let timer = 0
let socket:WebSocket|undefined
let ticket = ''
const command = ref('')
const cooling = ref(false)
const commands = ['uid','pwd','tty']
const typed = ref('')
const screen = ref<HTMLElement>()
let resizeTimer = 0
function resize() {
  if (!screen.value || socket?.readyState!==WebSocket.OPEN) return
  const rows = Math.max(8,Math.min(80,Math.floor(screen.value.clientHeight/23)))
  const cols = Math.max(20,Math.min(240,Math.floor(screen.value.clientWidth/9)))
  socket.send(`size ${rows} ${cols}`)
}
const observer = new ResizeObserver(()=>{
  window.clearTimeout(resizeTimer)
  resizeTimer = window.setTimeout(resize,300)
})
function typeKey(event:KeyboardEvent) {
  if (event.ctrlKey || event.altKey || event.metaKey || event.isComposing || socket?.readyState!==WebSocket.OPEN || command.value || cooling.value) return
  const key = event.key
  if (key==='Enter' && commands.includes(typed.value)) {
    command.value = typed.value
    typed.value = ''
    socket.send('\r')
  } else if (key==='Backspace' && typed.value) {
    typed.value = typed.value.slice(0,-1)
    socket.send('\b')
  } else if (/^[a-z]$/.test(key) && commands.some(op=>op.startsWith(typed.value+key))) {
    typed.value += key
    socket.send(key)
  }
  if (key.length===1 || key==='Backspace' || key==='Enter') event.preventDefault()
}

async function startDiagnostics() {
  if (!selected.value || connecting.value || connected.value) return
  const version = ++sequence
  connecting.value = true
  error.value = notice.value = ''
  try {
    const {id} = await reserve(selected.value)
    if (version!==sequence) return void release(id)
    ticket = id
    const ws = diagnostics(id)
    socket = ws
    ws.onopen = ()=>{
      if (sequence!==version) return
      connecting.value = false
      connected.value = true
      resize()
    }
    ws.onmessage = event=>{
      if (sequence!==version) return
      output.value = [...output.value,`$ ${command.value}`,String(event.data)].slice(-100)
      command.value = ''
      cooling.value = true
      timer = window.setTimeout(()=>{cooling.value=false},1100)
    }
    ws.onclose = ()=>{
      if (sequence!==version) return
      disconnect()
      notice.value = 'Sesi berakhir. Periksa akses lalu sambungkan kembali.'
    }
  } catch {
    if (sequence!==version) return
    disconnect()
    error.value = 'Gagal membuka sesi diagnostik. Periksa izin dan verifikasi ulang.'
  }
}
function send(op:string) {
  if (socket?.readyState!==WebSocket.OPEN || cooling.value || command.value) return
  command.value = op
  typed.value = ''
  socket.send(op)
}

function disconnect() {
  sequence++
  typed.value = ''
  socket?.close()
  socket = undefined
  if (ticket) void release(ticket)
  ticket = command.value = ''
  cooling.value = false
  window.clearTimeout(timer)
  connected.value = connecting.value = false
  output.value = previous = []
  notice.value = ''
}
async function load() {
  disconnect()
  const version = sequence
  items.value = []
  name.value = error.value = ''
  loading.value = true
  try {
    const list = await targets()
    if (version===sequence) items.value = list
  } catch {
    if (version===sequence) error.value = 'Target tidak tersedia. Periksa izin, worker Docker dan verifikasi ulang di Security.'
  } finally { if (version===sequence) loading.value = false }
}
function append(lines:string[]) {
  let same = Math.min(previous.length,lines.length)
  while (same && !previous.slice(-same).every((line,i)=>line===lines[i])) same--
  output.value = [...output.value,...lines.slice(same)].slice(-100)
  previous = lines
}
async function poll(target:Target,version:number) {
  try {
    const result = await logs(target.name)
    if (version!==sequence) return
    const current = await targets()
    if (version!==sequence) return
    if (result.revision!==target.revision || !current.some(t=>t.running && t.name===target.name && t.revision===target.revision)) throw new Error()
    append(result.logs ?? [])
    connecting.value = false
    connected.value = true
    timer = window.setTimeout(()=>poll(target,version),8000)
  } catch {
    if (version!==sequence) return
    disconnect()
    items.value = []
    name.value = ''
    error.value = 'Pemantauan berhenti. Periksa status container dan akses, lalu muat ulang.'
  }
}
function connect() {
  if (!selected.value || loading.value || connecting.value || connected.value) return
  connecting.value = true
  error.value = notice.value = ''
  poll(selected.value,++sequence)
}
async function copy() {
  const version = sequence
  try {
    await navigator.clipboard.writeText(output.value.join('\n'))
    if (version===sequence) notice.value = 'Keluaran disalin.'
  } catch { if (version===sequence) notice.value = 'Clipboard tidak tersedia.' }
}
function hidden() {
  if (document.hidden && (connected.value || connecting.value)) disconnect()
}
onMounted(()=>{
  if (screen.value) observer.observe(screen.value)
  load()
  document.addEventListener('visibilitychange',hidden)
})
onUnmounted(()=>{
  observer.disconnect()
  window.clearTimeout(resizeTimer)
  disconnect()
  document.removeEventListener('visibilitychange',hidden)
})
</script>

<template>
  <section class="terminal">
    <p v-if="error" role="alert">{{ error }} <RouterLink to="/shield">Security</RouterLink></p>
    <p v-else-if="loading" role="status">Memuat target terminal…</p>
    <p v-else-if="!items.length">Belum ada container dengan izin baca dan akses terminal.</p>
    <div class="pane">
      <div class="bar">
        <label><SquareTerminal :size="20"/>
          <select v-model="name" :disabled="loading || !items.length" aria-label="Target container" @change="disconnect">
            <option value="" disabled>{{ loading?'Memuat…':'Pilih container' }}</option>
            <option v-for="item in items" :key="item.name" :value="item.name" :disabled="!item.running">{{ item.name }}{{ item.running?'':' · berhenti' }}</option>
          </select>
        </label>
        <button :disabled="loading" @click="load" aria-label="Muat ulang"><RefreshCw :size="16"/></button>
        <button :disabled="!output.length" aria-label="Salin" title="Salin" @click="copy"><Copy :size="16"/></button>
        <button :disabled="!output.length" aria-label="Bersihkan" title="Bersihkan" @click="output=[];notice=''"><Eraser :size="16"/></button>
        <button v-if="connected || connecting" aria-label="Putuskan" @click="disconnect"><Unplug :size="16"/><span>Putuskan</span></button>
        <button v-else :disabled="!selected" aria-label="Pantau" @click="connect"><PlugZap :size="16"/><span>Pantau</span></button>
        <button v-if="!connected && !connecting" :disabled="!selected" @click="startDiagnostics">Diagnostik PTY</button>
      </div>
      <div class="directory"><FolderOpen/> Working directory <code>{{ selected?.path || '—' }}</code></div>
      <div class="screen">
        <div role="status"><span :class="{online:connected}"></span>{{ connecting?'Menghubungkan…':connected?(socket?'Diagnostik · maksimum 2 menit':'Memantau log · 8 detik'):'Terputus' }}</div>
        <div v-if="connected && socket" class="bar">
          <button v-for="op in commands" :key="op" :disabled="!!command || cooling" @click="send(op)">{{ op }}</button>
        </div>
        <pre ref="screen" tabindex="0" aria-label="Keluaran container">{{ output.join('\n') || (connected?'Belum ada keluaran.':'') }}</pre>
        <label v-if="connected && socket">$ <input aria-label="Perintah diagnostik" :value="typed" placeholder="uid, pwd, tty" autocomplete="off" readonly @keydown="typeKey"></label>
      </div>
      <footer>
        <code>{{ selected ? `${selected.name}:${selected.path}` : 'Belum ada target' }}</code>
        <RouterLink to="/shelves"><FolderOpen :size="17"/> Buka File Manager</RouterLink>
      </footer>
    </div>
    <p role="status">{{ notice }}</p>
    <p>Path berada di dalam container. File Manager hanya menampilkan volume yang diizinkan.</p>
  </section>
</template>

<style scoped>
.terminal { max-width:1120px; margin:auto; padding:0 16px 24px; overflow-wrap:anywhere }
header,footer,.bar,label,button,footer a { display:flex; flex-wrap:wrap; align-items:center; gap:8px }
header,footer { justify-content:space-between }
.pane { border:1px solid var(--line); border-radius:22px; overflow:hidden; background:var(--glass) }
.bar,footer { padding:15px }
label { flex:1 1 210px; min-width:0; flex-wrap:nowrap }
button,select { background:var(--glass); border:1px solid var(--line); border-radius:12px; padding:10px; font:inherit; cursor:pointer }
select { min-width:0; flex:1; max-width:360px }
button:disabled { cursor:default; opacity:.5 }
.screen { background:#18221e; color:#dcf7d8; padding:18px; font:14px/1.65 monospace }
.screen span { display:inline-block; background:#b2bcb6; width:9px; height:9px; margin-right:8px; border-radius:50% }
.screen .online { background:#b8ec75 }
pre { height:clamp(210px,38vh,450px); overflow:auto; white-space:pre-wrap; overflow-wrap:anywhere; margin-bottom:0 }
footer a { color:inherit; font-weight:600 }
[role=alert] { color:#983414 }
.pane { border-radius:14px }
.directory { display:flex; align-items:center; gap:10px; padding:12px 16px; background:#f2f6eb; border-block:1px solid var(--line); color:#52634b }
.bar label select { background:#f0f5e9; font-weight:650 }
.screen { background:#13281f; padding:0 }
.screen > [role=status],footer { background:#20382a; color:#c6dbb8; padding:10px 16px; font-size:12px }
.screen pre { height:clamp(245px,calc(100dvh - 440px),760px); padding:16px; margin:0 }
.screen label { padding:12px; color:#b9de84 }
@media(max-width:650px){
  .bar { padding:8px; gap:4px }
  .bar label { flex:1 1 126px; gap:3px }
  .bar button { padding:7px }
  .bar button span { display:none }
  .bar select { padding:7px 2px }
  .screen pre { height:clamp(230px,calc(100dvh - 398px),520px) }
}
</style>
