<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ArrowLeft, Plus, X } from '@lucide/vue'
import { validateDraft, type Draft, type Kit, type Conflict } from '../api/catalog'
import { volumes, type Drive } from '../api/inventory'
import { launch, pending, available } from '../api/deploy'

const props = defineProps<{ kit: Kit | null; items: Kit[] }>()
defineEmits<{ close: [] }>()
const images = computed(() => props.items.filter(item => item.status === 'observed'))
const template = props.kit?.status === 'observed' ? props.kit : null
const draft = reactive<Draft>({
  name: template?.id ?? '', template: template?.id ?? '',
  image: template?.image ?? '', digest: template?.digest ?? '',
  ports: [], mounts: [], secrets: [], cpu: 500, memory: 512
})
const drives = ref<Drive[]>([])
const volumeStatus = ref('Memeriksa volume…')
const busy = ref(false)
const message = ref('')
const issues = ref<string[]>([])
const response = ref<HTMLElement>()
const conflicts = ref<Conflict[]>([])
const validated = ref(false)
watch(draft, () => { validated.value=false; message.value = ''; issues.value = []; conflicts.value = [] })
async function install() {
  validated.value=false
  try { await launch('install',draft) }
  catch { message.value='Deploy ditolak. Periksa grant aplikasi dan lakukan verifikasi ulang di Security.' }
}
function replacePort(c: Conflict) {
  const port = draft.ports[c.index]
  if (port && port.host === c.host) port.host = c.suggestion
}
function choose(image: string) {
  draft.digest = images.value.find(item => item.image === image)?.digest ?? ''
}
async function loadVolumes() {
  try {
    drives.value = (await volumes()).filter(v => v.browse && ['mounted','readonly'].includes(v.status))
    volumeStatus.value = drives.value.length ? '' : 'Belum ada volume terpasang dengan izin baca.'
  } catch {
    volumeStatus.value = 'Inventaris volume tidak tersedia.'
  }
}
onMounted(loadVolumes)
async function check() {
  if (busy.value) return
  busy.value = true
  conflicts.value = []
  issues.value = []
  message.value = ''
  try {
    const result = await validateDraft(draft)
    validated.value=result.valid && draft.image==='docker.io/library/adminer' && draft.ports.length===1 && draft.ports[0]?.container===8080 && !draft.mounts.length && !draft.secrets.length
    issues.value = result.issues
    conflicts.value = result.conflicts ?? []
    message.value = result.valid ? 'Format draf valid. Port belum dipesan dan secret belum diverifikasi.' : 'Periksa konfigurasi berikut.'
  } catch {
    message.value = 'Draf gagal diperiksa. Periksa sesi, volume dan isian.'
  } finally {
    busy.value = false
    response.value?.focus()
  }
}
</script>

<template>
  <div class="editor">
    <button @click="$emit('close')"><ArrowLeft /> Kembali ke katalog</button>
    <h1>{{ template ? `Edit template · ${template.name}` : 'Install Manual Container' }}</h1>
    <p>Draf sementara. Validasi tidak menjalankan Docker. Draf hilang saat editor ditutup.</p>
    <form @submit.prevent="check">
      <fieldset :disabled="busy">
        <h2>Container</h2>
        <div class="row">
          <label>Nama<input v-model="draft.name" name="name" maxlength="48" placeholder="contoh-app" required /></label>
          <label>Image
            <select v-model="draft.image" :disabled="!!template" required @change="choose(draft.image)">
              <option disabled value="">Pilih image katalog</option>
              <option v-for="item in images" :key="item.id" :value="item.image">{{ item.image }}:{{ item.version }}</option>
            </select>
          </label>
        </div>
        <label>Digest SHA-256<input v-model.trim="draft.digest" required maxlength="71" placeholder="sha256:…" /></label>
        <h2>Port TCP · 127.0.0.1</h2>
        <div v-for="(port,i) in draft.ports" :key="i" class="row">
          <label>Host<input v-model.number="port.host" type="number" min="1024" max="65535" required /></label>
          <label>Container<input v-model.number="port.container" type="number" min="1" max="65535" required /></label>
          <button type="button" aria-label="Hapus port" @click="draft.ports.splice(i,1)"><X /></button>
        </div>
        <button type="button" :disabled="draft.ports.length>=4" @click="draft.ports.push({host:0,container:0})"><Plus /> Tambah port</button>
        <h2>Volume · hanya baca</h2>
        <p v-if="volumeStatus">{{ volumeStatus }}</p>
        <div v-for="(mount,i) in draft.mounts" :key="i" class="row">
          <label>UUID volume<select v-model="mount.volume" required>
            <option disabled value="">Pilih volume</option>
            <option v-for="drive in drives" :key="drive.uuid" :value="drive.uuid">{{ drive.uuid }}</option>
          </select></label>
          <label>Tujuan container<input v-model="mount.target" required placeholder="/data/nama" /></label>
          <button type="button" aria-label="Hapus volume" @click="draft.mounts.splice(i,1)"><X /></button>
        </div>
        <button type="button" :disabled="!drives.length || draft.mounts.length>=4" @click="draft.mounts.push({volume:'',target:'/data'})"><Plus /> Tambah volume</button>
        <h2>Environment</h2>
        <p>Masukkan alias secret saja. Jangan masukkan kata sandi atau token.</p>
        <div v-for="(secret,i) in draft.secrets" :key="i" class="row">
          <label>Variabel<input v-model="secret.env" required placeholder="DB_PASSWORD" autocomplete="off" /></label>
          <label>Referensi<input v-model="secret.ref" pattern="secret:[a-z][a-z0-9\-]{0,47}" required placeholder="secret:database" autocomplete="off" /></label>
          <button type="button" aria-label="Hapus referensi" @click="draft.secrets.splice(i,1)"><X /></button>
        </div>
        <button type="button" :disabled="draft.secrets.length>=8" @click="draft.secrets.push({env:'',ref:''})"><Plus /> Tambah referensi</button>
        <h2>Batas sumber daya</h2>
        <div class="row">
          <label>CPU (millicore)<input v-model.number="draft.cpu" type="number" min="100" max="8000" required /></label>
          <label>Memori (MiB)<input v-model.number="draft.memory" type="number" min="64" max="16384" required /></label>
        </div>
        <button class="validate">{{ busy ? 'Memeriksa…' : 'Validasi draf' }}</button>
      </fieldset>
      <div ref="response" tabindex="-1" role="status">
        <p>Deploy tersedia untuk Adminer yang disetujui operator: satu port ke TCP 8080, tanpa volume atau secret tambahan. Verifikasi ulang di Security terlebih dahulu.</p>
        <button v-if="validated" type="button" :disabled="pending || !available" @click="install">Deploy {{ draft.name }}</button>
        <p v-if="validated && !available">Worker deploy tidak tersedia.</p>
        <p>{{ message }}</p>
        <ul v-if="issues.length"><li v-for="issue in issues" :key="issue">{{ issue }}</li></ul>
        <p v-for="c in conflicts" :key="c.index">
          Port {{ c.host }} (baris {{ c.index + 1 }}) tidak tersedia.
          <button v-if="c.suggestion" type="button" @click="replacePort(c)">Gunakan {{ c.suggestion }}</button>
          <span v-else>Pilih port lain secara manual.</span>
        </p>
      </div>
    </form>
  </div>
</template>

<style scoped>
.editor { max-width: 780px; margin: auto; overflow-wrap: anywhere }
form { background: var(--glass); border-radius: 20px; border: 1px solid var(--line); padding: clamp(14px,3vw,30px) }
fieldset { border: 0; min-width: 0; padding: 0; margin: 0 }
h1 { font-size: clamp(22px,4vw,32px) }
h2 { font-size: 17px; margin: 22px 0 12px; border-top: 1px solid var(--line); padding-top: 16px }
h2:first-child { margin-top: 0; padding-top: 0; border: none }
p { color: #526046; line-height: 1.5 }
.row { display: flex; gap: 10px; align-items: end; flex-wrap: wrap; margin-bottom: 12px }
label { display: grid; gap: 6px; min-width: 0; flex: 1 1 210px; font-size: 13px; font-weight: 600 }
input, select, button { min-width: 0; border-radius: 12px; padding: 11px; font: inherit; color: inherit }
input, select { width: 100%; border: 1px solid #cbd7bd; background: white }
button { display: inline-flex; align-items: center; gap: 6px; background: var(--lime) }
button:disabled { opacity: .55 }
svg { width: 18px; height: 18px }
.validate { background: var(--orange); font-weight: 700; margin-top: 10px }
</style>
